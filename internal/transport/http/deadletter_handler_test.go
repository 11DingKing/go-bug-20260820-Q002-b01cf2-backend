package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"skillflow/internal/deadletter"
	"skillflow/internal/domain"
	"skillflow/internal/service"
	"skillflow/internal/store/sqlite"
)

type dlTestEnv struct {
	*httpTestEnv
	svc *deadletter.Service
}

func newDLTestEnv(t *testing.T) *dlTestEnv {
	t.Helper()
	env := newHTTPTestEnv(t)
	runner := sqlite.NewTxRunner(env.db)
	repo := sqlite.NewDeadLetterRepo(env.db, runner)
	svc := deadletter.NewService(repo, &dlIDGen{idGen: service.NewIDGen()}, env.clock)
	return &dlTestEnv{httpTestEnv: env, svc: svc}
}

type dlIDGen struct{ idGen *service.IDGen }

func (g *dlIDGen) NewID() string { return g.idGen.FailureID() }

func makeDLCohortAndCallback(t *testing.T, env *dlTestEnv, cbkID string) *domain.CallbackReceipt {
	t.Helper()
	ctx := context.Background()
	now := env.clock.Now()
	cohort := domain.NewCohort("bat_"+cbkID, "rp", "VF", "AF", 1, 1, now, now, domain.PriorityNormal)
	require.NoError(t, env.cohortRepo.Insert(ctx, cohort))
	cbRepo := sqlite.NewCallbackRepo(env.db)
	receipt := domain.NewCallbackReceipt(cbkID, cohort.ID, domain.CallbackTargetSupplyFactory, "organizer://VF/cb", `{}`, "sig", now)
	require.NoError(t, cbRepo.Insert(ctx, receipt))
	return receipt
}

func TestListDeadLettersHTTP(t *testing.T) {
	env := newDLTestEnv(t)
	ctx := context.Background()
	receipt := makeDLCohortAndCallback(t, env, "cbk_dl_list")
	_, err := env.svc.Bury(ctx, deadletter.BuryRequest{
		EntityType: deadletter.EntityCallback, EntityID: receipt.ID, LastError: "exhausted", Attempts: 5,
	})
	require.NoError(t, err)
	deps := &Dependencies{DeadLetterSvc: env.svc, DB: env.db, DataDir: env.cfg.Storage.DataDir}
	srv := NewServer(env.cfg, deps, env.logger)
	req := httptest.NewRequest("GET", "/api/deadletters?page=1&page_size=10", nil)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
	var resp PaginatedResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, 1, resp.Total)
}

func TestGetDeadLetterHTTP(t *testing.T) {
	env := newDLTestEnv(t)
	ctx := context.Background()
	failure, err := env.svc.Bury(ctx, deadletter.BuryRequest{
		EntityType: deadletter.EntityOperation, EntityID: "tsk_dl_get", LastError: "dead", Attempts: 3,
	})
	require.NoError(t, err)
	deps := &Dependencies{DeadLetterSvc: env.svc, DB: env.db, DataDir: env.cfg.Storage.DataDir}
	srv := NewServer(env.cfg, deps, env.logger)
	req := httptest.NewRequest("GET", "/api/deadletters/"+failure.ID, nil)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
	var resp FailureResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, "tsk_dl_get", resp.EntityID)
	assert.Equal(t, "dead_letter", resp.Status)
}

func TestGetDeadLetterNotFoundHTTP(t *testing.T) {
	env := newDLTestEnv(t)
	deps := &Dependencies{DeadLetterSvc: env.svc, DB: env.db, DataDir: env.cfg.Storage.DataDir}
	srv := NewServer(env.cfg, deps, env.logger)
	req := httptest.NewRequest("GET", "/api/deadletters/nope", nil)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestRequeueDeadLetterHTTPResetsCallback(t *testing.T) {
	env := newDLTestEnv(t)
	ctx := context.Background()
	receipt := makeDLCohortAndCallback(t, env, "cbk_dl_rq")
	cbRepo := sqlite.NewCallbackRepo(env.db)
	receipt.Status = domain.CallbackStatusBuried
	require.NoError(t, cbRepo.Update(ctx, receipt))
	failure, err := env.svc.Bury(ctx, deadletter.BuryRequest{
		EntityType: deadletter.EntityCallback, EntityID: receipt.ID, LastError: "exhausted", Attempts: 5,
	})
	require.NoError(t, err)
	deps := &Dependencies{DeadLetterSvc: env.svc, DB: env.db, DataDir: env.cfg.Storage.DataDir}
	srv := NewServer(env.cfg, deps, env.logger)
	req := httptest.NewRequest("POST", "/api/deadletters/"+failure.ID+"/requeue", nil)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
	var resp FailureResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, "manual_retry_pending", resp.Status)
	got, err := cbRepo.GetByID(ctx, receipt.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.CallbackStatusPending, got.Status, "requeue resets callback to pending")
}

func TestRequeueDeadLetterAlreadyRetriedHTTP(t *testing.T) {
	env := newDLTestEnv(t)
	ctx := context.Background()
	now := env.clock.Now()
	cohortRepo := sqlite.NewCohortRepo(env.db)
	operationRepo := sqlite.NewOperationRepo(env.db)
	cohort := domain.NewCohort("bat_dup_dl", "rp", "VF", "AF", 1, 1, now, now, domain.PriorityNormal)
	require.NoError(t, cohortRepo.Insert(ctx, cohort))
	operation := domain.NewExecutionOperation("tsk_dup_dl", cohort.ID, now)
	operation.Status = domain.OperationStatusFailed
	require.NoError(t, operationRepo.Insert(ctx, operation))
	failure, err := env.svc.Bury(ctx, deadletter.BuryRequest{
		EntityType: deadletter.EntityOperation, EntityID: "tsk_dup_dl", LastError: "dead", Attempts: 3,
	})
	require.NoError(t, err)
	_, err = env.svc.Requeue(ctx, failure.ID)
	require.NoError(t, err)
	got, _ := env.svc.Get(ctx, failure.ID)
	got.MarkRetried(env.clock.Now().Add(time.Minute))
	// Persist the retried status so a subsequent requeue sees it as terminal.
	dlRepo := sqlite.NewDeadLetterRepo(env.db, sqlite.NewTxRunner(env.db))
	_ = dlRepo.UpdateStatus(ctx, failure.ID, domain.FailureStatusRetried, got.UpdatedAt)
	deps := &Dependencies{DeadLetterSvc: env.svc, DB: env.db, DataDir: env.cfg.Storage.DataDir}
	srv := NewServer(env.cfg, deps, env.logger)
	req := httptest.NewRequest("POST", "/api/deadletters/"+failure.ID+"/requeue", nil)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	assert.Equal(t, http.StatusConflict, w.Code)
}
