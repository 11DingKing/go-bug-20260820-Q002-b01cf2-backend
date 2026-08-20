package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"skillflow/internal/config"
	"skillflow/internal/domain"
	"skillflow/internal/logging"
	"skillflow/internal/service"
	"skillflow/internal/store/shard"
	"skillflow/internal/store/sqlite"
)

type httpTestEnv struct {
	db          *sqlite.DB
	cohortRepo  *sqlite.CohortRepo
	shardWriter *shard.Writer
	shardReader *shard.Reader
	shardRecov  *shard.Recovery
	cfg         *config.Config
	logger      *logging.Logger
	clock       *domain.MockClock
}

func newHTTPTestEnv(t *testing.T) *httpTestEnv {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	shardDir := filepath.Join(dir, "shards")
	os.MkdirAll(shardDir, 0o755)
	ctx := context.Background()
	db, err := sqlite.Open(ctx, dbPath)
	require.NoError(t, err)
	require.NoError(t, db.Migrate(ctx))
	t.Cleanup(func() { db.Close() })
	clock := domain.NewMockClock(time.Date(2026, 8, 19, 8, 0, 0, 0, time.UTC))
	cfg := config.Default()
	cfg.Storage.DataDir = dir
	cfg.Storage.ShardDir = shardDir
	return &httpTestEnv{
		db:          db,
		cohortRepo:  sqlite.NewCohortRepo(db),
		shardWriter: shard.NewWriter(shardDir, clock),
		shardReader: shard.NewReader(shardDir),
		shardRecov:  shard.NewRecovery(shardDir),
		cfg:         cfg,
		logger:      logging.New("error", "json", os.Stderr),
		clock:       clock,
	}
}

func TestHealthzReturnsOK(t *testing.T) {
	env := newHTTPTestEnv(t)
	deps := &Dependencies{DB: env.db, DataDir: env.cfg.Storage.DataDir}
	srv := NewServer(env.cfg, deps, env.logger)
	req := httptest.NewRequest("GET", "/healthz", nil)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestReadyzChecksDBAndDataDir(t *testing.T) {
	env := newHTTPTestEnv(t)
	deps := &Dependencies{DB: env.db, DataDir: env.cfg.Storage.DataDir}
	srv := NewServer(env.cfg, deps, env.logger)
	req := httptest.NewRequest("GET", "/readyz", nil)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestReadyzReturns503WhenDBMissing(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.Storage.DataDir = dir
	logger := logging.New("error", "json", os.Stderr)
	deps := &Dependencies{DataDir: dir}
	srv := NewServer(cfg, deps, logger)
	req := httptest.NewRequest("GET", "/readyz", nil)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
}

func TestSubmitTrainingHTTP(t *testing.T) {
	env := newHTTPTestEnv(t)
	idGen := service.NewIDGen()
	docRepo := sqlite.NewStepRepo(env.db)
	ingestSvc := service.NewIngestService(env.cohortRepo, docRepo, env.shardWriter, idGen, env.clock)
	deps := &Dependencies{
		IngestSvc:  ingestSvc,
		CohortRepo: env.cohortRepo,
		DB:         env.db,
		DataDir:    env.cfg.Storage.DataDir,
	}
	srv := NewServer(env.cfg, deps, env.logger)
	body := map[string]any{
		"reporter_id":    "rp01",
		"organizer_code": "VF001",
		"receiver_code":  "AF002",
		"priority":       "normal",
		"training_seq":   1,
		"event_time":     "2026-08-19T08:00:00Z",
		"steps": []map[string]any{
			{"type": "packing_list", "format": "json", "content": []any{}},
		},
	}
	data, _ := json.Marshal(body)
	req := httptest.NewRequest("POST", "/api/cohorts", bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	assert.Equal(t, http.StatusCreated, w.Code)
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.NotEmpty(t, resp["cohort_id"])
}

func TestListCohortsHTTP(t *testing.T) {
	env := newHTTPTestEnv(t)
	ctx := context.Background()
	now := time.Now().UTC()
	cohort := domain.NewCohort("bat_http_list", "rp", "VF", "AF", 1, 1, now, now, domain.PriorityNormal)
	require.NoError(t, env.cohortRepo.Insert(ctx, cohort))
	deps := &Dependencies{CohortRepo: env.cohortRepo, DB: env.db, DataDir: env.cfg.Storage.DataDir}
	srv := NewServer(env.cfg, deps, env.logger)
	req := httptest.NewRequest("GET", "/api/cohorts?page=1&page_size=10", nil)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
	var resp PaginatedResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, 1, resp.Total)
}

func TestGetCohortNotFoundHTTP(t *testing.T) {
	env := newHTTPTestEnv(t)
	deps := &Dependencies{CohortRepo: env.cohortRepo, DB: env.db, DataDir: env.cfg.Storage.DataDir}
	srv := NewServer(env.cfg, deps, env.logger)
	req := httptest.NewRequest("GET", "/api/cohorts/nonexistent", nil)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestSubmitTrainingValidationHTTP(t *testing.T) {
	env := newHTTPTestEnv(t)
	idGen := service.NewIDGen()
	docRepo := sqlite.NewStepRepo(env.db)
	ingestSvc := service.NewIngestService(env.cohortRepo, docRepo, env.shardWriter, idGen, env.clock)
	deps := &Dependencies{IngestSvc: ingestSvc, CohortRepo: env.cohortRepo, DB: env.db, DataDir: env.cfg.Storage.DataDir}
	srv := NewServer(env.cfg, deps, env.logger)
	body := map[string]any{
		"reporter_id":    "",
		"organizer_code": "VF001",
		"receiver_code":  "AF002",
		"priority":       "normal",
		"training_seq":   1,
		"event_time":     "2026-08-19T08:00:00Z",
		"steps":          []map[string]any{},
	}
	data, _ := json.Marshal(body)
	req := httptest.NewRequest("POST", "/api/cohorts", bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestVerifyShardsHTTP(t *testing.T) {
	env := newHTTPTestEnv(t)
	deps := &Dependencies{DB: env.db, DataDir: env.cfg.Storage.DataDir, ShardRecovery: env.shardRecov}
	srv := NewServer(env.cfg, deps, env.logger)
	req := httptest.NewRequest("GET", "/api/shards/verify", nil)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
}
