// Package example คือ feature "ตัวอย่าง": model, กฎ business, และ interface ของ store
package example

import (
	"context"
	"errors"
	"strings"
	"time"
)

var ErrNotFound = errors.New("example not found")

type Example struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Price     int64     `json:"price"` // หน่วยสตางค์ (เลี่ยง float กับเงิน)
	Stock     int       `json:"stock"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Input คือข้อมูลที่ client ส่งมาตอนสร้าง/แก้ไข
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

// Validate ตัดช่องว่างหัวท้ายของชื่อ แล้วตรวจกฎทั้งหมด
func (in *Input) Validate() error {
	in.Name = strings.TrimSpace(in.Name)
	switch {
	case in.Name == "":
		return &ValidationError{"name", "is required"}
	case len([]rune(in.Name)) > 100:
		return &ValidationError{"name", "must be at most 100 characters"}
	case in.Price < 0:
		return &ValidationError{"price", "must be >= 0"}
	case in.Stock < 0:
		return &ValidationError{"stock", "must be >= 0"}
	}
	return nil
}

// Store ประกาศฝั่งผู้ใช้ (handler) เพื่อให้เทสด้วย fake ได้ง่าย
type Store interface {
	Create(ctx context.Context, in Input) (Example, error)
	Get(ctx context.Context, id int64) (Example, error)
	List(ctx context.Context, limit, offset int) ([]Example, error)
	Update(ctx context.Context, id int64, in Input) (Example, error)
	Delete(ctx context.Context, id int64) error
}
