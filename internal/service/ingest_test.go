package service

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"skillflow/internal/domain"
)

func TestIngestServiceCreatesCohortAndSteps(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	svc := env.newIngestSvc()
	req := IngestRequest{
		ReporterID:    "rp01",
		OrganizerCode: "VF001",
		ReceiverCode:  "AF002",
		Priority:      domain.PriorityNormal,
		Steps: []IngestStep{
			{Type: domain.DocTypePackingList, Format: domain.DocFormatJSON, Content: json.RawMessage(`[]`)},
			{Type: domain.DocTypeSerialList, Format: domain.DocFormatJSON, Content: json.RawMessage(`[]`)},
		},
	}
	result, err := svc.Ingest(ctx, req, 1, 1, env.clock.Now())
	require.NoError(t, err)
	assert.NotEmpty(t, result.CohortID)
	assert.Len(t, result.StepIDs, 2)
	assert.Len(t, result.ShardRefs, 2)
	cohort, err := env.cohortRepo.GetByID(ctx, result.CohortID)
	require.NoError(t, err)
	assert.Equal(t, domain.CohortStatusReceived, cohort.Status)
	assert.Equal(t, 2, cohort.StepCount)
}

func TestIngestServiceDuplicateRejectsIdempotent(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	svc := env.newIngestSvc()
	req := IngestRequest{
		ReporterID:    "rp01",
		OrganizerCode: "VF001",
		ReceiverCode:  "AF002",
		Priority:      domain.PriorityNormal,
		Steps: []IngestStep{
			{Type: domain.DocTypePackingList, Format: domain.DocFormatJSON, Content: json.RawMessage(`[]`)},
		},
	}
	_, err := svc.Ingest(ctx, req, 42, 1, env.clock.Now())
	require.NoError(t, err)
	_, err = svc.Ingest(ctx, req, 42, 2, env.clock.Now())
	assert.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrCohortAlreadyExists)
}

func TestIngestServiceValidatesInput(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	svc := env.newIngestSvc()
	cases := []struct {
		name string
		req  IngestRequest
		seq  int
	}{
		{"empty reporter", IngestRequest{OrganizerCode: "V", ReceiverCode: "R", Priority: domain.PriorityNormal, Steps: []IngestStep{{}}}, 1},
		{"empty organizer", IngestRequest{ReporterID: "R", ReceiverCode: "R", Priority: domain.PriorityNormal, Steps: []IngestStep{{}}}, 1},
		{"invalid priority", IngestRequest{ReporterID: "R", OrganizerCode: "V", ReceiverCode: "R", Priority: "invalid", Steps: []IngestStep{{}}}, 1},
		{"no steps", IngestRequest{ReporterID: "R", OrganizerCode: "V", ReceiverCode: "R", Priority: domain.PriorityNormal}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.Ingest(ctx, tc.req, tc.seq, tc.seq, env.clock.Now())
			assert.Error(t, err)
		})
	}
}

func TestIngestServiceConcurrentSafe(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	svc := env.newIngestSvc()
	var wg sync.WaitGroup
	errs := make([]error, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			req := IngestRequest{
				ReporterID:    fmt.Sprintf("rp%02d", idx),
				OrganizerCode: fmt.Sprintf("VF%03d", idx),
				ReceiverCode:  "AF002",
				Priority:      domain.PriorityNormal,
				Steps: []IngestStep{
					{Type: domain.DocTypePackingList, Format: domain.DocFormatJSON, Content: json.RawMessage(`[]`)},
				},
			}
			_, errs[idx] = svc.Ingest(ctx, req, idx+1, idx+1, env.clock.Now())
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		assert.NoError(t, err, "goroutine %d failed", i)
	}
	cohorts, _, err := env.cohortRepo.List(ctx, "", 1, 100)
	require.NoError(t, err)
	assert.Len(t, cohorts, 10)
}

func TestIngestServiceRerecoveryWithOriginalCohort(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	svc := env.newIngestSvc()
	req := IngestRequest{
		ReporterID:       "rp01",
		OrganizerCode:    "VF001",
		ReceiverCode:     "AF002",
		Priority:         domain.PriorityNormal,
		IsRerecovery:     true,
		OriginalCohortID: "bat_original",
		Steps: []IngestStep{
			{Type: domain.DocTypePackingList, Format: domain.DocFormatJSON, Content: json.RawMessage(`[]`)},
		},
	}
	result, err := svc.Ingest(ctx, req, 100, 100, env.clock.Now())
	require.NoError(t, err)
	cohort, err := env.cohortRepo.GetByID(ctx, result.CohortID)
	require.NoError(t, err)
	assert.True(t, cohort.IsRerecovery)
	assert.Equal(t, "bat_original", cohort.OriginalCohortID)
}

func TestIngestServiceRerecoveryRejectsWithoutOriginal(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	svc := env.newIngestSvc()
	req := IngestRequest{
		ReporterID:    "rp01",
		OrganizerCode: "VF001",
		ReceiverCode:  "AF002",
		Priority:      domain.PriorityNormal,
		IsRerecovery:  true,
		Steps: []IngestStep{
			{Type: domain.DocTypePackingList, Format: domain.DocFormatJSON, Content: json.RawMessage(`[]`)},
		},
	}
	_, err := svc.Ingest(ctx, req, 1, 1, env.clock.Now())
	assert.Error(t, err)
}

func TestIngestServiceRecoverSeenCohortsPersist(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	svc := env.newIngestSvc()
	req := IngestRequest{
		ReporterID:    "rp01",
		OrganizerCode: "VF001",
		ReceiverCode:  "AF002",
		Priority:      domain.PriorityNormal,
		Steps: []IngestStep{
			{Type: domain.DocTypePackingList, Format: domain.DocFormatJSON, Content: json.RawMessage(`[]`)},
		},
	}
	_, err := svc.Ingest(ctx, req, 77, 1, env.clock.Now())
	require.NoError(t, err)
	svc2 := NewIngestService(env.cohortRepo, env.docRepo, env.shardWriter, env.idGen, env.clock)
	require.NoError(t, svc2.RecoverSeenCohorts(ctx))
	_, err = svc2.Ingest(ctx, req, 77, 2, env.clock.Now())
	assert.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrCohortAlreadyExists)
}

var _ = time.Now
