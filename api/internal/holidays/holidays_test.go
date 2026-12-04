package holidays

import (
	"testing"
	"time"
)

func TestEasterDates(t *testing.T) {
	cases := []struct {
		year      int
		western   string
		orthodox  string
	}{
		{2024, "2024-03-31", "2024-05-05"},
		{2025, "2025-04-20", "2025-04-20"},
		{2026, "2026-04-05", "2026-04-12"},
		{2027, "2027-03-28", "2027-05-02"},
	}
	for _, c := range cases {
		if got := WesternEaster(c.year).Format(time.DateOnly); got != c.western {
			t.Errorf("WesternEaster(%d) = %s, want %s", c.year, got, c.western)
		}
		if got := OrthodoxEaster(c.year).Format(time.DateOnly); got != c.orthodox {
			t.Errorf("OrthodoxEaster(%d) = %s, want %s", c.year, got, c.orthodox)
		}
	}
}

func TestCyprus2026(t *testing.T) {
	want := map[string]string{
		"2026-02-23": "Green Monday",
		"2026-04-10": "Orthodox Good Friday",
		"2026-04-13": "Orthodox Easter Monday",
		"2026-06-01": "Kataklysmos (Whit Monday)",
		"2026-10-01": "Cyprus Independence Day",
	}
	got := map[string]string{}
	for _, h := range ForYear("CY", 2026) {
		got[h.Day.Format(time.DateOnly)] = h.Name
	}
	for day, name := range want {
		if got[day] != name {
			t.Errorf("CY %s = %q, want %q", day, got[day], name)
		}
	}
	if len(got) != 15 {
		t.Errorf("CY 2026 has %d holidays, want 15", len(got))
	}
}

func TestUSThanksgiving(t *testing.T) {
	for _, h := range ForYear("US", 2026) {
		if h.Name == "Thanksgiving Day" && h.Day.Format(time.DateOnly) != "2026-11-26" {
			t.Errorf("Thanksgiving 2026 = %s", h.Day.Format(time.DateOnly))
		}
	}
}

func TestUnknownCountry(t *testing.T) {
	if ForYear("XX", 2026) != nil {
		t.Error("expected nil for unknown country")
	}
}
