package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"skillflow/internal/domain"
)

type ShardRepo struct {
	db *DB
}

func NewShardRepo(db *DB) *ShardRepo {
	return &ShardRepo{db: db}
}

func (r *ShardRepo) Insert(ctx context.Context, m *domain.ShardManifestRecord) error {
	_, err := r.db.conn.ExecContext(ctx, `
		INSERT INTO shard_manifests
			(shard_id, date_key, step_count, checksum, status, file_path, created_at, sealed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ShardID, m.DateKey, m.StepCount, m.Checksum,
		m.Status, m.FilePath, m.CreatedAt.Format(time.RFC3339Nano),
		nullableTime(m.SealedAt),
	)
	if err != nil {
		return fmt.Errorf("shard manifest insert: %w", err)
	}
	return nil
}

func (r *ShardRepo) GetByID(ctx context.Context, shardID string) (*domain.ShardManifestRecord, error) {
	row := r.db.conn.QueryRowContext(ctx, `
		SELECT shard_id, date_key, step_count, checksum, status, file_path, created_at, sealed_at
		FROM shard_manifests WHERE shard_id = ?`, shardID)
	m, err := scanShardManifest(row)
	if err != nil {
		return nil, fmt.Errorf("shard manifest get by id: %w", err)
	}
	return m, nil
}

func (r *ShardRepo) ListByDate(ctx context.Context, dateKey string) ([]domain.ShardManifestRecord, error) {
	rows, err := r.db.conn.QueryContext(ctx, `
		SELECT shard_id, date_key, step_count, checksum, status, file_path, created_at, sealed_at
		FROM shard_manifests WHERE date_key = ? ORDER BY created_at ASC`, dateKey)
	if err != nil {
		return nil, fmt.Errorf("shard manifest list by date: %w", err)
	}
	defer rows.Close()
	var manifests []domain.ShardManifestRecord
	for rows.Next() {
		m, err := scanShardManifest(rows)
		if err != nil {
			return nil, err
		}
		manifests = append(manifests, *m)
	}
	return manifests, rows.Err()
}

func (r *ShardRepo) UpdateStatus(ctx context.Context, shardID string, status string, sealedAt *time.Time) error {
	_, err := r.db.conn.ExecContext(ctx,
		"UPDATE shard_manifests SET status = ?, sealed_at = ? WHERE shard_id = ?",
		status, nullableTime(sealedAt), shardID)
	if err != nil {
		return fmt.Errorf("shard manifest update status: %w", err)
	}
	return nil
}

func scanShardManifest(s rowScanner) (*domain.ShardManifestRecord, error) {
	var m domain.ShardManifestRecord
	var sealedAt sql.NullString
	var createdAt string
	err := s.Scan(
		&m.ShardID, &m.DateKey, &m.StepCount, &m.Checksum,
		&m.Status, &m.FilePath, &createdAt, &sealedAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("shard manifest not found")
		}
		return nil, err
	}
	m.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdAt)
	m.SealedAt = parseTimePtr(sealedAt)
	return &m, nil
}
