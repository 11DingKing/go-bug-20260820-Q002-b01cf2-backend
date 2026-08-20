package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"skillflow/internal/audit"
	"skillflow/internal/domain"
)

type AuditRepo struct {
	db *DB
}

func NewAuditRepo(db *DB) *AuditRepo {
	return &AuditRepo{db: db}
}

func (r *AuditRepo) Insert(ctx context.Context, rec *domain.AuditRecord) error {
	_, err := r.db.conn.ExecContext(ctx, `
		INSERT INTO audit_records
			(id, actor, action, entity_type, entity_id, details, occurred_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		rec.ID, rec.Actor, string(rec.Action),
		rec.EntityType, rec.EntityID, rec.Details,
		rec.OccurredAt.Format(time.RFC3339Nano),
		rec.CreatedAt.Format(time.RFC3339Nano),
	)
	if err != nil {
		return fmt.Errorf("audit insert: %w", err)
	}
	return nil
}

func (r *AuditRepo) GetByID(ctx context.Context, id string) (*domain.AuditRecord, error) {
	row := r.db.conn.QueryRowContext(ctx, `
		SELECT id, actor, action, entity_type, entity_id, details, occurred_at, created_at
		FROM audit_records WHERE id = ?`, id)
	rec, err := scanAudit(row)
	if err != nil {
		return nil, fmt.Errorf("audit get by id: %w", err)
	}
	return rec, nil
}

func (r *AuditRepo) List(ctx context.Context, query domain.AuditQuery) ([]domain.AuditRecord, int, error) {
	query.Normalize()
	where := "WHERE 1=1"
	args := []any{}
	if query.Actor != "" {
		where += " AND actor = ?"
		args = append(args, query.Actor)
	}
	if query.Action != "" {
		where += " AND action = ?"
		args = append(args, string(query.Action))
	}
	if query.EntityType != "" {
		where += " AND entity_type = ?"
		args = append(args, query.EntityType)
	}
	if query.EntityID != "" {
		where += " AND entity_id = ?"
		args = append(args, query.EntityID)
	}
	if query.StartTime != nil {
		where += " AND occurred_at >= ?"
		args = append(args, query.StartTime.Format(time.RFC3339Nano))
	}
	if query.EndTime != nil {
		where += " AND occurred_at <= ?"
		args = append(args, query.EndTime.Format(time.RFC3339Nano))
	}
	var total int
	countQuery := "SELECT COUNT(*) FROM audit_records " + where
	err := r.db.conn.QueryRowContext(ctx, countQuery, args...).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("audit count: %w", err)
	}
	listQuery := `
		SELECT id, actor, action, entity_type, entity_id, details, occurred_at, created_at
		FROM audit_records ` + where + `
		ORDER BY occurred_at DESC LIMIT ? OFFSET ?`
	args = append(args, query.PageSize, query.Cursor)
	rows, err := r.db.conn.QueryContext(ctx, listQuery, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("audit list: %w", err)
	}
	defer rows.Close()
	var records []domain.AuditRecord
	for rows.Next() {
		rec, err := scanAudit(rows)
		if err != nil {
			return nil, 0, err
		}
		records = append(records, *rec)
	}
	return records, total, rows.Err()
}

func scanAudit(s rowScanner) (*domain.AuditRecord, error) {
	var rec domain.AuditRecord
	var action string
	var occurredAt, createdAt string
	err := s.Scan(
		&rec.ID, &rec.Actor, &action,
		&rec.EntityType, &rec.EntityID, &rec.Details,
		&occurredAt, &createdAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("audit record not found")
		}
		return nil, err
	}
	rec.Action = domain.AuditAction(action)
	rec.OccurredAt, _ = time.Parse(time.RFC3339Nano, occurredAt)
	rec.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdAt)
	return &rec, nil
}

var _ audit.Repository = (*AuditRepo)(nil)
