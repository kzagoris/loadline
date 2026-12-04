// Package capacity holds the rules for capacity and utilisation.
//
// The rules, in one place:
//
//   - A person works Monday to Friday. Their weekly hours are spread evenly,
//     so daily capacity is weekly hours / 5.
//   - A working day is a weekday that is not a public holiday in the
//     person's country and is not covered by one of their time off ranges.
//   - Capacity for a period is daily capacity times the working days in it.
//   - An allocation adds its hours per day on every working day inside its
//     date range. Allocated hours on holidays, time off and weekends do not
//     count, because no one is expected to work then.
//   - Utilisation is allocated hours / capacity. It is undefined when
//     capacity is zero (for example a week fully on leave).
//
// The SQL report queries in the store package implement the same rules
// for many people at once. Tests compare both.
package capacity

import "time"

// Day is a calendar date at midnight UTC.
type Day = time.Time

// Range is an inclusive date range.
type Range struct {
	Start Day
	End   Day
}

// Contains reports whether d falls inside the range.
func (r Range) Contains(d Day) bool {
	return !d.Before(r.Start) && !d.After(r.End)
}

// Calendar answers whether a given day is a working day for one person.
type Calendar struct {
	Holidays map[Day]bool
	TimeOff  []Range
}

// NewCalendar builds a calendar from holiday dates and time off ranges.
func NewCalendar(holidays []Day, timeOff []Range) Calendar {
	h := make(map[Day]bool, len(holidays))
	for _, d := range holidays {
		h[Truncate(d)] = true
	}
	return Calendar{Holidays: h, TimeOff: timeOff}
}

// Truncate drops the time of day and the location.
func Truncate(t time.Time) Day {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// IsWorkingDay applies the working day rule.
func (c Calendar) IsWorkingDay(d Day) bool {
	if wd := d.Weekday(); wd == time.Saturday || wd == time.Sunday {
		return false
	}
	if c.Holidays[d] {
		return false
	}
	for _, r := range c.TimeOff {
		if r.Contains(d) {
			return false
		}
	}
	return true
}

// WorkingDays counts working days in an inclusive range.
func (c Calendar) WorkingDays(r Range) int {
	n := 0
	for d := r.Start; !d.After(r.End); d = d.AddDate(0, 0, 1) {
		if c.IsWorkingDay(d) {
			n++
		}
	}
	return n
}

// DailyCapacity spreads weekly hours over five working days.
func DailyCapacity(weeklyHours float64) float64 {
	return weeklyHours / 5
}

// Capacity is the hours a person can work in a period.
func Capacity(weeklyHours float64, cal Calendar, period Range) float64 {
	return DailyCapacity(weeklyHours) * float64(cal.WorkingDays(period))
}

// Allocation is the part of an allocation the rules need.
type Allocation struct {
	Range
	HoursPerDay float64
}

// Allocated sums the hours of allocations on working days inside period.
func Allocated(allocs []Allocation, cal Calendar, period Range) float64 {
	total := 0.0
	for _, a := range allocs {
		r, ok := Intersect(a.Range, period)
		if !ok {
			continue
		}
		total += a.HoursPerDay * float64(cal.WorkingDays(r))
	}
	return total
}

// Intersect returns the overlap of two ranges.
func Intersect(a, b Range) (Range, bool) {
	start := a.Start
	if b.Start.After(start) {
		start = b.Start
	}
	end := a.End
	if b.End.Before(end) {
		end = b.End
	}
	if end.Before(start) {
		return Range{}, false
	}
	return Range{Start: start, End: end}, true
}

// Utilisation returns allocated / capacity. ok is false when capacity is
// zero, so callers can show "no capacity" instead of infinity.
func Utilisation(allocated, capacity float64) (ratio float64, ok bool) {
	if capacity <= 0 {
		return 0, false
	}
	return allocated / capacity, true
}

// WeekStart returns the Monday of the ISO week that contains d.
func WeekStart(d Day) Day {
	offset := (int(d.Weekday()) + 6) % 7 // Monday = 0
	return Truncate(d).AddDate(0, 0, -offset)
}

// Week is one row of a weekly breakdown.
type Week struct {
	Start     Day
	Capacity  float64
	Allocated float64
}

// Weekly splits a period into ISO weeks and computes each week. The first
// and last week are clipped to the period.
func Weekly(weeklyHours float64, cal Calendar, allocs []Allocation, period Range) []Week {
	var weeks []Week
	for ws := WeekStart(period.Start); !ws.After(period.End); ws = ws.AddDate(0, 0, 7) {
		r, _ := Intersect(Range{Start: ws, End: ws.AddDate(0, 0, 6)}, period)
		weeks = append(weeks, Week{
			Start:     ws,
			Capacity:  Capacity(weeklyHours, cal, r),
			Allocated: Allocated(allocs, cal, r),
		})
	}
	return weeks
}
