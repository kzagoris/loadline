package store_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kzagoris/loadline/api/internal/capacity"
	"github.com/kzagoris/loadline/api/internal/db"
	"github.com/kzagoris/loadline/api/internal/store"
)

var testPool *pgxpool.Pool

// TestMain starts a throwaway embedded Postgres on its own port, unless
// TEST_DATABASE_URL points at an existing database.
func TestMain(m *testing.M) {
	ctx := context.Background()
	url := os.Getenv("TEST_DATABASE_URL")
	var stop func()
	if url == "" {
		tmp, err := os.MkdirTemp("", "loadline-test-*")
		if err != nil {
			panic(err)
		}
		// Reuse the binary cache of the dev database so tests do not
		// download Postgres again.
		stop, err = db.StartEmbedded(tmp, filepath.Join("..", "..", ".data", "cache"), 5499, "loadline_test")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		url = "postgres://postgres:postgres@localhost:5499/loadline_test?sslmode=disable"
		defer os.RemoveAll(tmp)
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		panic(err)
	}
	if err := db.Migrate(ctx, pool); err != nil {
		panic(err)
	}
	testPool = pool
	code := m.Run()
	pool.Close()
	if stop != nil {
		stop()
	}
	os.Exit(code)
}

func reset(t *testing.T) *store.Store {
	t.Helper()
	_, err := testPool.Exec(context.Background(),
		`TRUNCATE people, projects, allocations, time_off, holidays RESTART IDENTITY CASCADE`)
	if err != nil {
		t.Fatal(err)
	}
	return store.New(testPool)
}

func date(s string) store.Date {
	d, err := store.ParseDate(s)
	if err != nil {
		panic(err)
	}
	return d
}

func fixture(t *testing.T, s *store.Store) (store.Person, store.Project) {
	t.Helper()
	ctx := context.Background()
	p, err := s.CreatePerson(ctx, store.Person{Name: "Kostas", CountryCode: "CY", WeeklyHours: 40})
	if err != nil {
		t.Fatal(err)
	}
	pr, err := s.CreateProject(ctx, store.Project{Name: "University teaching"})
	if err != nil {
		t.Fatal(err)
	}
	return p, pr
}

func TestUpdateWithStaleVersionConflicts(t *testing.T) {
	s := reset(t)
	ctx := context.Background()
	p, pr := fixture(t, s)

	created, err := s.CreateAllocation(ctx, store.Allocation{
		PersonID: p.ID, ProjectID: pr.ID,
		StartDate: date("2026-03-02"), EndDate: date("2026-03-13"), HoursPerDay: 4,
	}, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if created.Version != 1 {
		t.Fatalf("new allocation version = %d", created.Version)
	}

	// Alice and Bob both read version 1.
	alice, bob := created, created
	alice.HoursPerDay = 6
	bob.EndDate = date("2026-03-20")
	bob.Note = "extended"

	saved, err := s.UpdateAllocation(ctx, alice, "alice")
	if err != nil {
		t.Fatalf("first writer should win: %v", err)
	}
	if saved.Version != 2 || saved.UpdatedBy != "alice" {
		t.Fatalf("after save: version %d by %q", saved.Version, saved.UpdatedBy)
	}

	_, err = s.UpdateAllocation(ctx, bob, "bob")
	var ce *store.ConflictError
	if !errors.As(err, &ce) {
		t.Fatalf("expected conflict, got %v", err)
	}
	if ce.Current.Version != 2 || ce.Current.HoursPerDay != 6 {
		t.Fatalf("conflict should carry the current row, got %+v", ce.Current)
	}
	fields := map[string]bool{}
	for _, c := range ce.Changes {
		fields[c.Field] = true
	}
	if !fields["hours_per_day"] || !fields["end_date"] || !fields["note"] || len(fields) != 3 {
		t.Fatalf("changes = %+v", ce.Changes)
	}

	// Bob keeps his version: he retries on top of the current version.
	bob.Version = ce.Current.Version
	final, err := s.UpdateAllocation(ctx, bob, "bob")
	if err != nil {
		t.Fatalf("retry on current version: %v", err)
	}
	if final.Version != 3 || final.HoursPerDay != 4 || final.EndDate.String() != "2026-03-20" {
		t.Fatalf("final = %+v", final)
	}
}

func TestConcurrentUpdatesOnlyOneWins(t *testing.T) {
	s := reset(t)
	ctx := context.Background()
	p, pr := fixture(t, s)
	a, err := s.CreateAllocation(ctx, store.Allocation{
		PersonID: p.ID, ProjectID: pr.ID,
		StartDate: date("2026-03-02"), EndDate: date("2026-03-02"), HoursPerDay: 1,
	}, "")
	if err != nil {
		t.Fatal(err)
	}

	const writers = 8
	results := make(chan error, writers)
	for i := range writers {
		go func() {
			edit := a
			edit.HoursPerDay = float64(i + 2)
			_, err := s.UpdateAllocation(ctx, edit, fmt.Sprintf("w%d", i))
			results <- err
		}()
	}
	wins, conflicts := 0, 0
	for range writers {
		err := <-results
		var ce *store.ConflictError
		switch {
		case err == nil:
			wins++
		case errors.As(err, &ce):
			conflicts++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if wins != 1 || conflicts != writers-1 {
		t.Fatalf("wins %d conflicts %d", wins, conflicts)
	}
}

func TestDeleteChecksVersion(t *testing.T) {
	s := reset(t)
	ctx := context.Background()
	p, pr := fixture(t, s)
	a, _ := s.CreateAllocation(ctx, store.Allocation{
		PersonID: p.ID, ProjectID: pr.ID,
		StartDate: date("2026-03-02"), EndDate: date("2026-03-06"), HoursPerDay: 2,
	}, "")
	edited := a
	edited.Note = "changed"
	if _, err := s.UpdateAllocation(ctx, edited, ""); err != nil {
		t.Fatal(err)
	}

	var ce *store.ConflictError
	if err := s.DeleteAllocation(ctx, a.ID, a.Version); !errors.As(err, &ce) {
		t.Fatalf("delete with stale version: %v", err)
	}
	if err := s.DeleteAllocation(ctx, a.ID, a.Version+1); err != nil {
		t.Fatalf("delete with current version: %v", err)
	}
	if err := s.DeleteAllocation(ctx, a.ID, a.Version+1); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("delete twice: %v", err)
	}
	if _, err := s.UpdateAllocation(ctx, edited, ""); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("update deleted row: %v", err)
	}
}

func TestValidation(t *testing.T) {
	s := reset(t)
	ctx := context.Background()
	p, pr := fixture(t, s)
	_, err := s.CreateAllocation(ctx, store.Allocation{
		PersonID: p.ID, ProjectID: pr.ID,
		StartDate: date("2026-03-10"), EndDate: date("2026-03-02"), HoursPerDay: 2,
	}, "")
	var ve *store.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("expected validation error, got %v", err)
	}
	if _, err := s.CreatePerson(ctx, store.Person{Name: "X", CountryCode: "ZZ"}); !errors.As(err, &ve) {
		t.Fatalf("unknown country should fail: %v", err)
	}
}

