# ADR 0001: Capacity is calculated on read from date ranges

Status: accepted, December 2026

## Context

The planner answers two questions for any window of time:

- How many hours can a person work? (capacity)
- How many hours are they planned for? (allocated)

The inputs are:

- a person's weekly hours and country,
- allocations: a project, a date range and hours per working day,
- time off: date ranges per person,
- public holidays per country.

The rules:

- A person works Monday to Friday. Weekly hours are spread evenly, so
  daily capacity is weekly hours / 5. Someone on 20 hours a week has
  4 hours a day.
- A working day is a weekday that is not a holiday in the person's country
  and not inside one of their time off ranges.
- Capacity for a window is daily capacity times the working days in it.
- An allocation counts its hours per day on each working day in its range.
  Hours on weekends, holidays and time off do not count. Nobody is expected
  to work then, and counting them would make a holiday look like spare
  capacity on the next report.
- Utilisation is allocated / capacity. It is undefined when capacity is
  zero, and the UI shows "n/a" for it.

The rules are written once in Go
([api/internal/capacity](../../api/internal/capacity/capacity.go)) with
unit tests, and once in SQL for reports over many people. A test compares
the two on random data.

The real choice is where the daily numbers live. There are two common
models.

### Option A: precomputed daily buckets

Store one row per person per day (or per allocation per day) with the
hours. Reports become a `SUM ... GROUP BY`.

- Reads are simple and fast.
- Writes multiply. A six-month allocation is about 130 rows. At company
  scale the seed data would be 850k rows instead of 37k.
- Anything that changes the calendar has a wide blast radius. Adding a
  public holiday for Cyprus must touch every Cypriot's rows for that day.
  Changing someone from 40 to 32 hours rewrites their future.
- The ranges are still the source of truth, because that is what people
  edit. So the buckets are a second copy that can drift, and need a
  rebuild path.

### Option B: calculate on read

Store only the ranges. Compute working days when a report asks.

- One row per allocation. Edits touch one row, which also keeps optimistic
  locking simple: one version number per thing a person edits.
- Holidays, time off and weekly hours apply at once, with nothing to
  rebuild.
- The cost moves to reads. A naive query that expands ranges into days is
  slow and grows with history (see [performance.md](../performance.md)).

## Decision

Option B, calculated on read, with a query that counts working days
instead of expanding them:

```
working days in [s, e] = weekdays_between(s, e) - off days in [s, e]
```

`weekdays_between` is closed-form arithmetic. Off days (holidays and time
off) are a small set per person, so subtracting them is cheap. The
utilisation report takes 28 ms for 500 people over a quarter and 94 ms
over a year, against 1.2M allocation-days of seed data.

## Consequences

- Allocations stay as ranges. The UI edits ranges, the API stores ranges,
  and conflicts are detected per allocation with a `version` column.
- Holiday and time off changes need no background job.
- Two implementations of the rules exist (Go and SQL). The comparison test
  is what keeps them honest. A rule change must update both.
- Some rules are harder to express in closed form. Per-person working
  patterns (for example "Tuesdays and Thursdays only") would need a weekday
  mask in `weekdays_between`. Partial days off would need off days to carry
  hours. Neither is supported yet.
- Reads cost more than a bucket table. Measured, a weekly pre-aggregated
  table is about 3x faster to read (11 ms against 28 ms for a quarter).

## When to revisit

Add a pre-aggregated weekly table, maintained in the same transaction as
allocation writes, if one of these becomes true:

- the heatmap over the default 16 weeks takes more than about 200 ms at
  real customer size,
- reports need longer windows (multi-year forecasting) for thousands of
  people,
- reports must run on a read replica where expensive queries hurt others.

Even then, keep ranges as the source of truth and treat the weekly table
as a cache that can be rebuilt from them.
