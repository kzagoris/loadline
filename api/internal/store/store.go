// Package store holds the hand-written SQL for the planner.
package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kzagoris/loadline/api/internal/holidays"
)

var ErrNotFound = errors.New("not found")

// ValidationError is returned for input the database would reject.
type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

type Store struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

func (s *Store) Pool() *pgxpool.Pool { return s.pool }

// ---- People ----

const personCols = `id, name, coalesce(email, ''), country_code, weekly_hours, archived`

func scanPerson(row pgx.Row) (Person, error) {
	var p Person
	err := row.Scan(&p.ID, &p.Name, &p.Email, &p.CountryCode, &p.WeeklyHours, &p.Archived)
	return p, err
}

func validatePerson(p Person) error {
	if strings.TrimSpace(p.Name) == "" {
		return &ValidationError{"name is required"}
	}
	if _, ok := holidays.Countries[p.CountryCode]; !ok {
		return &ValidationError{fmt.Sprintf("unsupported country %q", p.CountryCode)}
	}
	if p.WeeklyHours < 0 || p.WeeklyHours > 168 {
		return &ValidationError{"weekly hours must be between 0 and 168"}
	}
	return nil
}

func (s *Store) ListPeople(ctx context.Context) ([]Person, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+personCols+` FROM people ORDER BY archived, name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Person, error) { return scanPerson(r) })
}

func (s *Store) GetPerson(ctx context.Context, id int64) (Person, error) {
	p, err := scanPerson(s.pool.QueryRow(ctx, `SELECT `+personCols+` FROM people WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

func (s *Store) CreatePerson(ctx context.Context, p Person) (Person, error) {
	if err := validatePerson(p); err != nil {
		return p, err
	}
	return scanPerson(s.pool.QueryRow(ctx, `
		INSERT INTO people (name, email, country_code, weekly_hours)
		VALUES ($1, nullif($2, ''), $3, $4)
		RETURNING `+personCols, p.Name, p.Email, p.CountryCode, p.WeeklyHours))
}

func (s *Store) UpdatePerson(ctx context.Context, p Person) (Person, error) {
	if err := validatePerson(p); err != nil {
		return p, err
	}
	out, err := scanPerson(s.pool.QueryRow(ctx, `
		UPDATE people SET name = $2, email = nullif($3, ''), country_code = $4, weekly_hours = $5, archived = $6
		WHERE id = $1
		RETURNING `+personCols, p.ID, p.Name, p.Email, p.CountryCode, p.WeeklyHours, p.Archived))
	if errors.Is(err, pgx.ErrNoRows) {
		return out, ErrNotFound
	}
	return out, err
}

// ---- Projects ----

const projectCols = `id, name, coalesce(client, ''), color, archived`

func scanProject(row pgx.Row) (Project, error) {
	var p Project
	err := row.Scan(&p.ID, &p.Name, &p.Client, &p.Color, &p.Archived)
	return p, err
}

func (s *Store) ListProjects(ctx context.Context) ([]Project, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+projectCols+` FROM projects ORDER BY archived, name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Project, error) { return scanProject(r) })
}

func (s *Store) CreateProject(ctx context.Context, p Project) (Project, error) {
	if strings.TrimSpace(p.Name) == "" {
		return p, &ValidationError{"name is required"}
	}
	if p.Color == "" {
		p.Color = "#6366f1"
	}
	return scanProject(s.pool.QueryRow(ctx, `
		INSERT INTO projects (name, client, color) VALUES ($1, nullif($2, ''), $3)
		RETURNING `+projectCols, p.Name, p.Client, p.Color))
}

func (s *Store) UpdateProject(ctx context.Context, p Project) (Project, error) {
	if strings.TrimSpace(p.Name) == "" {
		return p, &ValidationError{"name is required"}
	}
	out, err := scanProject(s.pool.QueryRow(ctx, `
		UPDATE projects SET name = $2, client = nullif($3, ''), color = $4, archived = $5
		WHERE id = $1 RETURNING `+projectCols, p.ID, p.Name, p.Client, p.Color, p.Archived))
	if errors.Is(err, pgx.ErrNoRows) {
		return out, ErrNotFound
	}
	return out, err
}

// ---- Time off ----

func (s *Store) ListTimeOff(ctx context.Context, personID int64, from, to Date) ([]TimeOff, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, person_id, start_date, end_date, reason FROM time_off
		WHERE ($1 = 0 OR person_id = $1) AND end_date >= $2 AND start_date <= $3
		ORDER BY start_date`, personID, from, to)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (TimeOff, error) {
		var t TimeOff
		err := r.Scan(&t.ID, &t.PersonID, &t.StartDate, &t.EndDate, &t.Reason)
		return t, err
	})
}

func (s *Store) CreateTimeOff(ctx context.Context, t TimeOff) (TimeOff, error) {
	if t.EndDate.Before(t.StartDate.Time) {
		return t, &ValidationError{"end date is before start date"}
	}
	err := s.pool.QueryRow(ctx, `
		INSERT INTO time_off (person_id, start_date, end_date, reason) VALUES ($1, $2, $3, $4)
		RETURNING id`, t.PersonID, t.StartDate, t.EndDate, t.Reason).Scan(&t.ID)
	return t, err
}

func (s *Store) DeleteTimeOff(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM time_off WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// ---- Holidays ----

// EnsureHolidays inserts generated holidays for every supported country
// and year in [fromYear, toYear]. Existing rows are kept, so manual edits
// survive.
func (s *Store) EnsureHolidays(ctx context.Context, fromYear, toYear int) error {
	batch := &pgx.Batch{}
	for code := range holidays.Countries {
		for y := fromYear; y <= toYear; y++ {
			for _, h := range holidays.ForYear(code, y) {
				batch.Queue(`INSERT INTO holidays (country_code, day, name) VALUES ($1, $2, $3)
					ON CONFLICT DO NOTHING`, h.Country, h.Day, h.Name)
			}
		}
	}
	return s.pool.SendBatch(ctx, batch).Close()
}

func (s *Store) ListHolidays(ctx context.Context, country string, from, to Date) ([]Holiday, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT country_code, day, name FROM holidays
		WHERE ($1 = '' OR country_code = $1) AND day BETWEEN $2 AND $3
		ORDER BY day, country_code`, country, from, to)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Holiday, error) {
		var h Holiday
		err := r.Scan(&h.CountryCode, &h.Day, &h.Name)
		return h, err
	})
}

// Today is overridable in tests.
var Today = func() Date { return NewDate(time.Now()) }
