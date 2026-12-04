package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// Both reports share one idea: build the working days of every active
// person inside the window, then join only the allocations that overlap
// the window. Rules are the same as in the capacity package.
//
// The first version of these queries expanded every allocation over its
// whole date range. docs/performance.md shows that plan and why the
// window is applied before the expansion now.

const workingDaysCTE = `
person_days AS (
    SELECT p.id AS person_id, d::date AS day, p.weekly_hours / 5.0 AS daily_capacity
    FROM people p
    CROSS JOIN generate_series($1::date, $2::date, interval '1 day') AS d
    WHERE NOT p.archived
      AND extract(isodow FROM d) < 6
      AND NOT EXISTS (SELECT 1 FROM holidays h
                      WHERE h.country_code = p.country_code AND h.day = d::date)
      AND NOT EXISTS (SELECT 1 FROM time_off t
                      WHERE t.person_id = p.id
                        AND t.start_date <= d::date AND t.end_date >= d::date)
),
window_allocations AS (
    SELECT a.person_id, a.project_id, a.hours_per_day,
           greatest(a.start_date, $1::date) AS start_date,
           least(a.end_date, $2::date) AS end_date
    FROM allocations a
    WHERE a.end_date >= $1::date AND a.start_date <= $2::date
),
allocation_days AS (
    SELECT wa.person_id, wa.project_id, pd.day, wa.hours_per_day AS hours
    FROM window_allocations wa
    JOIN person_days pd
      ON pd.person_id = wa.person_id
     AND pd.day BETWEEN wa.start_date AND wa.end_date
)`

// HeatmapQuery returns one row per person and ISO week with capacity and
// allocated hours. Exported so the explain command can run it.
const HeatmapQuery = `
WITH ` + workingDaysCTE + `,
capacity_weeks AS (
    SELECT person_id, date_trunc('week', day)::date AS week, sum(daily_capacity) AS capacity
    FROM person_days GROUP BY 1, 2
),
allocated_weeks AS (
    SELECT person_id, date_trunc('week', day)::date AS week, sum(hours) AS allocated
    FROM allocation_days GROUP BY 1, 2
)
SELECT coalesce(c.person_id, a.person_id), coalesce(c.week, a.week),
       coalesce(c.capacity, 0)::float8, coalesce(a.allocated, 0)::float8
FROM capacity_weeks c
FULL JOIN allocated_weeks a ON a.person_id = c.person_id AND a.week = c.week
ORDER BY 1, 2`

// UtilisationQuery returns allocated hours per person and project in the
// window, plus each person's capacity on rows where project_id is null.
const UtilisationQuery = `
WITH ` + workingDaysCTE + `
SELECT person_id, NULL::bigint AS project_id, sum(daily_capacity)::float8 AS hours
FROM person_days GROUP BY person_id
UNION ALL
SELECT person_id, project_id, sum(hours)::float8
FROM allocation_days GROUP BY person_id, project_id`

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
