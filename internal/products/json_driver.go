package products

import (
	"database/sql"

	"example.com/example-crud/internal/sqlsim"
)

// OpenJSONDB opens the shared JSON SQL simulator for the products table.
func OpenJSONDB(path string) (*sql.DB, error) { return sqlsim.OpenDB(path, "products") }
