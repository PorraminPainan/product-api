// Package products contains the product model and the storage contract.
package products

import (
	"context"
	"errors"
	"strings"
	"time"
)

var ErrNotFound = errors.New("product not found")

type Product struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Price     int64     `json:"price"`
	Stock     int       `json:"stock"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Input struct {
	Name  string `json:"name"`
	Price int64  `json:"price"`
	Stock int    `json:"stock"`
}

type ValidationError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (e *ValidationError) Error() string { return e.Field + ": " + e.Message }

func (in *Input) Validate() error {
	in.Name = strings.TrimSpace(in.Name)
	switch {
	case in.Name == "":
		return &ValidationError{Field: "name", Message: "is required"}
	case len([]rune(in.Name)) > 100:
		return &ValidationError{Field: "name", Message: "must be at most 100 characters"}
	case in.Price < 0:
		return &ValidationError{Field: "price", Message: "must be >= 0"}
	case in.Stock < 0:
		return &ValidationError{Field: "stock", Message: "must be >= 0"}
	}
	return nil
}

type Store interface {
	Create(ctx context.Context, in Input) (Product, error)
	Get(ctx context.Context, id int64) (Product, error)
	List(ctx context.Context, limit, offset int) ([]Product, error)
	Update(ctx context.Context, id int64, in Input) (Product, error)
	Delete(ctx context.Context, id int64) error
}
