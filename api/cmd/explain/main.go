// Command explain times the report queries and prints their plans. It is
// the tool behind docs/performance.md.
//
//	go run ./cmd/explain -query utilisation -from 2026-01-01 -to 2026-03-31
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/kzagoris/loadline/api/internal/db"
	"github.com/kzagoris/loadline/api/internal/store"
)

// NaiveUtilisationQuery is the straightforward way to write the
// utilisation report: expand every allocation into days, then keep the
// days inside the window. It is kept here only to measure it.
const NaiveUtilisationQuery = `
SELECT a.person_id, a.project_id, sum(a.hours_per_day)::float8
FROM allocations a
JOIN people p ON p.id = a.person_id
CROSS JOIN LATERAL generate_series(a.start_date, a.end_date, interval '1 day') AS g
WHERE g::date BETWEEN $1 AND $2
  AND extract(isodow FROM g) < 6
  AND NOT EXISTS (SELECT 1 FROM holidays h WHERE h.country_code = p.country_code AND h.day = g::date)
  AND NOT EXISTS (SELECT 1 FROM time_off t WHERE t.person_id = a.person_id
                  AND g::date BETWEEN t.start_date AND t.end_date)
GROUP BY a.person_id, a.project_id`

// V1UtilisationQuery is the first windowed version. It filters
// allocations to the window first, but builds days with a date series
// (timestamptz) and checks time off and allocations with range filters.
const V1UtilisationQuery = `
WITH person_days AS (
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
)
SELECT person_id, NULL::bigint AS project_id, sum(daily_capacity)::float8 AS hours
FROM person_days GROUP BY person_id
UNION ALL
SELECT person_id, project_id, sum(hours)::float8
FROM allocation_days GROUP BY person_id, project_id`

// V2UtilisationQuery builds days from an integer series and joins on
// (person_id, day). It is correct but the planner misestimates the
// anti-joins as one row and picks a nested loop. Kept to measure it.
const V2UtilisationQuery = `
WITH 
window_days AS (
    SELECT $1::date + n AS day
    FROM generate_series(0, $2::date - $1::date) AS n
    WHERE extract(isodow FROM $1::date + n) < 6
),
time_off_days AS (
    SELECT t.person_id, greatest(t.start_date, $1::date) + n AS day
    FROM time_off t
    CROSS JOIN LATERAL generate_series(0, least(t.end_date, $2::date) - greatest(t.start_date, $1::date)) AS n
    WHERE t.end_date >= $1::date AND t.start_date <= $2::date
),
person_days AS (
    SELECT p.id AS person_id, w.day, p.weekly_hours / 5.0 AS daily_capacity
    FROM people p
    CROSS JOIN window_days w
    WHERE NOT p.archived
      AND NOT EXISTS (SELECT 1 FROM holidays h
                      WHERE h.country_code = p.country_code AND h.day = w.day)
      AND NOT EXISTS (SELECT 1 FROM time_off_days t
                      WHERE t.person_id = p.id AND t.day = w.day)
),
allocation_days AS (
    SELECT a.person_id, a.project_id, a.hours_per_day AS hours,
           greatest(a.start_date, $1::date) + n AS day
    FROM allocations a
    CROSS JOIN LATERAL generate_series(0, least(a.end_date, $2::date) - greatest(a.start_date, $1::date)) AS n
    WHERE a.end_date >= $1::date AND a.start_date <= $2::date
),
working_allocation_days AS (
    SELECT ad.person_id, ad.project_id, ad.day, ad.hours
    FROM allocation_days ad
    JOIN person_days pd ON pd.person_id = ad.person_id AND pd.day = ad.day
)
SELECT person_id, NULL::bigint AS project_id, sum(daily_capacity)::float8 AS hours
FROM person_days GROUP BY person_id
UNION ALL
SELECT person_id, project_id, sum(hours)::float8
FROM working_allocation_days GROUP BY person_id, project_id`

