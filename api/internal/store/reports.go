package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// How the reports compute capacity and allocated hours.
//
// A report splits the window into buckets: one bucket for the whole
// window in the utilisation report, one per ISO week in the heatmap.
// Nothing is expanded into days. Instead:
//
//	working days in [s, e] = weekdays_between(s, e) - off days in [s, e]
//
// where off days are the weekday holidays of the person's country plus
// their time off, counted once even when both apply. weekdays_between is
// closed-form arithmetic (migration 0002). Off days are few (a handful per
// person per quarter), so counting them is cheap.
//
//	capacity  = weekly_hours / 5 * working days in the bucket
//	allocated = sum over allocations of hours_per_day * working days in
//	            (allocation range intersected with the bucket)
//
// The rules match the capacity package and a test checks they agree.
// docs/performance.md shows the earlier versions and their plans.

// Buckets describes how a report splits its window. Rows lists the
// buckets (bucket, bucket_start, bucket_end) and Of returns the SQL that
// maps a date expression to its bucket number without a join.
type Buckets struct {
	Rows string
	Of   func(day string) string
}

// WeekBuckets splits [$1, $2] into ISO weeks. $1 must be a Monday.
var WeekBuckets = Buckets{
	Rows: `
    SELECT n AS bucket, $1::date + 7 * n AS bucket_start, $1::date + 7 * n + 6 AS bucket_end
    FROM generate_series(0, ($2::date - $1::date) / 7) AS n`,
	Of: func(day string) string { return "((" + day + ") - $1::date) / 7" },
}

// WholeWindow is a single bucket covering [$1, $2].
var WholeWindow = Buckets{
	Rows: `SELECT 0 AS bucket, $1::date AS bucket_start, $2::date AS bucket_end`,
	Of:   func(string) string { return "0" },
}

// ReportQuery builds a report from its buckets and a final SELECT.
func ReportQuery(b Buckets, final string) string {
	return `
WITH buckets AS (` + b.Rows + `),
off_days_raw AS (
    SELECT p.id AS person_id, h.day
    FROM people p
    JOIN holidays h ON h.country_code = p.country_code
    WHERE NOT p.archived
      AND h.day BETWEEN $1::date AND $2::date
      AND extract(isodow FROM h.day) < 6
    UNION
    SELECT t.person_id, greatest(t.start_date, $1::date) + n
    FROM time_off t
    CROSS JOIN LATERAL generate_series(0, least(t.end_date, $2::date) - greatest(t.start_date, $1::date)) AS n
    WHERE t.end_date >= $1::date AND t.start_date <= $2::date
      AND extract(isodow FROM greatest(t.start_date, $1::date) + n) < 6
),
off_days AS (
    SELECT person_id, day, ` + b.Of("day") + ` AS bucket FROM off_days_raw
),
off_counts AS (
    SELECT person_id, bucket, count(*) AS n FROM off_days GROUP BY person_id, bucket
),
capacity AS (
    SELECT p.id AS person_id, b.bucket,
           p.weekly_hours / 5.0 * (weekdays_between(b.bucket_start, b.bucket_end) - coalesce(oc.n, 0)) AS hours
    FROM people p
    CROSS JOIN buckets b
    LEFT JOIN off_counts oc ON oc.person_id = p.id AND oc.bucket = b.bucket
    WHERE NOT p.archived
),
pieces AS (
    SELECT a.id, a.person_id, a.project_id, a.hours_per_day, b.bucket,
           greatest(a.start_date, b.bucket_start) AS s,
           least(a.end_date, b.bucket_end) AS e
    FROM allocations a
    JOIN people p ON p.id = a.person_id AND NOT p.archived
    CROSS JOIN LATERAL generate_series(
        ` + b.Of("greatest(a.start_date, $1::date)") + `,
        ` + b.Of("least(a.end_date, $2::date)") + `) AS bn
    JOIN buckets b ON b.bucket = bn
    WHERE a.end_date >= $1::date AND a.start_date <= $2::date
),
-- Hours on every weekday of each piece, minus the hours that fall on an
-- off day inside the piece. Summing both parts per person, project and
-- bucket gives the allocated hours without grouping per piece.
allocated AS (
    SELECT person_id, project_id, bucket, sum(hours_per_day * weekdays_between(s, e)) AS hours
    FROM pieces
    GROUP BY person_id, project_id, bucket
    UNION ALL
    SELECT pc.person_id, pc.project_id, pc.bucket, -sum(pc.hours_per_day)
    FROM pieces pc
    JOIN off_days o
      ON o.person_id = pc.person_id AND o.bucket = pc.bucket AND o.day BETWEEN pc.s AND pc.e
    GROUP BY pc.person_id, pc.project_id, pc.bucket
)
` + final
}

// HeatmapQuery returns one row per person and ISO week with capacity and
// allocated hours. $1 must be a Monday and $2 a Sunday.
var HeatmapQuery = ReportQuery(WeekBuckets, `
SELECT c.person_id, b.bucket_start, c.hours::float8, coalesce(a.hours, 0)::float8
FROM capacity c
JOIN buckets b USING (bucket)
LEFT JOIN (SELECT person_id, bucket, sum(hours) AS hours FROM allocated GROUP BY 1, 2) a
       USING (person_id, bucket)
ORDER BY 1, 2`)

// UtilisationQuery returns allocated hours per person and project in the
// window, plus each person's capacity on rows where project_id is null.
var UtilisationQuery = ReportQuery(WholeWindow, `
SELECT person_id, NULL::bigint AS project_id, hours::float8 FROM capacity
UNION ALL
SELECT person_id, project_id, sum(hours)::float8 FROM allocated GROUP BY person_id, project_id
HAVING sum(hours) > 0`)

