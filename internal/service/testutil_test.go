package service

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"skillflow/internal/domain"
	"skillflow/internal/logging"
	"skillflow/internal/store/shard"
	"skillflow/internal/store/sqlite"
)

type testEnv struct {
	db                *sqlite.DB
	cohortRepo        *sqlite.CohortRepo
	docRepo           *sqlite.StepRepo
	operationRepo     *sqlite.OperationRepo
	qualificationRepo *sqlite.QualificationRepo
	incidentRepo      *sqlite.IncidentRepo
	callbackRepo      *sqlite.CallbackRepo
	capacityRepo      *sqlite.CapacityRepo
	failureRepo       *sqlite.FailureRepo
	shardWriter       *shard.Writer
	shardReader       *shard.Reader
	idGen             *IDGen
	clock             *domain.MockClock
	logger            *logging.Logger
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	shardDir := filepath.Join(dir, "shards")
	os.MkdirAll(shardDir, 0o755)
	ctx := context.Background()
	db, err := sqlite.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	clock := domain.NewMockClock(time.Date(2026, 8, 19, 8, 0, 0, 0, time.UTC))
	logger := logging.New("error", "json", os.Stderr)
	return &testEnv{
		db:                db,
		cohortRepo:        sqlite.NewCohortRepo(db),
		docRepo:           sqlite.NewStepRepo(db),
		operationRepo:     sqlite.NewOperationRepo(db),
		qualificationRepo: sqlite.NewQualificationRepo(db),
		incidentRepo:      sqlite.NewIncidentRepo(db),
		callbackRepo:      sqlite.NewCallbackRepo(db),
		capacityRepo:      sqlite.NewCapacityRepo(db),
		failureRepo:       sqlite.NewFailureRepo(db),
		shardWriter:       shard.NewWriter(shardDir, clock),
		shardReader:       shard.NewReader(shardDir),
		idGen:             NewIDGen(),
		clock:             clock,
		logger:            logger,
	}
}

func (e *testEnv) close() {
	e.db.Close()
}

func (e *testEnv) newIngestSvc() *IngestService {
	return NewIngestService(e.cohortRepo, e.docRepo, e.shardWriter, e.idGen, e.clock)
}

func (e *testEnv) newScheduleSvc(claimTimeout time.Duration) *ScheduleService {
	return NewScheduleService(e.cohortRepo, e.operationRepo, e.idGen, e.clock, claimTimeout, 3, e.logger)
}

func (e *testEnv) newExecuteSvc() *ExecuteService {
	parser := NewMultiFormatParser(e.shardReader)
	validator := NewValidationService()
	incidentSvc := NewIncidentService(e.incidentRepo, e.idGen, e.clock)
	return NewExecuteService(e.operationRepo, e.cohortRepo, e.docRepo, e.qualificationRepo, incidentSvc, parser, validator, e.idGen, e.clock, e.logger)
}

func (e *testEnv) newRescheduleSvc() *RescheduleService {
	callbackSvc := NewCallbackService(e.callbackRepo, e.idGen, e.clock, "secret", 3, time.Second, 10*time.Second, NoopCallbackSender{})
	return NewRescheduleService(e.cohortRepo, e.qualificationRepo, callbackSvc, e.idGen, e.clock, e.logger)
}

func (e *testEnv) newCapacitySvc(dailyLimit, maxQueue int) *CapacityService {
	return NewCapacityService(e.capacityRepo, e.cohortRepo, e.clock, dailyLimit, maxQueue)
}

func (e *testEnv) newCallbackSvc() *CallbackService {
	return NewCallbackService(e.callbackRepo, e.idGen, e.clock, "secret", 3, time.Second, 10*time.Second, NoopCallbackSender{})
}

func (e *testEnv) newIncidentSvc() *IncidentService {
	return NewIncidentService(e.incidentRepo, e.idGen, e.clock)
}

func makeDocContent(t *testing.T, docType, format string, rows []map[string]any) json.RawMessage {
	t.Helper()
	if format == "json" {
		data, _ := json.Marshal(rows)
		return data
	}
	return json.RawMessage(`[]`)
}
