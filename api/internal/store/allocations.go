package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// ConflictError means the row changed since the client read it. Current
// is the row as it is now, so the client can show what changed.
type ConflictError struct {
	Current Allocation
	Changes []FieldChange
}

func (e *ConflictError) Error() string {
	return fmt.Sprintf("allocation %d changed: version is now %d", e.Current.ID, e.Current.Version)
}

// FieldChange is one field where the client's version and the stored
// version disagree.
type FieldChange struct {
	Field  string `json:"field"`
	Mine   any    `json:"mine"`
	Theirs any    `json:"theirs"`
}

// DiffAllocations lists the editable fields where mine and theirs differ.
func DiffAllocations(mine, theirs Allocation) []FieldChange {
	out := []FieldChange{}
	add := func(field string, a, b any) {
		if a != b {
			out = append(out, FieldChange{Field: field, Mine: a, Theirs: b})
		}
	}
	add("person_id", mine.PersonID, theirs.PersonID)
	add("project_id", mine.ProjectID, theirs.ProjectID)
	add("start_date", mine.StartDate.String(), theirs.StartDate.String())
	add("end_date", mine.EndDate.String(), theirs.EndDate.String())
	add("hours_per_day", mine.HoursPerDay, theirs.HoursPerDay)
	add("note", mine.Note, theirs.Note)
	return out
}

const allocationCols = `id, person_id, project_id, start_date, end_date, hours_per_day,
	note, version, updated_at, updated_by`

func scanAllocation(row pgx.Row) (Allocation, error) {
	var a Allocation
	err := row.Scan(&a.ID, &a.PersonID, &a.ProjectID, &a.StartDate, &a.EndDate,
		&a.HoursPerDay, &a.Note, &a.Version, &a.UpdatedAt, &a.UpdatedBy)
	return a, err
}

func validateAllocation(a Allocation) error {
	switch {
	case a.PersonID == 0 || a.ProjectID == 0:
		return &ValidationError{"person and project are required"}
	case a.StartDate.IsZero() || a.EndDate.IsZero():
		return &ValidationError{"start and end dates are required"}
	case a.EndDate.Before(a.StartDate.Time):
		return &ValidationError{"end date is before start date"}
	case a.HoursPerDay <= 0 || a.HoursPerDay > 24:
		return &ValidationError{"hours per day must be above 0 and at most 24"}
	}
	return nil
}

// AllocationFilter narrows ListAllocations. Zero values mean "any".
type AllocationFilter struct {
	PersonID  int64
	ProjectID int64
	From, To  Date
}

func (s *Store) ListAllocations(ctx context.Context, f AllocationFilter) ([]Allocation, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+allocationCols+` FROM allocations
		WHERE ($1 = 0 OR person_id = $1)
		  AND ($2 = 0 OR project_id = $2)
		  AND end_date >= $3 AND start_date <= $4
		ORDER BY start_date, id
		LIMIT 5000`, f.PersonID, f.ProjectID, f.From, f.To)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Allocation, error) { return scanAllocation(r) })
}

func (s *Store) GetAllocation(ctx context.Context, id int64) (Allocation, error) {
	a, err := scanAllocation(s.pool.QueryRow(ctx, `SELECT `+allocationCols+` FROM allocations WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return a, ErrNotFound
	}
	return a, err
}

func (s *Store) CreateAllocation(ctx context.Context, a Allocation, user string) (Allocation, error) {
	if err := validateAllocation(a); err != nil {
		return a, err
	}
	return scanAllocation(s.pool.QueryRow(ctx, `
		INSERT INTO allocations (person_id, project_id, start_date, end_date, hours_per_day, note, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING `+allocationCols,
		a.PersonID, a.ProjectID, a.StartDate, a.EndDate, a.HoursPerDay, a.Note, user))
}

// UpdateAllocation saves a only if the stored version still equals
// a.Version. On success the version goes up by one. If someone else saved
// first it returns a *ConflictError with the current row.
func (s *Store) UpdateAllocation(ctx context.Context, a Allocation, user string) (Allocation, error) {
	if err := validateAllocation(a); err != nil {
		return a, err
	}
	out, err := scanAllocation(s.pool.QueryRow(ctx, `
		UPDATE allocations
		SET person_id = $3, project_id = $4, start_date = $5, end_date = $6,
		    hours_per_day = $7, note = $8, updated_by = $9,
		    version = version + 1, updated_at = now()
		WHERE id = $1 AND version = $2
		RETURNING `+allocationCols,
		a.ID, a.Version, a.PersonID, a.ProjectID, a.StartDate, a.EndDate, a.HoursPerDay, a.Note, user))
	if errors.Is(err, pgx.ErrNoRows) {
		return out, s.conflictOrMissing(ctx, a)
	}
	return out, err
}

// DeleteAllocation deletes the row only at the given version.
func (s *Store) DeleteAllocation(ctx context.Context, id int64, version int) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM allocations WHERE id = $1 AND version = $2`, id, version)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		err := s.conflictOrMissing(ctx, Allocation{ID: id, Version: version})
		var ce *ConflictError
		if errors.As(err, &ce) {
			ce.Changes = []FieldChange{} // a delete has no edited fields to compare
		}
		return err
	}
	return nil
}

func (s *Store) conflictOrMissing(ctx context.Context, mine Allocation) error {
	current, err := s.GetAllocation(ctx, mine.ID)
	if err != nil {
		return err // ErrNotFound when it was deleted
	}
	return &ConflictError{Current: current, Changes: DiffAllocations(mine, current)}
}
