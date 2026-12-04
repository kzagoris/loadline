# Performance: the utilisation report

This note follows one slow query to a fast one. All numbers come from
`go run ./cmd/explain` against the company seed, on my laptop, with the
embedded Postgres 17 (`shared_buffers` 256 MB, `work_mem` 32 MB, JIT off).
Each number is the median of 7 or 15 runs after one warm-up run. The full
`EXPLAIN (ANALYZE, BUFFERS)` output for each version is in [plans/](plans/).

## The data

`go run ./cmd/seed -scenario company` creates:

| Table | Rows |
| --- | --- |
| people | 500 (CY, GR, GB, DE, US) |
| projects | 80 |
| allocations | 37,236 |
| allocation-days | 1,189,888 calendar days, 850,596 weekdays |
| time off | 4,500 ranges |
| holidays | 5 countries, 2024 to 2028 |

Allocations are stored as date ranges with hours per day. That is why the
table is small (37k rows) while the work it describes is large (1.2M days).
Every report has to turn ranges into working days somehow, and that is
where the time goes.

## The question

"For this quarter, how many hours is each person planned on each project,
and what is each person's capacity?" The rules are in
[the ADR](adr/0001-capacity-model.md): capacity is weekly hours / 5 on
working days, and allocated hours only count on working days. A working
day is a weekday that is not a holiday in the person's country and not
covered by their time off.

Two windows are measured: 13 weeks (2025-12-29 to 2026-03-29) and 52 weeks
(2025-12-29 to 2026-12-27).

## Results

| Version | 13 weeks | 52 weeks | Idea |
| --- | --- | --- | --- |
| Naive | 612 ms | 1,150 ms | Expand every allocation into days, then filter |
| v1 | 124 ms | 844 ms | Filter allocations to the window first, then expand |
| v2 | 921 ms | 9,956 ms | Integer day series, hash joins on (person, day) |
| **v3 (shipped)** | **28 ms** | **94 ms** | Count working days, do not expand them |
| Pre-aggregated weeks | 11 ms | 33 ms | Read a weekly table built ahead of time |

The heatmap uses the same v3 query with weekly buckets. It takes 83 ms for
500 people by 13 weeks and 303 ms for 52 weeks.

## Naive: expand everything

```sql
SELECT a.person_id, a.project_id, sum(a.hours_per_day)
FROM allocations a
JOIN people p ON p.id = a.person_id
CROSS JOIN LATERAL generate_series(a.start_date, a.end_date, interval '1 day') AS g
WHERE g::date BETWEEN $1 AND $2
  AND extract(isodow FROM g) < 6
  AND NOT EXISTS (SELECT 1 FROM holidays h
                  WHERE h.country_code = p.country_code AND h.day = g::date)
  AND NOT EXISTS (SELECT 1 FROM time_off t WHERE t.person_id = a.person_id
                  AND g::date BETWEEN t.start_date AND t.end_date)
GROUP BY a.person_id, a.project_id
```

This is the query you write first. It is correct, and it reads like the
rules. The plan shows the problem:

```
Hash Anti Join  (actual time=1.128..588.382 rows=65641 loops=1)
  Join Filter: (((g.g)::date >= t.start_date) AND ((g.g)::date <= t.end_date))
  Rows Removed by Join Filter: 600958
  ...
  Seq Scan on allocations a  (actual time=0.008..3.079 rows=37236 loops=1)
  Function Scan on generate_series g  (rows=2 loops=27044)
        Rows Removed by Filter: 30
```

Every allocation is expanded over its whole range and almost every day is
thrown away by the window filter. The time off check is a join filter that
compares 600k day and range pairs. The cost grows with history, not with
the size of the window. A customer with five years of data pays five times
more for the same report.

## v1: window first

Filter allocations with `end_date >= $1 AND start_date <= $2`, clip them
to the window, and join them to a set of "person working days" built from
people times the days of the window. 612 ms becomes 124 ms.

The plan now shows two different costs:

```
Hash Anti Join  (actual time=0.890..77.171 rows=29841 loops=1)
  Join Filter: ((t.start_date <= (d.d)::date) AND (t.end_date >= (d.d)::date))
  Rows Removed by Join Filter: 273384
...
Hash Join
  Join Filter: ((pd.day >= GREATEST(a.start_date, ...)) AND (pd.day <= LEAST(a.end_date, ...)))
  Rows Removed by Join Filter: 179404
```

1. `generate_series(date, date, interval)` returns `timestamptz`. Every
   comparison casts back to `date`. The time off check alone takes 77 ms.
2. Both range checks are join filters. Postgres hashes on `person_id` and
   then tests each row of that person against each range.

For 52 weeks v1 takes 844 ms, because both filters grow with the window.

## v2: a dead end worth keeping

The obvious fix for both problems: build days as `$1::date + n` from an
integer series, expand time off and allocations into `(person_id, day)`
rows too, and join everything with equality so Postgres can hash it.

