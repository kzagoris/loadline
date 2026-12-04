// Command seed fills the database with sample data. It deletes existing
// data first.
//
//	go run ./cmd/seed                      # my own week plus a small team
//	go run ./cmd/seed -scenario company    # 500 people, about a million allocation-days
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"math/rand/v2"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"loadline/internal/db"
	"loadline/internal/store"
)

func main() {
	scenario := flag.String("scenario", "personal", "personal or company")
	people := flag.Int("people", 500, "people in the company scenario")
	projects := flag.Int("projects", 80, "projects in the company scenario")
	dataDir := flag.String("data", ".data", "embedded Postgres data directory")
	seed := flag.Uint64("seed", 42, "random seed")
	flag.Parse()

	ctx := context.Background()
	pool, closeDB, err := db.Open(ctx, *dataDir)
	if err != nil {
		log.Fatal(err)
	}
	defer closeDB()

	if _, err := pool.Exec(ctx,
		`TRUNCATE people, projects, allocations, time_off RESTART IDENTITY CASCADE`); err != nil {
		log.Fatal(err)
	}
	st := store.New(pool)
	if err := st.EnsureHolidays(ctx, 2024, 2028); err != nil {
		log.Fatal(err)
	}

	start := time.Now()
	switch *scenario {
	case "personal":
		err = seedPersonal(ctx, st)
	case "company":
		err = seedCompany(ctx, pool, *people, *projects, rand.New(rand.NewPCG(*seed, 7)))
	default:
		err = fmt.Errorf("unknown scenario %q", *scenario)
	}
	if err != nil {
		log.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `ANALYZE`); err != nil {
		log.Fatal(err)
	}
	report(ctx, pool)
	fmt.Fprintf(os.Stderr, "seeded in %s\n", time.Since(start).Round(time.Millisecond))
}

func d(s string) store.Date {
	v, err := store.ParseDate(s)
	if err != nil {
		panic(err)
	}
	return v
}

// seedPersonal is my own split: a full-time job, a university course and
// freelance bids, plus a few colleagues to show the team views.
func seedPersonal(ctx context.Context, st *store.Store) error {
	year := time.Now().Year()
	y := func(md string) store.Date { return d(fmt.Sprintf("%d-%s", year, md)) }

	me, err := st.CreatePerson(ctx, store.Person{Name: "Kostas", CountryCode: "CY", WeeklyHours: 50})
	if err != nil {
		return err
	}
	job, _ := st.CreateProject(ctx, store.Project{Name: "Day job", Client: "Employer", Color: "#2563eb"})
	teaching, _ := st.CreateProject(ctx, store.Project{Name: "Databases course", Client: "University", Color: "#16a34a"})
	bidA, _ := st.CreateProject(ctx, store.Project{Name: "Booking site rebuild", Client: "Freelance bid", Color: "#f59e0b"})
	bidB, _ := st.CreateProject(ctx, store.Project{Name: "Reporting dashboard", Client: "Freelance bid", Color: "#db2777"})

	var allocs []store.Allocation
	// The job and the course repeat every year. Bids are one-off.
	for _, yr := range []int{year, year + 1} {
		at := func(md string) store.Date { return d(fmt.Sprintf("%d-%s", yr, md)) }
		allocs = append(allocs,
			store.Allocation{PersonID: me.ID, ProjectID: job.ID, StartDate: at("01-01"), EndDate: at("12-31"), HoursPerDay: 8, Note: "Full-time"},
			store.Allocation{PersonID: me.ID, ProjectID: teaching.ID, StartDate: at("02-02"), EndDate: at("05-29"), HoursPerDay: 1.6, Note: "Spring semester, 8 h a week"},
			store.Allocation{PersonID: me.ID, ProjectID: teaching.ID, StartDate: at("09-14"), EndDate: at("12-18"), HoursPerDay: 1.6, Note: "Autumn semester"},
		)
	}
	allocs = append(allocs,
		store.Allocation{PersonID: me.ID, ProjectID: bidA.ID, StartDate: y("03-02"), EndDate: y("04-24"), HoursPerDay: 1, Note: "If the bid is accepted"},
		store.Allocation{PersonID: me.ID, ProjectID: bidB.ID, StartDate: y("10-05"), EndDate: y("11-27"), HoursPerDay: 1.5},
		store.Allocation{PersonID: me.ID, ProjectID: bidA.ID, StartDate: d(fmt.Sprintf("%d-01-11", year+1)), EndDate: d(fmt.Sprintf("%d-03-26", year+1)), HoursPerDay: 2, Note: "Phase two, if it goes ahead"},
	)

	team := []store.Person{
		{Name: "Maria", CountryCode: "CY", WeeklyHours: 40},
		{Name: "Nikos", CountryCode: "GR", WeeklyHours: 40},
		{Name: "Hannah", CountryCode: "DE", WeeklyHours: 32},
		{Name: "Sam", CountryCode: "GB", WeeklyHours: 20},
	}
	for i, p := range team {
		created, err := st.CreatePerson(ctx, p)
		if err != nil {
			return err
		}
		allocs = append(allocs,
			store.Allocation{PersonID: created.ID, ProjectID: bidA.ID, StartDate: y("03-02"), EndDate: y("06-26"), HoursPerDay: float64(4 + i)},
			store.Allocation{PersonID: created.ID, ProjectID: bidB.ID, StartDate: y("06-01"), EndDate: d(fmt.Sprintf("%d-04-30", year+1)), HoursPerDay: float64(3 + i%3)},
		)
		if _, err := st.CreateTimeOff(ctx, store.TimeOff{PersonID: created.ID,
			StartDate: y("08-03"), EndDate: y("08-14"), Reason: "Summer leave"}); err != nil {
			return err
		}
	}
	for _, a := range allocs {
		if _, err := st.CreateAllocation(ctx, a, "seed"); err != nil {
			return err
		}
	}
	_, err = st.CreateTimeOff(ctx, store.TimeOff{PersonID: me.ID,
		StartDate: y("08-10"), EndDate: y("08-21"), Reason: "Summer leave"})
	return err
}

