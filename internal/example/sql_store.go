package example

import (
	"context"
	"database/sql"
	"errors"
)

// SQLStore sends SQL through database/sql. In this training project, its driver
// executes the supported statements against examples.json.
type SQLStore struct{ db *sql.DB }

func NewSQLStore(db *sql.DB) *SQLStore { return &SQLStore{db: db} }

const exampleColumns = `id, name, price, stock, created_at, updated_at`

func scanExample(row interface{ Scan(...any) error }) (Example, error) {
	var e Example
	err := row.Scan(&e.ID, &e.Name, &e.Price, &e.Stock, &e.CreatedAt, &e.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Example{}, ErrNotFound
	}
	return e, err
}

func (s *SQLStore) Create(ctx context.Context, in Input) (Example, error) {
	return scanExample(s.db.QueryRowContext(ctx,
		`INSERT INTO examples (name, price, stock) VALUES ($1, $2, $3) RETURNING `+exampleColumns,
		in.Name, in.Price, in.Stock))
}

func (s *SQLStore) Get(ctx context.Context, id int64) (Example, error) {
	return scanExample(s.db.QueryRowContext(ctx,
		`SELECT `+exampleColumns+` FROM examples WHERE id = $1`, id))
}

func (s *SQLStore) List(ctx context.Context, limit, offset int) ([]Example, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+exampleColumns+` FROM examples ORDER BY id LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	examples := []Example{}
	for rows.Next() {
		e, err := scanExample(rows)
		if err != nil {
			return nil, err
		}
		examples = append(examples, e)
	}
	return examples, rows.Err()
}

func (s *SQLStore) Update(ctx context.Context, id int64, in Input) (Example, error) {
	return scanExample(s.db.QueryRowContext(ctx,
		`UPDATE examples SET name = $2, price = $3, stock = $4, updated_at = now()
		 WHERE id = $1 RETURNING `+exampleColumns,
		id, in.Name, in.Price, in.Stock))
}

func (s *SQLStore) Delete(ctx context.Context, id int64) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM examples WHERE id = $1`, id)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return ErrNotFound
	}
	return nil
}