It was correct (the tests passed) and much slower: 921 ms, and 10 s for a
year. The plan explains it:

```
Nested Loop Anti Join  (cost=9.17..646.53 rows=1 width=44) (actual ... rows=29841 loops=1)
  Hash Anti Join  (cost=8.88..565.47 rows=1 width=17) (actual ... rows=31033 loops=1)
```

The planner estimated **one row** for the working-days CTE, where there
were 30,000. Postgres cannot estimate anti-joins against a
`generate_series` well. With an estimate of one row, a nested loop looks
free, so it joined every allocation of a person to every working day and
then ran a function scan for each pair.

There are ways to steer the planner (`MATERIALIZED`, temporary tables with
`ANALYZE`, turning off nested loops for the session). All of them fight
the estimate instead of removing the work. So I changed the work.

## v3: count, do not expand

Working days in a range do not need rows. They need a count:

```
working days in [s, e] = weekdays_between(s, e) - off days in [s, e]
```

- `weekdays_between` is closed-form arithmetic: five per full week plus
  the weekdays in the remainder. It is a single SQL expression
  (migration `0002`), so the planner inlines it.
- Off days are the weekday holidays of the person's country plus their
  time off, with duplicates removed. They are few: about 2,700 rows for
  500 people in a quarter.

Then:

```
capacity  = weekly_hours / 5 * (weekdays in bucket - off days in bucket)
allocated = sum(hours_per_day * weekdays_between(s, e))
          - sum(hours_per_day for each off day inside [s, e])
```

where `[s, e]` is an allocation clipped to the bucket. The subtraction
form means nothing is grouped per allocation. Both parts are plain sums by
person, project and bucket.

The heatmap uses the same query with one bucket per ISO week. Each
allocation is split into the weeks it touches with
`generate_series(first_week, last_week)` computed from the dates, and off
days carry their week number. Joins are then on `(person_id, bucket)`,
which is selective enough that the remaining range test is cheap.

Result: 28 ms for a quarter, 94 ms for a year. The work now scales with
the number of allocations that touch the window, not with the number of
days.

The SQL lives in [api/internal/store/reports.go](../api/internal/store/reports.go).
`TestReportsMatchCapacityRules` generates random people, allocations and
time off, and checks every week of the heatmap and every person in the
report against the plain Go implementation in
[api/internal/capacity](../api/internal/capacity/capacity.go).

## Indexes

The obvious index is on the allocation dates. I tried
`(end_date, start_date)`:

| | 13 weeks |
| --- | --- |
| v3, no date index | 28 ms |
| v3, with `(end_date, start_date)` | 24 ms |

Postgres uses it (a bitmap heap scan instead of a 4 ms sequential scan of
37k rows), but it saves 4 ms. A B-tree on two dates is also a poor fit for
an overlap test: `end_date >= $1` matches every future allocation. If the
table grows into the millions of rows, the right index is GiST on
`daterange(start_date, end_date, '[]')` with an `&&` predicate. At this
size I left it out. An index has a write cost on every allocation save,
and this one does not pay for itself yet.

The indexes that matter are already there: the primary key on holidays
`(country_code, day)` and `time_off (person_id, start_date)`.

## Pre-aggregation: measured, not shipped

The other classic answer is to store weekly buckets ahead of time: a table
of `(person_id, project_id, week, hours)` and one of
`(person_id, week, capacity)`, and read them with a `GROUP BY`.

| | 13 weeks | 52 weeks |
| --- | --- | --- |
| v3, calculate on read | 28 ms | 94 ms |
| Pre-aggregated weekly tables | 11 ms | 33 ms |
| Building the tables for 3 years | 2 to 4 s | |

Reads are about 3x faster. The cost is on the write side:

- Every allocation save must rewrite the weeks it covers, inside the same
  transaction, or reports show stale numbers.
- A new public holiday, a change to someone's weekly hours or a new time
  off range changes capacity and allocated hours for many rows at once.
- A second copy of the truth needs a way to check and rebuild it.

At 28 to 94 ms the report is not the slow part of a page load. The
decision and the point where I would change it are in the
[ADR](adr/0001-capacity-model.md).

## Reproduce

```powershell
cd api
go run ./cmd/seed -scenario company
go run ./cmd/explain -query naive -from 2025-12-29 -to 2026-03-29
go run ./cmd/explain -query v1 -from 2025-12-29 -to 2026-03-29
go run ./cmd/explain -query v2 -from 2025-12-29 -to 2026-03-29
go run ./cmd/explain -query utilisation -from 2025-12-29 -to 2026-03-29
go run ./cmd/explain -query heatmap -from 2025-12-29 -to 2026-03-29
go run ./cmd/explain -query preagg -setup preagg -from 2025-12-29 -to 2026-03-29
```

Add `-plan=false` to skip the plan and `-runs 15` for more samples. The
explain tool connects to a running API's database if there is one, or
starts the embedded one.
