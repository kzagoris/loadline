package store

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"
)

// Date is a calendar date that travels as "YYYY-MM-DD" in JSON and as a
// Postgres date in SQL.
type Date struct{ time.Time }

func NewDate(t time.Time) Date {
	y, m, d := t.Date()
	return Date{time.Date(y, m, d, 0, 0, 0, 0, time.UTC)}
}

func ParseDate(s string) (Date, error) {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return Date{}, fmt.Errorf("invalid date %q, want YYYY-MM-DD", s)
	}
	return Date{t}, nil
}

func (d Date) String() string { return d.Format(time.DateOnly) }

func (d Date) MarshalJSON() ([]byte, error) {
	return json.Marshal(d.String())
}

func (d *Date) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	p, err := ParseDate(s)
	if err != nil {
		return err
	}
	*d = p
	return nil
}

func (d *Date) Scan(src any) error {
	t, ok := src.(time.Time)
	if !ok {
		return fmt.Errorf("cannot scan %T into Date", src)
	}
	*d = NewDate(t)
	return nil
}

func (d Date) Value() (driver.Value, error) { return d.Time, nil }

type Person struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Email       string  `json:"email"`
	CountryCode string  `json:"country_code"`
	WeeklyHours float64 `json:"weekly_hours"`
	Archived    bool    `json:"archived"`
}

type Project struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Client   string `json:"client"`
	Color    string `json:"color"`
	Archived bool   `json:"archived"`
}

type Allocation struct {
	ID          int64     `json:"id"`
	PersonID    int64     `json:"person_id"`
	ProjectID   int64     `json:"project_id"`
	StartDate   Date      `json:"start_date"`
	EndDate     Date      `json:"end_date"`
	HoursPerDay float64   `json:"hours_per_day"`
	Note        string    `json:"note"`
	Version     int       `json:"version"`
	UpdatedAt   time.Time `json:"updated_at"`
	UpdatedBy   string    `json:"updated_by"`
}

type TimeOff struct {
	ID        int64  `json:"id"`
	PersonID  int64  `json:"person_id"`
	StartDate Date   `json:"start_date"`
	EndDate   Date   `json:"end_date"`
	Reason    string `json:"reason"`
}

type Holiday struct {
	CountryCode string `json:"country_code"`
	Day         Date   `json:"day"`
	Name        string `json:"name"`
}
