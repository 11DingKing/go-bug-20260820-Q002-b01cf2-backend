package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"skillflow/internal/domain"
)

type CapacityRepo struct {
	db *DB
}

func NewCapacityRepo(db *DB) *CapacityRepo {
	return &CapacityRepo{db: db}
}

func (r *CapacityRepo) Get(ctx context.Context, dateKey string) (*domain.CapacityUsage, error) {
	row := r.db.conn.QueryRowContext(ctx,
		"SELECT date_key, used, limit_val, queued FROM capacity_usage WHERE date_key = ?",
		dateKey)
	var q domain.CapacityUsage
	err := row.Scan(&q.DateKey, &q.Used, &q.Limit, &q.Queued)
	if err != nil {
		if err == sql.ErrNoRows {
			return &domain.CapacityUsage{
				DateKey: dateKey,
				Limit:   1000,
			}, nil
		}
		return nil, fmt.Errorf("capacity get: %w", err)
	}
	return &q, nil
}

func (r *CapacityRepo) Upsert(ctx context.Context, usage *domain.CapacityUsage) error {
	_, err := r.db.conn.ExecContext(ctx, `
		INSERT INTO capacity_usage (date_key, used, limit_val, queued)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(date_key) DO UPDATE SET
			used = excluded.used, limit_val = excluded.limit_val, queued = excluded.queued`,
		usage.DateKey, usage.Used, usage.Limit, usage.Queued)
	if err != nil {
		return fmt.Errorf("capacity upsert: %w", err)
	}
	return nil
}

func (r *CapacityRepo) IncrementUsed(ctx context.Context, dateKey string) error {
	_, err := r.db.conn.ExecContext(ctx, `
		INSERT INTO capacity_usage (date_key, used, limit_val, queued)
		VALUES (?, 1, 1000, 0)
		ON CONFLICT(date_key) DO UPDATE SET used = used + 1`,
		dateKey)
	if err != nil {
		return fmt.Errorf("capacity increment used: %w", err)
	}
	return nil
}

func (r *CapacityRepo) IncrementQueued(ctx context.Context, dateKey string) error {
	_, err := r.db.conn.ExecContext(ctx, `
		INSERT INTO capacity_usage (date_key, used, limit_val, queued)
		VALUES (?, 0, 1000, 1)
		ON CONFLICT(date_key) DO UPDATE SET queued = queued + 1`,
		dateKey)
	if err != nil {
		return fmt.Errorf("capacity increment queued: %w", err)
	}
	return nil
}

func (r *CapacityRepo) DecrementQueued(ctx context.Context, dateKey string) error {
	_, err := r.db.conn.ExecContext(ctx,
		"UPDATE capacity_usage SET queued = MAX(0, queued - 1) WHERE date_key = ?",
		dateKey)
	if err != nil {
		return fmt.Errorf("capacity decrement queued: %w", err)
	}
	return nil
}