// The pre-aggregation experiment: weekly buckets per person and project,
// built once for the whole seeded range, then read with a plain GROUP BY.
var preaggBuild = `
DROP TABLE IF EXISTS exp_allocation_weeks, exp_capacity_weeks;
CREATE TABLE exp_allocation_weeks AS ` + fullRange(store.ReportQuery(store.WeekBuckets, `
SELECT person_id, project_id, b.bucket_start AS week, sum(hours) AS hours
FROM allocated JOIN buckets b USING (bucket) GROUP BY 1, 2, 3`)) + `;
CREATE TABLE exp_capacity_weeks AS ` + fullRange(store.ReportQuery(store.WeekBuckets, `
SELECT person_id, b.bucket_start AS week, hours FROM capacity JOIN buckets b USING (bucket)`)) + `;
CREATE INDEX ON exp_allocation_weeks (week);
CREATE INDEX ON exp_capacity_weeks (week);
ANALYZE exp_allocation_weeks, exp_capacity_weeks;`

// fullRange binds the report parameters to the whole seeded range.
func fullRange(q string) string {
	return strings.NewReplacer("$1", "'2024-12-30'", "$2", "'2028-01-02'").Replace(q)
}

const preaggRead = `
SELECT person_id, NULL::bigint, sum(hours)::float8 FROM exp_capacity_weeks
WHERE week BETWEEN $1 AND $2 GROUP BY person_id
UNION ALL
SELECT person_id, project_id, sum(hours)::float8 FROM exp_allocation_weeks
WHERE week BETWEEN $1 AND $2 GROUP BY person_id, project_id`

func main() {
	which := flag.String("query", "utilisation", "naive, v1, v2, utilisation or heatmap")
	fromS := flag.String("from", "2026-01-01", "window start")
	toS := flag.String("to", "2026-03-31", "window end")
	runs := flag.Int("runs", 7, "timed runs; the median is reported")
	plan := flag.Bool("plan", true, "print EXPLAIN (ANALYZE, BUFFERS)")
	setup := flag.String("setup", "", "SQL to run once before timing, for experiments")
	custom := flag.String("sql", "", "run this query instead of a named one ($1 = from, $2 = to)")
	flag.Parse()

	queries := map[string]string{
		"naive":       NaiveUtilisationQuery,
		"v1":          V1UtilisationQuery,
		"v2":          V2UtilisationQuery,
		"utilisation": store.UtilisationQuery,
		"heatmap":     store.HeatmapQuery,
	}
	queries["preagg"] = preaggRead
	if *setup == "preagg" {
		*setup = preaggBuild
	}
	sql, ok := queries[*which]
	if *custom != "" {
		sql, ok, *which = *custom, true, "custom"
	}
	if !ok {
		log.Fatalf("unknown query %q", *which)
	}
	from, err := store.ParseDate(*fromS)
	if err != nil {
		log.Fatal(err)
	}
	to, err := store.ParseDate(*toS)
	if err != nil {
		log.Fatal(err)
	}

	ctx := context.Background()
	pool, closeDB, err := db.Open(ctx, ".data")
	if err != nil {
		log.Fatal(err)
	}
	defer closeDB()

	if *setup != "" {
		start := time.Now()
		if _, err := pool.Exec(ctx, *setup); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("setup took %s\n", time.Since(start).Round(time.Millisecond))
	}

	// One warm-up run so the timings measure the query, not a cold cache.
	var durations []time.Duration
	for i := 0; i <= *runs; i++ {
		start := time.Now()
		rows, err := pool.Query(ctx, sql, from, to)
		if err != nil {
			log.Fatal(err)
		}
		n := 0
		for rows.Next() {
			n++
		}
		if rows.Err() != nil {
			log.Fatal(rows.Err())
		}
		if i > 0 {
			durations = append(durations, time.Since(start))
		} else {
			fmt.Printf("%s: %d rows\n", *which, n)
		}
	}
	slices.Sort(durations)
	fmt.Printf("median %s, min %s, max %s over %d runs\n",
		durations[len(durations)/2].Round(100*time.Microsecond),
		durations[0].Round(100*time.Microsecond),
		durations[len(durations)-1].Round(100*time.Microsecond), len(durations))

	if *plan {
		rows, err := pool.Query(ctx, "EXPLAIN (ANALYZE, BUFFERS) "+sql, from, to)
		if err != nil {
			log.Fatal(err)
		}
		for rows.Next() {
			var line string
			rows.Scan(&line)
			fmt.Println(line)
		}
	}
}
