package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"skillflow/internal/domain"
)

func TestResumeRecoverRependsExpiredOperations(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	scheduleSvc := env.newScheduleSvc(5 * time.Minute)
	ingestSvc := env.newIngestSvc()
	rescheduleSvc := env.newRescheduleSvc()
	resumeSvc := NewResumeService(env.cohortRepo, env.operationRepo, ingestSvc, scheduleSvc, rescheduleSvc, env.clock, env.logger)
	cohort := domain.NewCohort("bat_resume1", "rp", "VF", "AF", 1, 1, testBaseTime, testBaseTime, domain.PriorityNormal)
	cohort.Status = domain.CohortStatusQueued
	require.NoError(t, env.cohortRepo.Insert(ctx, cohort))
	operation := domain.NewExecutionOperation("tsk_resume1", cohort.ID, testBaseTime)
	operation.Status = domain.OperationStatusClaimed
	operation.Assignee = "exec1"
	expiry := testBaseTime.Add(-time.Minute)
	operation.LeaseExpiry = &expiry
	operation.ClaimedAt = &testBaseTime
	operation.AttemptCount = 1
	require.NoError(t, env.operationRepo.Insert(ctx, operation))
	report, err := resumeSvc.Recover(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, report.RependedOperations)
	got, err := env.operationRepo.GetByID(ctx, "tsk_resume1")
	require.NoError(t, err)
	assert.Equal(t, domain.OperationStatusPending, got.Status)
	assert.Empty(t, got.Assignee)
}

func TestResumeRecoverRestoresSeenCohorts(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	cohort := domain.NewCohort("bat_seen", "rp", "VF001", "AF002", 42, 1, testBaseTime, testBaseTime, domain.PriorityNormal)
	require.NoError(t, env.cohortRepo.Insert(ctx, cohort))
	ingestSvc := NewIngestService(env.cohortRepo, env.docRepo, env.shardWriter, env.idGen, env.clock)
	scheduleSvc := env.newScheduleSvc(5 * time.Minute)
	rescheduleSvc := env.newRescheduleSvc()
	resumeSvc := NewResumeService(env.cohortRepo, env.operationRepo, ingestSvc, scheduleSvc, rescheduleSvc, env.clock, env.logger)
	report, err := resumeSvc.Recover(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, report.RecoveredSeenSet)
	req := IngestRequest{
		ReporterID:    "rp",
		OrganizerCode: "VF001",
		ReceiverCode:  "AF002",
		Priority:      domain.PriorityNormal,
		Steps: []IngestStep{
			{Type: domain.DocTypePackingList, Format: domain.DocFormatJSON, Content: []byte("[]")},
		},
	}
	_, err = ingestSvc.Ingest(ctx, req, 42, 2, testBaseTime)
	assert.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrCohortAlreadyExists)
}

func TestResumeRecoverNoActiveOperations(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	ingestSvc := env.newIngestSvc()
	scheduleSvc := env.newScheduleSvc(5 * time.Minute)
	rescheduleSvc := env.newRescheduleSvc()
	resumeSvc := NewResumeService(env.cohortRepo, env.operationRepo, ingestSvc, scheduleSvc, rescheduleSvc, env.clock, env.logger)
	report, err := resumeSvc.Recover(ctx)
	require.NoError(t, err)
	assert.Equal(t, 0, report.RependedOperations)
	assert.Equal(t, 0, report.FailedOperations)
}

func TestResumePersistUnfinishedCohortsAcrossRestart(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	cohort := domain.NewCohort("bat_persist", "rp", "VF", "AF", 1, 1, testBaseTime, testBaseTime, domain.PriorityNormal)
	cohort.Status = domain.CohortStatusVerified
	require.NoError(t, env.cohortRepo.Insert(ctx, cohort))
	ingestSvc := env.newIngestSvc()
	scheduleSvc := env.newScheduleSvc(5 * time.Minute)
	rescheduleSvc := env.newRescheduleSvc()
	resumeSvc := NewResumeService(env.cohortRepo, env.operationRepo, ingestSvc, scheduleSvc, rescheduleSvc, env.clock, env.logger)
	report, err := resumeSvc.Recover(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, report.RecoveredCohorts)
	assert.False(t, report.RestoredWatermark.IsZero())
}
