package worker

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"skillflow/internal/domain"
	"skillflow/internal/logging"
	"skillflow/internal/service"
	"skillflow/internal/store/shard"
	"skillflow/internal/store/sqlite"
)

type wTestEnv struct {
	db                *sqlite.DB
	cohortRepo        *sqlite.CohortRepo
	operationRepo     *sqlite.OperationRepo
	qualificationRepo *sqlite.QualificationRepo
	callbackRepo      *sqlite.CallbackRepo
	capacityRepo      *sqlite.CapacityRepo
	failureRepo       *sqlite.FailureRepo
	idGen             *service.IDGen
	clock             *domain.MockClock
	logger            *logging.Logger
}

func newWTestEnv(t *testing.T) *wTestEnv {
	t.Helper()
	dir := t.TempDir()
	ctx := context.Background()
	db, err := sqlite.Open(ctx, filepath.Join(dir, "test.db"))
	require.NoError(t, err)
	require.NoError(t, db.Migrate(ctx))
	t.Cleanup(func() { db.Close() })
	clock := domain.NewMockClock(time.Date(2026, 8, 19, 8, 0, 0, 0, time.UTC))
	return &wTestEnv{
		db:                db,
		cohortRepo:        sqlite.NewCohortRepo(db),
		operationRepo:     sqlite.NewOperationRepo(db),
		qualificationRepo: sqlite.NewQualificationRepo(db),
		callbackRepo:      sqlite.NewCallbackRepo(db),
		capacityRepo:      sqlite.NewCapacityRepo(db),
		failureRepo:       sqlite.NewFailureRepo(db),
		idGen:             service.NewIDGen(),
		clock:             clock,
		logger:            logging.New("error", "json", os.Stderr),
	}
}

func TestReclaimWorkerTickReclaimsExpired(t *testing.T) {
	env := newWTestEnv(t)
	ctx := context.Background()
	scheduleSvc := service.NewScheduleService(env.cohortRepo, env.operationRepo, env.idGen, env.clock, 5*time.Minute, 3, env.logger)
	cohort := domain.NewCohort("bat_w1", "rp", "VF", "AF", 1, 1, env.clock.Now(), env.clock.Now(), domain.PriorityNormal)
	cohort.Status = domain.CohortStatusProcessing
	require.NoError(t, env.cohortRepo.Insert(ctx, cohort))
	operation := domain.NewExecutionOperation("tsk_w1", cohort.ID, env.clock.Now())
	operation.Status = domain.OperationStatusClaimed
	operation.Assignee = "exec1"
	expiry := env.clock.Now().Add(-time.Minute)
	operation.LeaseExpiry = &expiry
	operation.ClaimedAt = &expiry
	operation.AttemptCount = 1
	require.NoError(t, env.operationRepo.Insert(ctx, operation))
	w := NewReclaimWorker(scheduleSvc, 30*time.Second, env.logger)
	err := w.Tick(ctx)
	require.NoError(t, err)
	got, err := env.operationRepo.GetByID(ctx, "tsk_w1")
	require.NoError(t, err)
	assert.Equal(t, domain.OperationStatusPending, got.Status)
}

func TestReclaimWorkerTickNoExpired(t *testing.T) {
	env := newWTestEnv(t)
	ctx := context.Background()
	scheduleSvc := service.NewScheduleService(env.cohortRepo, env.operationRepo, env.idGen, env.clock, 5*time.Minute, 3, env.logger)
	w := NewReclaimWorker(scheduleSvc, 30*time.Second, env.logger)
	err := w.Tick(ctx)
	require.NoError(t, err)
}

func TestSchedulerWorkerTickSchedules(t *testing.T) {
	env := newWTestEnv(t)
	ctx := context.Background()
	scheduleSvc := service.NewScheduleService(env.cohortRepo, env.operationRepo, env.idGen, env.clock, 5*time.Minute, 3, env.logger)
	rescheduleSvc := service.NewRescheduleService(env.cohortRepo, env.qualificationRepo, nil, env.idGen, env.clock, env.logger)
	capacitySvc := service.NewCapacityService(env.capacityRepo, env.cohortRepo, env.clock, 100, 10)
	cohort := domain.NewCohort("bat_sw1", "rp", "VF", "AF", 1, 1, env.clock.Now(), env.clock.Now(), domain.PriorityNormal)
	cohort.Status = domain.CohortStatusQueued
	require.NoError(t, env.cohortRepo.Insert(ctx, cohort))
	w := NewSchedulerWorker(scheduleSvc, rescheduleSvc, capacitySvc, 10*time.Second, env.logger)
	err := w.Tick(ctx)
	require.NoError(t, err)
	pending, _ := env.operationRepo.CountByStatus(ctx, domain.OperationStatusPending)
	assert.Equal(t, 1, pending)
}

func TestCallbackRetryWorkerTickEmpty(t *testing.T) {
	env := newWTestEnv(t)
	ctx := context.Background()
	callbackSvc := service.NewCallbackService(env.callbackRepo, env.idGen, env.clock, "secret", 3, time.Second, 10*time.Second, service.NoopCallbackSender{})
	failureSvc := service.NewFailureService(env.failureRepo, env.idGen, env.clock)
	w := NewCallbackRetryWorker(callbackSvc, failureSvc, 30*time.Second, env.logger)
	err := w.Tick(ctx)
	require.NoError(t, err)
}

func TestManagerStartAndStop(t *testing.T) {
	env := newWTestEnv(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	scheduleSvc := service.NewScheduleService(env.cohortRepo, env.operationRepo, env.idGen, env.clock, 5*time.Minute, 3, env.logger)
	mgr := NewManager(env.logger)
	mgr.Register(NewReclaimWorker(scheduleSvc, 1*time.Hour, env.logger))
	mgr.Start(ctx)
	assert.Equal(t, 1, mgr.WorkerCount())
	stopCtx, stopCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer stopCancel()
	require.NoError(t, mgr.Stop(stopCtx))
}

func TestManagerMultipleWorkers(t *testing.T) {
	env := newWTestEnv(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	scheduleSvc := service.NewScheduleService(env.cohortRepo, env.operationRepo, env.idGen, env.clock, 5*time.Minute, 3, env.logger)
	callbackSvc := service.NewCallbackService(env.callbackRepo, env.idGen, env.clock, "secret", 3, time.Second, 10*time.Second, service.NoopCallbackSender{})
	failureSvc := service.NewFailureService(env.failureRepo, env.idGen, env.clock)
	rescheduleSvc := service.NewRescheduleService(env.cohortRepo, env.qualificationRepo, nil, env.idGen, env.clock, env.logger)
	capacitySvc := service.NewCapacityService(env.capacityRepo, env.cohortRepo, env.clock, 100, 10)
	mgr := NewManager(env.logger)
	mgr.Register(NewReclaimWorker(scheduleSvc, 1*time.Hour, env.logger))
	mgr.Register(NewCallbackRetryWorker(callbackSvc, failureSvc, 1*time.Hour, env.logger))
	mgr.Register(NewSchedulerWorker(scheduleSvc, rescheduleSvc, capacitySvc, 1*time.Hour, env.logger))
	mgr.Start(ctx)
	assert.Equal(t, 3, mgr.WorkerCount())
	stopCtx, stopCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer stopCancel()
	require.NoError(t, mgr.Stop(stopCtx))
}

var _ = shard.NewReader
