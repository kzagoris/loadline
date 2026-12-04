# Loadline

A capacity planner. I split my week between a full-time job, part-time
university teaching and freelance bids. Loadline is where I plan that
time and see when I have said yes to too much. It works the same way for
a small team.

It tracks people, projects and allocations (a date range with hours per
day), subtracts time off and public holidays, and shows how full each
person is, week by week.

## What it does

- **People and projects.** Each person has weekly hours and a country.
  Projects have a client and a colour.
- **Allocations.** A person on a project from one date to another, for so
  many hours per working day.
- **Time off and public holidays.** Holidays are generated for Cyprus,
  Greece, the UK (England), Germany and the US, including Orthodox Easter
  dates for Cyprus and Greece.
- **Capacity and utilisation.** Capacity is weekly hours spread over
  Monday to Friday, minus holidays and time off. Utilisation is allocated
  hours divided by capacity.
- **Heatmap.** People by weeks, coloured by utilisation. It stays readable
  with 500 people: rows are virtualised, the header and names are sticky,
  and you can filter, sort by busiest or most free, and switch cells to
  free hours.
- **Utilisation report.** For any date range, by person (capacity,
  planned, free, utilisation) and by project (hours, people, share of
  their time). Click a project to see who works on it.
- **Edit conflicts.** Every allocation has a version number. If two people
  edit the same allocation, the second save gets a 409. The UI then shows
  each changed field as it was, as they saved it and as you changed it,
  and lets you keep yours or take theirs.

## Run it

You need Go 1.27 (as in `api/go.mod`) and Node 22 or later. I use Go 1.27 and Node 24. No database install is
needed: the API starts an embedded PostgreSQL 17 and keeps its data in
`api/.data`. The first start downloads the Postgres binaries (about 25 MB).

API, on http://localhost:8080:

```powershell
cd api; go run ./cmd/server
```

Frontend, on http://localhost:5173 (it proxies `/api` to the API):

```powershell
cd web; npm install; npm run dev
```

Sample data. Run it while the API is running, or on its own. It deletes
existing data first.

```powershell
cd api; go run ./cmd/seed
```

The default is my own week plus four colleagues. For company-scale data
(500 people, 37k allocations, about 1.2 million allocation-days):

```powershell
cd api; go run ./cmd/seed -scenario company
```

To use your own Postgres instead of the embedded one, set `DATABASE_URL`.
`docker-compose.yml` starts one if you have Docker:

```powershell
docker compose up -d
$env:DATABASE_URL = "postgres://postgres:postgres@localhost:5432/loadline?sslmode=disable"
cd api; go run ./cmd/server
```

Migrations run on start.

### Try the conflict handling

Open the Planner in two browser tabs. Put a different name in "Editing as"
in each. Open the same allocation in both, change it in one and save, then
change it in the other and save. The second tab shows what changed.

## Tests

```powershell
cd api; go test ./...
```

```powershell
cd web; npm test
```

The Go tests cover:

- the capacity rules: part-time hours, holidays, time off overlapping a
  holiday, allocations across weekends, clipping to a window, utilisation
  with zero capacity, and my own mixed week
  (`internal/capacity`),
- holiday dates, including Orthodox and Western Easter (`internal/holidays`),
- optimistic locking against a real Postgres: a stale update returns a
  conflict with the current row and the changed fields, a retry on the new
  version wins, eight concurrent writers produce exactly one winner, and
  deletes check the version too (`internal/store`),
- that the SQL reports match the Go rules week by week on random data
  (`TestReportsMatchCapacityRules`).

The store tests start their own embedded Postgres on port 5499, or use
`TEST_DATABASE_URL` if set.

The Vitest tests cover the three-way conflict comparison and merge, the
editor's 409 flow (keep mine retries on their version, take theirs
discards), the report tables, and the date and utilisation helpers.

## Design decisions

- **Ranges, calculated on read.** Allocations are stored as date ranges,
  not daily rows. Reports count working days with arithmetic instead of
  expanding ranges into days. See
  [docs/adr/0001-capacity-model.md](docs/adr/0001-capacity-model.md).
- **The report query was measured, not guessed.**
  [docs/performance.md](docs/performance.md) goes from a 612 ms naive query
  to 28 ms, including a version that was slower because the planner
  misestimated it, and a pre-aggregated table that I measured and did not
  ship.
- **Rules in one place, twice.** The capacity rules are plain Go in
  `internal/capacity`. The SQL in `internal/store/reports.go` implements
  the same rules for many people at once. A test keeps them in step.
- **Optimistic locking with a version column.** `UPDATE ... WHERE id = $1
  AND version = $2`. No row means someone else saved first, so the API
  reads the current row and returns it with a 409. Deletes need the
  version too. "Keep mine" applies the fields you changed on top of their
  version, so their edits to other fields survive.
- **Standard library HTTP.** `net/http` with Go 1.22 route patterns, `pgx`
  for Postgres and hand-written SQL. Migrations are numbered SQL files
  embedded in the binary.
- **No login.** This is a personal tool. "Editing as" sends a name in an
  `X-User` header so a conflict can say who changed what.

## Layout

```
api/
  cmd/server     the HTTP API
  cmd/seed       sample data (personal or company scale)
  cmd/explain    times report queries and prints their plans
  internal/capacity  capacity rules in plain Go
  internal/holidays  public holiday generator
  internal/store     SQL: CRUD, optimistic locking, reports
  internal/httpapi   JSON handlers
  internal/db        connection, embedded Postgres, migrations
web/
  src/views          heatmap, planner, report, people, projects
  src/components     allocation editor and conflict panel
  src/lib            dates, utilisation bands, conflict merge
docs/
  adr/               decision records
  performance.md     the report query, before and after
  plans/             EXPLAIN ANALYZE output for each version
```

## Not done yet

- Partial days off (half days) and per-person working patterns. Everyone
  works Monday to Friday with even hours.
- Holiday substitute days (a holiday on a Sunday moved to Monday), and
  editing holidays from the UI. They can be edited in the database.
- Drag to create or resize allocations on the timeline. Allocations are
  edited in a form.
- Tentative versus confirmed allocations, which would suit freelance bids.
- Authentication and per-team access.
- Pagination of the people list beyond the first 1,000 rows in the People
  tab. The heatmap and report handle all of them.
