package capacity

import (
	"math"
	"testing"
	"time"
)

func d(s string) Day {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return t
}

func rng(a, b string) Range { return Range{Start: d(a), End: d(b)} }

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// Week of Monday 2026-04-06 to Sunday 2026-04-12. Orthodox Good Friday is
// 2026-04-10 and Orthodox Easter Monday is 2026-04-13.
var cyprusEaster = []Day{d("2026-04-10"), d("2026-04-12"), d("2026-04-13")}

func TestFullWeekNoHolidays(t *testing.T) {
	cal := NewCalendar(nil, nil)
	got := Capacity(40, cal, rng("2026-03-02", "2026-03-08"))
	if !near(got, 40) {
		t.Fatalf("capacity = %v, want 40", got)
	}
}

func TestPartTimeSpreadsEvenly(t *testing.T) {
	cal := NewCalendar(nil, nil)
	// 20 hours a week is 4 hours a day. Mon to Wed is 12 hours.
	got := Capacity(20, cal, rng("2026-03-02", "2026-03-04"))
	if !near(got, 12) {
		t.Fatalf("capacity = %v, want 12", got)
	}
}

func TestHolidayReducesCapacity(t *testing.T) {
	cal := NewCalendar(cyprusEaster, nil)
	// Good Friday removes one of five days. Easter Sunday is a weekend anyway.
	got := Capacity(40, cal, rng("2026-04-06", "2026-04-12"))
	if !near(got, 32) {
		t.Fatalf("capacity = %v, want 32", got)
	}
}

func TestTimeOffReducesCapacity(t *testing.T) {
	cal := NewCalendar(nil, []Range{rng("2026-03-03", "2026-03-04")})
	got := Capacity(40, cal, rng("2026-03-02", "2026-03-08"))
	if !near(got, 24) {
		t.Fatalf("capacity = %v, want 24", got)
	}
}

func TestTimeOffOverlappingHolidayIsNotCountedTwice(t *testing.T) {
	cal := NewCalendar(cyprusEaster, []Range{rng("2026-04-09", "2026-04-14")})
	// Week of 6 April: Thu off, Fri holiday and off. Three days left.
	got := Capacity(40, cal, rng("2026-04-06", "2026-04-12"))
	if !near(got, 24) {
		t.Fatalf("capacity = %v, want 24", got)
	}
}

func TestAllocatedSkipsNonWorkingDays(t *testing.T) {
	cal := NewCalendar(cyprusEaster, []Range{rng("2026-04-07", "2026-04-07")})
	allocs := []Allocation{
		// 6 hours a day across Easter week and the weekend.
		{Range: rng("2026-04-06", "2026-04-13"), HoursPerDay: 6},
	}
	// Working days in the week: Mon, Wed, Thu (Tue off, Fri holiday).
	got := Allocated(allocs, cal, rng("2026-04-06", "2026-04-12"))
	if !near(got, 18) {
		t.Fatalf("allocated = %v, want 18", got)
	}
}

func TestAllocatedClipsToPeriod(t *testing.T) {
	cal := NewCalendar(nil, nil)
	allocs := []Allocation{
		{Range: rng("2026-01-01", "2026-12-31"), HoursPerDay: 2},
		{Range: rng("2026-03-05", "2026-03-20"), HoursPerDay: 4}, // Thu, Fri in week
		{Range: rng("2026-05-01", "2026-05-31"), HoursPerDay: 8}, // outside
	}
	got := Allocated(allocs, cal, rng("2026-03-02", "2026-03-08"))
	if want := 2.0*5 + 4*2; !near(got, want) {
		t.Fatalf("allocated = %v, want %v", got, want)
	}
}

func TestUtilisation(t *testing.T) {
	if u, ok := Utilisation(30, 40); !ok || !near(u, 0.75) {
		t.Fatalf("utilisation = %v %v", u, ok)
	}
	if u, ok := Utilisation(45, 40); !ok || !near(u, 1.125) {
		t.Fatalf("over allocation should exceed 1, got %v", u)
	}
	if _, ok := Utilisation(10, 0); ok {
		t.Fatal("zero capacity must be undefined")
	}
}

func TestWeekStart(t *testing.T) {
	cases := map[string]string{
		"2026-12-04": "2026-11-30", // Friday
		"2026-11-30": "2026-11-30", // Monday
		"2026-12-06": "2026-11-30", // Sunday
	}
	for in, want := range cases {
		if got := WeekStart(d(in)).Format(time.DateOnly); got != want {
			t.Errorf("WeekStart(%s) = %s, want %s", in, got, want)
		}
	}
}

func TestWeeklyClipsEdges(t *testing.T) {
	cal := NewCalendar(nil, nil)
	allocs := []Allocation{{Range: rng("2026-03-01", "2026-03-31"), HoursPerDay: 8}}
	// Wed 4 March to Tue 10 March: two weeks, 3 and 2 working days.
	weeks := Weekly(40, cal, allocs, rng("2026-03-04", "2026-03-10"))
	if len(weeks) != 2 {
		t.Fatalf("got %d weeks", len(weeks))
	}
	if !near(weeks[0].Capacity, 24) || !near(weeks[1].Capacity, 16) {
		t.Fatalf("capacities %v %v", weeks[0].Capacity, weeks[1].Capacity)
	}
	if !near(weeks[0].Allocated, 24) || !near(weeks[1].Allocated, 16) {
		t.Fatalf("allocated %v %v", weeks[0].Allocated, weeks[1].Allocated)
	}
}

// The user's own week: a 40 hour job, 8 hours teaching, freelance bids.
// Weekly hours of 50 mean 10 hours a day of capacity.
func TestMixedWorkWeek(t *testing.T) {
	cal := NewCalendar(nil, nil)
	week := rng("2026-03-02", "2026-03-08")
	allocs := []Allocation{
		{Range: rng("2026-01-01", "2026-12-31"), HoursPerDay: 8},   // job
		{Range: rng("2026-02-02", "2026-05-29"), HoursPerDay: 1.6}, // teaching, 8 h/week
		{Range: rng("2026-03-04", "2026-03-06"), HoursPerDay: 2},   // freelance bid
	}
	capacity := Capacity(50, cal, week)
	allocated := Allocated(allocs, cal, week)
	u, _ := Utilisation(allocated, capacity)
	if !near(capacity, 50) || !near(allocated, 54) || !near(u, 1.08) {
		t.Fatalf("capacity %v allocated %v utilisation %v", capacity, allocated, u)
	}
}