// TestReportsMatchCapacityRules generates random data and checks that the
// SQL reports agree with the Go reference implementation, week by week.
func TestReportsMatchCapacityRules(t *testing.T) {
	s := reset(t)
	ctx := context.Background()
	if err := s.EnsureHolidays(ctx, 2026, 2026); err != nil {
		t.Fatal(err)
	}
	rnd := rand.New(rand.NewPCG(1, 2))
	countries := []string{"CY", "GR", "GB", "DE", "US"}

	var projects []store.Project
	for i := range 4 {
		pr, err := s.CreateProject(ctx, store.Project{Name: fmt.Sprintf("P%d", i)})
		if err != nil {
			t.Fatal(err)
		}
		projects = append(projects, pr)
	}

	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	randRange := func(maxLen int) (store.Date, store.Date) {
		start := base.AddDate(0, 0, rnd.IntN(330))
		return store.NewDate(start), store.NewDate(start.AddDate(0, 0, rnd.IntN(maxLen)))
	}

	type expect struct {
		person  store.Person
		allocs  []capacity.Allocation
		timeOff []capacity.Range
	}
	var people []*expect
	for i := range 12 {
		p, err := s.CreatePerson(ctx, store.Person{
			Name: fmt.Sprintf("Person %02d", i), CountryCode: countries[i%len(countries)],
			WeeklyHours: float64(10 + rnd.IntN(35)),
		})
		if err != nil {
			t.Fatal(err)
		}
		e := &expect{person: p}
		for range 1 + rnd.IntN(10) {
			a, b := randRange(60)
			hours := float64(1+rnd.IntN(16)) / 2
			if _, err := s.CreateAllocation(ctx, store.Allocation{
				PersonID: p.ID, ProjectID: projects[rnd.IntN(len(projects))].ID,
				StartDate: a, EndDate: b, HoursPerDay: hours,
			}, ""); err != nil {
				t.Fatal(err)
			}
			e.allocs = append(e.allocs, capacity.Allocation{Range: capacity.Range{Start: a.Time, End: b.Time}, HoursPerDay: hours})
		}
		for range rnd.IntN(4) {
			a, b := randRange(10)
			if _, err := s.CreateTimeOff(ctx, store.TimeOff{PersonID: p.ID, StartDate: a, EndDate: b}); err != nil {
				t.Fatal(err)
			}
			e.timeOff = append(e.timeOff, capacity.Range{Start: a.Time, End: b.Time})
		}
		people = append(people, e)
	}

	from, to := date("2026-02-04"), date("2026-07-15")
	hm, err := s.Heatmap(ctx, from, to)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := s.Utilisation(ctx, from, to)
	if err != nil {
		t.Fatal(err)
	}
	if len(hm.Rows) != len(people) {
		t.Fatalf("heatmap rows %d", len(hm.Rows))
	}

	hols, _ := s.ListHolidays(ctx, "", date("2026-01-01"), date("2026-12-31"))
	byCountry := map[string][]time.Time{}
	for _, h := range hols {
		byCountry[h.CountryCode] = append(byCountry[h.CountryCode], h.Day.Time)
	}

	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-6 }
	for i, e := range people {
		cal := capacity.NewCalendar(byCountry[e.person.CountryCode], e.timeOff)
		row := hm.Rows[i]
		if row.PersonID != e.person.ID {
			t.Fatalf("row order: %d vs %d", row.PersonID, e.person.ID)
		}
		for wi, w := range hm.Weeks {
			week := capacity.Range{Start: w.Time, End: w.AddDate(0, 0, 6)}
			wantCap := capacity.Capacity(e.person.WeeklyHours, cal, week)
			wantAlloc := capacity.Allocated(e.allocs, cal, week)
			got := row.Cells[wi]
			if !near(got.Capacity, wantCap) || !near(got.Allocated, wantAlloc) {
				t.Errorf("%s week %s: got %+v, want capacity %v allocated %v",
					e.person.Name, w, got, wantCap, wantAlloc)
			}
		}

		period := capacity.Range{Start: from.Time, End: to.Time}
		pu := rep.People[i]
		if !near(pu.Capacity, capacity.Capacity(e.person.WeeklyHours, cal, period)) ||
			!near(pu.Allocated, capacity.Allocated(e.allocs, cal, period)) {
			t.Errorf("%s utilisation report: %+v", e.person.Name, pu)
		}
	}
}
