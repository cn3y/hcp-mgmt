package repository

import (
	"context"
	"database/sql"

	"github.com/jmoiron/sqlx"
)

// queryer wraps *sqlx.DB so repositories can write portable SQL with '?'
// placeholders: every query is rebound to the driver's bindvar style
// ($1, $2, … for PostgreSQL; unchanged for SQLite).
type queryer struct {
	db *sqlx.DB
}

func (q queryer) GetContext(ctx context.Context, dest any, query string, args ...any) error {
	return q.db.GetContext(ctx, dest, q.db.Rebind(query), args...)
}

func (q queryer) SelectContext(ctx context.Context, dest any, query string, args ...any) error {
	return q.db.SelectContext(ctx, dest, q.db.Rebind(query), args...)
}

func (q queryer) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return q.db.ExecContext(ctx, q.db.Rebind(query), args...)
}

// insertID runs an INSERT and returns the generated id. It uses
// "RETURNING id" because the pgx driver does not support LastInsertId;
// SQLite supports RETURNING since 3.35.
func (q queryer) insertID(ctx context.Context, query string, args ...any) (int64, error) {
	var id int64
	err := q.GetContext(ctx, &id, query+" RETURNING id", args...)
	return id, err
}
