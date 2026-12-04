// Package holidays generates national public holidays for the countries
// the planner supports. The list is a reasonable default, not a legal
// source. Substitute days (a holiday moved to Monday when it falls on a
// weekend) are not generated. Holidays can also be edited in the database.
package holidays

import (
	"sort"
	"time"
)

type Holiday struct {
	Country string
	Day     time.Time
	Name    string
}

// Countries lists the supported country codes and their names.
var Countries = map[string]string{
	"CY": "Cyprus",
	"GR": "Greece",
	"GB": "United Kingdom (England)",
	"DE": "Germany",
	"US": "United States",
}

func date(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// WesternEaster returns Easter Sunday in the Gregorian calendar
// (anonymous Gregorian algorithm).
func WesternEaster(y int) time.Time {
	a := y % 19
	b := y / 100
	c := y % 100
	d := b / 4
	e := b % 4
	f := (b + 8) / 25
	g := (b - f + 1) / 3
	h := (19*a + b - d - g + 15) % 30
	i := c / 4
	k := c % 4
	l := (32 + 2*e + 2*i - h - k) % 7
	m := (a + 11*h + 22*l) / 451
	month := (h + l - 7*m + 114) / 31
	day := (h+l-7*m+114)%31 + 1
	return date(y, time.Month(month), day)
}

// OrthodoxEaster returns Orthodox Easter Sunday as a Gregorian date.
// It uses the Meeus Julian algorithm and adds the 13 day calendar offset,
// which holds for 1900 to 2099.
func OrthodoxEaster(y int) time.Time {
	a := y % 4
	b := y % 7
	c := y % 19
	d := (19*c + 15) % 30
	e := (2*a + 4*b - d + 34) % 7
	month := (d + e + 114) / 31
	day := (d+e+114)%31 + 1
	return date(y, time.Month(month), day).AddDate(0, 0, 13)
}

// nthWeekday returns the n-th weekday of a month. n = -1 means the last one.
func nthWeekday(y int, m time.Month, wd time.Weekday, n int) time.Time {
	if n > 0 {
		t := date(y, m, 1)
		for t.Weekday() != wd {
			t = t.AddDate(0, 0, 1)
		}
		return t.AddDate(0, 0, 7*(n-1))
	}
	t := date(y, m+1, 1).AddDate(0, 0, -1)
	for t.Weekday() != wd {
		t = t.AddDate(0, 0, -1)
	}
	return t
}

// ForYear returns the holidays of one country in one year, sorted by date.
// Unknown countries return nil.
func ForYear(country string, y int) []Holiday {
	var list []Holiday
	add := func(d time.Time, name string) {
		list = append(list, Holiday{Country: country, Day: d, Name: name})
	}

	switch country {
	case "CY":
		e := OrthodoxEaster(y)
		add(date(y, 1, 1), "New Year's Day")
		add(date(y, 1, 6), "Epiphany")
		add(e.AddDate(0, 0, -48), "Green Monday")
		add(date(y, 3, 25), "Greek Independence Day")
		add(date(y, 4, 1), "Cyprus National Day")
		add(e.AddDate(0, 0, -2), "Orthodox Good Friday")
		add(e, "Orthodox Easter Sunday")
		add(e.AddDate(0, 0, 1), "Orthodox Easter Monday")
		add(date(y, 5, 1), "Labour Day")
		add(e.AddDate(0, 0, 50), "Kataklysmos (Whit Monday)")
		add(date(y, 8, 15), "Assumption")
		add(date(y, 10, 1), "Cyprus Independence Day")
		add(date(y, 10, 28), "Ochi Day")
		add(date(y, 12, 25), "Christmas Day")
		add(date(y, 12, 26), "Boxing Day")
	case "GR":
		e := OrthodoxEaster(y)
		add(date(y, 1, 1), "New Year's Day")
		add(date(y, 1, 6), "Epiphany")
		add(e.AddDate(0, 0, -48), "Clean Monday")
		add(date(y, 3, 25), "Independence Day")
		add(e.AddDate(0, 0, -2), "Orthodox Good Friday")
		add(e.AddDate(0, 0, 1), "Orthodox Easter Monday")
		add(date(y, 5, 1), "Labour Day")
		add(e.AddDate(0, 0, 50), "Whit Monday")
		add(date(y, 8, 15), "Assumption")
		add(date(y, 10, 28), "Ochi Day")
		add(date(y, 12, 25), "Christmas Day")
		add(date(y, 12, 26), "Synaxis of the Mother of God")
	case "GB":
		e := WesternEaster(y)
		add(date(y, 1, 1), "New Year's Day")
		add(e.AddDate(0, 0, -2), "Good Friday")
		add(e.AddDate(0, 0, 1), "Easter Monday")
		add(nthWeekday(y, 5, time.Monday, 1), "Early May bank holiday")
		add(nthWeekday(y, 5, time.Monday, -1), "Spring bank holiday")
		add(nthWeekday(y, 8, time.Monday, -1), "Summer bank holiday")
		add(date(y, 12, 25), "Christmas Day")
		add(date(y, 12, 26), "Boxing Day")
	case "DE":
		e := WesternEaster(y)
		add(date(y, 1, 1), "Neujahr")
		add(e.AddDate(0, 0, -2), "Karfreitag")
		add(e.AddDate(0, 0, 1), "Ostermontag")
		add(date(y, 5, 1), "Tag der Arbeit")
		add(e.AddDate(0, 0, 39), "Christi Himmelfahrt")
		add(e.AddDate(0, 0, 50), "Pfingstmontag")
		add(date(y, 10, 3), "Tag der Deutschen Einheit")
		add(date(y, 12, 25), "1. Weihnachtstag")
		add(date(y, 12, 26), "2. Weihnachtstag")
	case "US":
		add(date(y, 1, 1), "New Year's Day")
		add(nthWeekday(y, 1, time.Monday, 3), "Martin Luther King Jr. Day")
		add(nthWeekday(y, 2, time.Monday, 3), "Presidents' Day")
		add(nthWeekday(y, 5, time.Monday, -1), "Memorial Day")
		add(date(y, 6, 19), "Juneteenth")
		add(date(y, 7, 4), "Independence Day")
		add(nthWeekday(y, 9, time.Monday, 1), "Labor Day")
		add(nthWeekday(y, 10, time.Monday, 2), "Columbus Day")
		add(date(y, 11, 11), "Veterans Day")
		add(nthWeekday(y, 11, time.Thursday, 4), "Thanksgiving Day")
		add(date(y, 12, 25), "Christmas Day")
	default:
		return nil
	}

	sort.Slice(list, func(i, j int) bool { return list[i].Day.Before(list[j].Day) })
	return list
}
