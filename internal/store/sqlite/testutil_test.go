package sqlite

import (
	"context"
	"testing"
	"time"

	"skillflow/internal/domain"
)

func newTestDB(t *testing.T) *DB {
	t.Helper()
	dir := t.TempDir()
	dbPath := dir + "/test.db"
	ctx := context.Background()
	db, err := Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() {
		db.Close()
	})
	return db
}

func makeCohort(id string, seq int, now time.Time) *domain.Cohort {
	return &domain.Cohort{
		ID:            id,
		ReporterID:    "rp01",
		OrganizerCode: "VF001",
		ReceiverCode:  "AF002",
		TrainingSeq:   seq,
		ArrivalSeq:    seq,
		EventTime:     now,
		ArrivalTime:   now,
		Priority:      domain.PriorityNormal,
		Status:        domain.CohortStatusReceived,
		DataVersion:   1,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
}

func makeOperation(id, cohortID string, now time.Time) *domain.ExecutionOperation {
	return &domain.ExecutionOperation{
		ID:        id,
		CohortID:  cohortID,
		Status:    domain.OperationStatusPending,
		CreatedAt: now,
		UpdatedAt: now,
	}
}