type HeatmapCell struct {
	Capacity  float64 `json:"capacity"`
	Allocated float64 `json:"allocated"`
}

type HeatmapRow struct {
	PersonID int64         `json:"person_id"`
	Name     string        `json:"name"`
	Country  string        `json:"country_code"`
	Cells    []HeatmapCell `json:"cells"`
}

type Heatmap struct {
	Weeks []Date       `json:"weeks"`
	Rows  []HeatmapRow `json:"rows"`
}

func weekStart(t time.Time) time.Time {
	offset := (int(t.Weekday()) + 6) % 7
	return t.AddDate(0, 0, -offset)
}

// Heatmap computes people by weeks for the window [from, to]. from is
// moved back to a Monday and to forward to a Sunday so weeks are whole.
func (s *Store) Heatmap(ctx context.Context, from, to Date) (Heatmap, error) {
	start := weekStart(from.Time)
	end := weekStart(to.Time).AddDate(0, 0, 6)

	var hm Heatmap
	index := map[time.Time]int{}
	for w := start; !w.After(end); w = w.AddDate(0, 0, 7) {
		index[w] = len(hm.Weeks)
		hm.Weeks = append(hm.Weeks, NewDate(w))
	}

	people, err := s.pool.Query(ctx,
		`SELECT id, name, country_code FROM people WHERE NOT archived ORDER BY name, id`)
	if err != nil {
		return hm, err
	}
	rowOf := map[int64]int{}
	hm.Rows, err = pgx.CollectRows(people, func(r pgx.CollectableRow) (HeatmapRow, error) {
		var row HeatmapRow
		err := r.Scan(&row.PersonID, &row.Name, &row.Country)
		row.Cells = make([]HeatmapCell, len(hm.Weeks))
		return row, err
	})
	if err != nil {
		return hm, err
	}
	for i, r := range hm.Rows {
		rowOf[r.PersonID] = i
	}

	rows, err := s.pool.Query(ctx, HeatmapQuery, NewDate(start), NewDate(end))
	if err != nil {
		return hm, err
	}
	defer rows.Close()
	for rows.Next() {
		var pid int64
		var week time.Time
		var cell HeatmapCell
		if err := rows.Scan(&pid, &week, &cell.Capacity, &cell.Allocated); err != nil {
			return hm, err
		}
		ri, ok1 := rowOf[pid]
		wi, ok2 := index[NewDate(week).Time]
		if ok1 && ok2 {
			hm.Rows[ri].Cells[wi] = cell
		}
	}
	return hm, rows.Err()
}

type PersonUtilisation struct {
	PersonID  int64   `json:"person_id"`
	Name      string  `json:"name"`
	Capacity  float64 `json:"capacity"`
	Allocated float64 `json:"allocated"`
}

type ProjectUtilisation struct {
	ProjectID int64   `json:"project_id"`
	Name      string  `json:"name"`
	Color     string  `json:"color"`
	Allocated float64 `json:"allocated"`
	People    int     `json:"people"`
	// Capacity of the people who work on the project, so the share of
	// their time the project takes is Allocated / PeopleCapacity.
	PeopleCapacity float64 `json:"people_capacity"`
}

type UtilisationCell struct {
	PersonID  int64   `json:"person_id"`
	ProjectID int64   `json:"project_id"`
	Allocated float64 `json:"allocated"`
}

type UtilisationReport struct {
	From     Date                 `json:"from"`
	To       Date                 `json:"to"`
	People   []PersonUtilisation  `json:"people"`
	Projects []ProjectUtilisation `json:"projects"`
	Cells    []UtilisationCell    `json:"cells"`
}

// Utilisation builds the report by person and by project for [from, to].
func (s *Store) Utilisation(ctx context.Context, from, to Date) (UtilisationReport, error) {
	rep := UtilisationReport{From: from, To: to}

	rows, err := s.pool.Query(ctx, UtilisationQuery, from, to)
	if err != nil {
		return rep, err
	}
	capacity := map[int64]float64{}
	allocated := map[int64]float64{}
	byProject := map[int64]*ProjectUtilisation{}
	for rows.Next() {
		var pid int64
		var proj *int64
		var hours float64
		if err := rows.Scan(&pid, &proj, &hours); err != nil {
			rows.Close()
			return rep, err
		}
		if proj == nil {
			capacity[pid] = hours
			continue
		}
		allocated[pid] += hours
		rep.Cells = append(rep.Cells, UtilisationCell{PersonID: pid, ProjectID: *proj, Allocated: hours})
		pu := byProject[*proj]
		if pu == nil {
			pu = &ProjectUtilisation{ProjectID: *proj}
			byProject[*proj] = pu
		}
		pu.Allocated += hours
		pu.People++
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return rep, err
	}
	for _, c := range rep.Cells {
		byProject[c.ProjectID].PeopleCapacity += capacity[c.PersonID]
	}

	people, err := s.ListPeople(ctx)
	if err != nil {
		return rep, err
	}
	for _, p := range people {
		if p.Archived {
			continue
		}
		rep.People = append(rep.People, PersonUtilisation{
			PersonID: p.ID, Name: p.Name, Capacity: capacity[p.ID], Allocated: allocated[p.ID],
		})
	}
	projects, err := s.ListProjects(ctx)
	if err != nil {
		return rep, err
	}
	for _, p := range projects {
		pu, ok := byProject[p.ID]
		if !ok {
			if p.Archived {
				continue
			}
			pu = &ProjectUtilisation{ProjectID: p.ID}
		}
		pu.Name, pu.Color = p.Name, p.Color
		rep.Projects = append(rep.Projects, *pu)
	}
	if rep.Cells == nil {
		rep.Cells = []UtilisationCell{}
	}
	return rep, nil
}
