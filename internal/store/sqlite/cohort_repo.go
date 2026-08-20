package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"skillflow/internal/domain"
)

type CohortRepo struct {
	db *DB
}

func NewCohortRepo(db *DB) *CohortRepo {
	return &CohortRepo{db: db}
}

func (r *CohortRepo) Insert(ctx context.Context, b *domain.Cohort) error {
	_, err := r.db.conn.ExecContext(ctx, `
		INSERT INTO cohorts
			(id, reporter_id, organizer_code, receiver_code, training_seq, arrival_seq,
			 event_time, arrival_time, priority, status, step_count,
			 is_rerecovery, original_cohort_id, data_version, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		b.ID, b.ReporterID, b.OrganizerCode, b.ReceiverCode,
		b.TrainingSeq, b.ArrivalSeq,
		b.EventTime.Format(time.RFC3339Nano), b.ArrivalTime.Format(time.RFC3339Nano),
		string(b.Priority), string(b.Status), b.StepCount,
		boolToInt(b.IsRerecovery), nullableString(b.OriginalCohortID),
		b.DataVersion, b.CreatedAt.Format(time.RFC3339Nano), b.UpdatedAt.Format(time.RFC3339Nano),
	)
	if err != nil {
		return fmt.Errorf("cohort insert: %w", err)
	}
	return nil
}

func (r *CohortRepo) GetByID(ctx context.Context, id string) (*domain.Cohort, error) {
	row := r.db.conn.QueryRowContext(ctx, cohortSelectByID, id)
	b, err := scanCohort(row)
	if err != nil {
		return nil, fmt.Errorf("cohort get by id: %w", err)
	}
	return b, nil
}

func (r *CohortRepo) UpdateStatus(ctx context.Context, id string, status domain.CohortStatus, now time.Time) error {
	res, err := r.db.conn.ExecContext(ctx,
		"UPDATE cohorts SET status = ?, updated_at = ? WHERE id = ?",
		string(status), now.Format(time.RFC3339Nano), id)
	if err != nil {
		return fmt.Errorf("cohort update status: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("%w: cohort %s", domain.ErrCohortNotFound, id)
	}
	return nil
}

func (r *CohortRepo) List(ctx context.Context, status domain.CohortStatus, page, pageSize int) ([]domain.Cohort, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 500 {
		pageSize = 50
	}
	offset := (page - 1) * pageSize
	var total int
	err := r.db.conn.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM cohorts WHERE status = ? OR ? = ''", string(status), string(status),
	).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("cohort count: %w", err)
	}
	query := `
		SELECT id, reporter_id, organizer_code, receiver_code, training_seq, arrival_seq,
		       event_time, arrival_time, priority, status, step_count,
		       is_rerecovery, original_cohort_id, data_version, created_at, updated_at
		FROM cohorts`
	args := []any{}
	if status != "" {
		query += " WHERE status = ?"
		args = append(args, string(status))
	}
	query += " ORDER BY arrival_seq ASC LIMIT ? OFFSET ?"
	args = append(args, pageSize, offset)
	rows, err := r.db.conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("cohort list: %w", err)
	}
	defer rows.Close()
	var cohorts []domain.Cohort
	for rows.Next() {
		b, err := scanCohort(rows)
		if err != nil {
			return nil, 0, err
		}
		cohorts = append(cohorts, *b)
	}
	return cohorts, total, rows.Err()
}

func (r *CohortRepo) ListByStatus(ctx context.Context, status domain.CohortStatus) ([]domain.Cohort, error) {
	rows, err := r.db.conn.QueryContext(ctx, cohortSelectByStatus, string(status))
	if err != nil {
		return nil, fmt.Errorf("cohort list by status: %w", err)
	}
	defer rows.Close()
	var cohorts []domain.Cohort
	for rows.Next() {
		b, err := scanCohort(rows)
		if err != nil {
			return nil, err
		}
		cohorts = append(cohorts, *b)
	}
	return cohorts, rows.Err()
}

func (r *CohortRepo) ListPendingReschedule(ctx context.Context) ([]domain.Cohort, error) {
	rows, err := r.db.conn.QueryContext(ctx, `
		SELECT id, reporter_id, organizer_code, receiver_code, training_seq, arrival_seq,
		       event_time, arrival_time, priority, status, step_count,
		       is_rerecovery, original_cohort_id, data_version, created_at, updated_at
		FROM cohorts
		WHERE status IN ('verified', 'processing')
		ORDER BY training_seq ASC`)
	if err != nil {
		return nil, fmt.Errorf("cohort list pending reschedule: %w", err)
	}
	defer rows.Close()
	var cohorts []domain.Cohort
	for rows.Next() {
		b, err := scanCohort(rows)
		if err != nil {
			return nil, err
		}
		cohorts = append(cohorts, *b)
	}
	return cohorts, rows.Err()
}

func (r *CohortRepo) GetByTrainingSeq(ctx context.Context, seq int) (*domain.Cohort, error) {
	row := r.db.conn.QueryRowContext(ctx, cohortSelectByTrainingSeq, seq)
	b, err := scanCohort(row)
	if err != nil {
		return nil, fmt.Errorf("cohort get by training seq: %w", err)
	}
	return b, nil
}

func (r *CohortRepo) CountByStatus(ctx context.Context, status domain.CohortStatus) (int, error) {
	var count int
	err := r.db.conn.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM cohorts WHERE status = ?", string(status),
	).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("cohort count by status: %w", err)
	}
	return count, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func nullableString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

const cohortSelectByID = `
	SELECT id, reporter_id, organizer_code, receiver_code, training_seq, arrival_seq,
	       event_time, arrival_time, priority, status, step_count,
	       is_rerecovery, original_cohort_id, data_version, created_at, updated_at
	FROM cohorts WHERE id = ?`

const cohortSelectByStatus = `
	SELECT id, reporter_id, organizer_code, receiver_code, training_seq, arrival_seq,
	       event_time, arrival_time, priority, status, step_count,
	       is_rerecovery, original_cohort_id, data_version, created_at, updated_at
	FROM cohorts WHERE status = ? ORDER BY arrival_seq ASC`

const cohortSelectByTrainingSeq = `
	SELECT id, reporter_id, organizer_code, receiver_code, training_seq, arrival_seq,
	       event_time, arrival_time, priority, status, step_count,
	       is_rerecovery, original_cohort_id, data_version, created_at, updated_at
	FROM cohorts WHERE training_seq = ?`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanCohort(s rowScanner) (*domain.Cohort, error) {
	var b domain.Cohort
	var eventTime, arrivalTime, createdAt, updatedAt string
	var isRerecovery int
	var originalCohortID sql.NullString
	err := s.Scan(
		&b.ID, &b.ReporterID, &b.OrganizerCode, &b.ReceiverCode,
		&b.TrainingSeq, &b.ArrivalSeq,
		&eventTime, &arrivalTime,
		&b.Priority, &b.Status, &b.StepCount,
		&isRerecovery, &originalCohortID,
		&b.DataVersion, &createdAt, &updatedAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("%w: %v", domain.ErrCohortNotFound, err)
		}
		return nil, err
	}
	b.EventTime, _ = time.Parse(time.RFC3339Nano, eventTime)
	b.ArrivalTime, _ = time.Parse(time.RFC3339Nano, arrivalTime)
	b.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdAt)
	b.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updatedAt)
	b.IsRerecovery = isRerecovery == 1
	b.OriginalCohortID = originalCohortID.String
	return &b, nil
}
