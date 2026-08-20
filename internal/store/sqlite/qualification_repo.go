package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"skillflow/internal/domain"
)

type QualificationRepo struct {
	db *DB
}

func NewQualificationRepo(db *DB) *QualificationRepo {
	return &QualificationRepo{db: db}
}

func (r *QualificationRepo) Insert(ctx context.Context, e *domain.QualificationEntry) error {
	_, err := r.db.conn.ExecContext(ctx, `
		INSERT INTO qualification_records
			(id, cohort_id, entry_seq, serial_numbers, validation_result,
			 entered_by, entered_at, data_version)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ID, e.CohortID, e.EntrySeq, e.SerialNumbers,
		string(e.ValidationResult), e.EnteredBy,
		e.EnteredAt.Format(time.RFC3339Nano), e.DataVersion,
	)
	if err != nil {
		return fmt.Errorf("qualification insert: %w", err)
	}
	return nil
}

func (r *QualificationRepo) GetByID(ctx context.Context, id string) (*domain.QualificationEntry, error) {
	row := r.db.conn.QueryRowContext(ctx, `
		SELECT id, cohort_id, entry_seq, serial_numbers, validation_result,
		       entered_by, entered_at, data_version
		FROM qualification_records WHERE id = ?`, id)
	e, err := scanQualificationEntry(row)
	if err != nil {
		return nil, fmt.Errorf("qualification get by id: %w", err)
	}
	return e, nil
}

func (r *QualificationRepo) GetByCohort(ctx context.Context, cohortID string) ([]domain.QualificationEntry, error) {
	rows, err := r.db.conn.QueryContext(ctx, `
		SELECT id, cohort_id, entry_seq, serial_numbers, validation_result,
		       entered_by, entered_at, data_version
		FROM qualification_records WHERE cohort_id = ? ORDER BY entry_seq ASC`, cohortID)
	if err != nil {
		return nil, fmt.Errorf("qualification get by cohort: %w", err)
	}
	defer rows.Close()
	var entries []domain.QualificationEntry
	for rows.Next() {
		e, err := scanQualificationEntry(rows)
		if err != nil {
			return nil, err
		}
		entries = append(entries, *e)
	}
	return entries, rows.Err()
}

func (r *QualificationRepo) List(ctx context.Context, page, pageSize int) ([]domain.QualificationEntry, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 500 {
		pageSize = 50
	}
	offset := (page - 1) * pageSize
	var total int
	err := r.db.conn.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM qualification_records").Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("qualification count: %w", err)
	}
	rows, err := r.db.conn.QueryContext(ctx, `
		SELECT id, cohort_id, entry_seq, serial_numbers, validation_result,
		       entered_by, entered_at, data_version
		FROM qualification_records ORDER BY entry_seq ASC LIMIT ? OFFSET ?`,
		pageSize, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("qualification list: %w", err)
	}
	defer rows.Close()
	var entries []domain.QualificationEntry
	for rows.Next() {
		e, err := scanQualificationEntry(rows)
		if err != nil {
			return nil, 0, err
		}
		entries = append(entries, *e)
	}
	return entries, total, rows.Err()
}

func (r *QualificationRepo) Count(ctx context.Context) (int, error) {
	var count int
	err := r.db.conn.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM qualification_records").Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("qualification count: %w", err)
	}
	return count, nil
}

func (r *QualificationRepo) MaxEntrySeq(ctx context.Context) (int, error) {
	var maxSeq sql.NullInt64
	err := r.db.conn.QueryRowContext(ctx,
		"SELECT MAX(entry_seq) FROM qualification_records").Scan(&maxSeq)
	if err != nil {
		return 0, fmt.Errorf("qualification max entry seq: %w", err)
	}
	if !maxSeq.Valid {
		return 0, nil
	}
	return int(maxSeq.Int64), nil
}

func scanQualificationEntry(s rowScanner) (*domain.QualificationEntry, error) {
	var e domain.QualificationEntry
	var enteredAtStr string
	var vResult string
	err := s.Scan(
		&e.ID, &e.CohortID, &e.EntrySeq, &e.SerialNumbers,
		&vResult, &e.EnteredBy, &enteredAtStr, &e.DataVersion,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("%w", domain.ErrQualificationEntryExists)
		}
		return nil, err
	}
	e.ValidationResult = domain.ValidationResult(vResult)
	e.EnteredAt, _ = time.Parse(time.RFC3339Nano, enteredAtStr)
	return &e, nil
}