var firstNames = []string{"Maria", "Andreas", "Elena", "Giorgos", "Sofia", "Nikos", "Anna", "Christos",
	"Hannah", "Lukas", "Emma", "Oliver", "Amelia", "James", "Olivia", "Noah", "Mia", "Leon", "Chloe", "Ethan"}
var lastNames = []string{"Georgiou", "Christodoulou", "Papadopoulos", "Ioannou", "Konstantinou", "Smith",
	"Jones", "Taylor", "Brown", "Müller", "Schmidt", "Fischer", "Johnson", "Williams", "Garcia", "Miller"}
var countries = []string{"CY", "CY", "CY", "GR", "GR", "GB", "GB", "DE", "US", "US"}
var colors = []string{"#2563eb", "#16a34a", "#f59e0b", "#db2777", "#7c3aed", "#0891b2", "#dc2626", "#65a30d"}

// seedCompany writes people, projects, allocations and time off for 2025
// to 2027 with COPY. Each person works on up to three parallel tracks of
// back-to-back allocations, which gives about a million allocation-days.
func seedCompany(ctx context.Context, pool *pgxpool.Pool, nPeople, nProjects int, rnd *rand.Rand) error {
	from := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2027, 12, 31, 0, 0, 0, 0, time.UTC)

	var peopleRows, projectRows [][]any
	for i := range nPeople {
		name := fmt.Sprintf("%s %s %d", firstNames[rnd.IntN(len(firstNames))], lastNames[rnd.IntN(len(lastNames))], i+1)
		hours := []float64{40, 40, 40, 40, 37.5, 32, 20}[rnd.IntN(7)]
		peopleRows = append(peopleRows, []any{name, countries[rnd.IntN(len(countries))], hours})
	}
	for i := range nProjects {
		projectRows = append(projectRows, []any{fmt.Sprintf("Project %03d", i+1),
			fmt.Sprintf("Client %02d", rnd.IntN(30)+1), colors[i%len(colors)]})
	}
	if _, err := pool.CopyFrom(ctx, pgx.Identifier{"people"},
		[]string{"name", "country_code", "weekly_hours"}, pgx.CopyFromRows(peopleRows)); err != nil {
		return err
	}
	if _, err := pool.CopyFrom(ctx, pgx.Identifier{"projects"},
		[]string{"name", "client", "color"}, pgx.CopyFromRows(projectRows)); err != nil {
		return err
	}

	var allocRows, offRows [][]any
	for pid := 1; pid <= nPeople; pid++ {
		tracks := 2 + rnd.IntN(2)
		for range tracks {
			day := from.AddDate(0, 0, rnd.IntN(20))
			for day.Before(to) {
				length := 5 + rnd.IntN(56)
				end := day.AddDate(0, 0, length-1)
				if end.After(to) {
					end = to
				}
				hours := float64(1+rnd.IntN(8)) / 2 // 0.5 to 4 hours a day
				allocRows = append(allocRows, []any{int64(pid), int64(1 + rnd.IntN(nProjects)),
					day, end, hours, "seed"})
				day = end.AddDate(0, 0, 1+rnd.IntN(10)) // small gap between allocations
			}
		}
		for y := 2025; y <= 2027; y++ {
			for range 3 {
				start := time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, rnd.IntN(355))
				offRows = append(offRows, []any{int64(pid), start, start.AddDate(0, 0, rnd.IntN(9)), "Leave"})
			}
		}
	}
	if _, err := pool.CopyFrom(ctx, pgx.Identifier{"allocations"},
		[]string{"person_id", "project_id", "start_date", "end_date", "hours_per_day", "updated_by"},
		pgx.CopyFromRows(allocRows)); err != nil {
		return err
	}
	_, err := pool.CopyFrom(ctx, pgx.Identifier{"time_off"},
		[]string{"person_id", "start_date", "end_date", "reason"}, pgx.CopyFromRows(offRows))
	return err
}

func report(ctx context.Context, pool *pgxpool.Pool) {
	var people, projects, allocs, calendarDays, workdays int64
	pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM people), (SELECT count(*) FROM projects),
		(SELECT count(*) FROM allocations),
		(SELECT coalesce(sum(end_date - start_date + 1), 0) FROM allocations)`).
		Scan(&people, &projects, &allocs, &calendarDays)
	pool.QueryRow(ctx, `SELECT count(*) FROM allocations a,
		generate_series(a.start_date, a.end_date, interval '1 day') g
		WHERE extract(isodow FROM g) < 6`).Scan(&workdays)
	fmt.Printf("people %d, projects %d, allocations %d\n", people, projects, allocs)
	fmt.Printf("allocation-days: %d calendar days, %d weekdays\n", calendarDays, workdays)
}
