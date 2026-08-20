package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"skillflow/internal/domain"
)

func TestExecuteProcessOperationWithValidSteps(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	ingestSvc := env.newIngestSvc()
	executeSvc := env.newExecuteSvc()
	scheduleSvc := env.newScheduleSvc(5 * 1000000000)
	req := IngestRequest{
		ReporterID:    "rp01",
		OrganizerCode: "VF001",
		ReceiverCode:  "AF002",
		Priority:      domain.PriorityNormal,
		Steps: []IngestStep{
			{
				Type:    domain.DocTypeSerialList,
				Format:  domain.DocFormatJSON,
				Content: json.RawMessage(`[{"serial_number":"SN001","part_code":"PC001","quantity":10,"inspection_result":"pass"}]`),
			},
		},
	}
	result, err := ingestSvc.Ingest(ctx, req, 1, 1, env.clock.Now())
	require.NoError(t, err)
	cohort, _ := env.cohortRepo.GetByID(ctx, result.CohortID)
	require.NoError(t, env.cohortRepo.UpdateStatus(ctx, cohort.ID, domain.CohortStatusQueued, env.clock.Now()))
	_, err = scheduleSvc.SchedulePending(ctx)
	require.NoError(t, err)
	operation, err := scheduleSvc.AssignOperation(ctx, "exec1")
	require.NoError(t, err)
	require.NotNil(t, operation)
	execResult, err := executeSvc.ProcessOperation(ctx, operation)
	require.NoError(t, err)
	assert.Equal(t, domain.OperationStatusCompleted, execResult.Status)
	assert.Equal(t, 1, execResult.ValidDocs)
	assert.NotEmpty(t, execResult.QualificationID)
}

func TestExecuteProcessOperationRejectsUnclaimed(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	executeSvc := env.newExecuteSvc()
	cohort := domain.NewCohort("bat_unclaimed", "rp", "VF", "AF", 1, 1, env.clock.Now(), env.clock.Now(), domain.PriorityNormal)
	require.NoError(t, env.cohortRepo.Insert(ctx, cohort))
	operation := domain.NewExecutionOperation("tsk_unclaimed", cohort.ID, env.clock.Now())
	_, err := executeSvc.ProcessOperation(ctx, operation)
	assert.Error(t, err)
}

func TestExecuteClaimAndProcess(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	ingestSvc := env.newIngestSvc()
	executeSvc := env.newExecuteSvc()
	scheduleSvc := env.newScheduleSvc(5 * 1000000000)
	req := IngestRequest{
		ReporterID:    "rp01",
		OrganizerCode: "VF001",
		ReceiverCode:  "AF002",
		Priority:      domain.PriorityNormal,
		Steps: []IngestStep{
			{
				Type:    domain.DocTypeSerialList,
				Format:  domain.DocFormatJSON,
				Content: json.RawMessage(`[{"serial_number":"SN001","part_code":"PC001","quantity":5,"inspection_result":"pass"}]`),
			},
		},
	}
	result, err := ingestSvc.Ingest(ctx, req, 1, 1, env.clock.Now())
	require.NoError(t, err)
	require.NoError(t, env.cohortRepo.UpdateStatus(ctx, result.CohortID, domain.CohortStatusQueued, env.clock.Now()))
	_, err = scheduleSvc.SchedulePending(ctx)
	require.NoError(t, err)
	execResult, err := executeSvc.ClaimAndProcess(ctx, "exec1")
	require.NoError(t, err)
	require.NotNil(t, execResult)
	assert.Equal(t, domain.OperationStatusCompleted, execResult.Status)
}

func TestExecuteClaimAndProcessEmpty(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	executeSvc := env.newExecuteSvc()
	result, err := executeSvc.ClaimAndProcess(ctx, "exec1")
	require.NoError(t, err)
	assert.Nil(t, result)
}

func TestPublic54ExecuteProcessOperationWithValidSteps(t *testing.T) {
	env := newTestEnv(t)
	defer env.close()
	ctx := context.Background()
	ingestSvc := env.newIngestSvc()
	executeSvc := env.newExecuteSvc()
	scheduleSvc := env.newScheduleSvc(5 * 1000000000)
	req := IngestRequest{
		ReporterID:    "rp01",
		OrganizerCode: "VF001",
		ReceiverCode:  "AF002",
		Priority:      domain.PriorityNormal,
		Steps: []IngestStep{
			{
				Type:    domain.DocTypeSerialList,
				Format:  domain.DocFormatJSON,
				Content: json.RawMessage(`[{"serial_number":"SN001","part_code":"PC001","quantity":10,"inspection_result":"pass"}]`),
			},
		},
	}
	result, err := ingestSvc.Ingest(ctx, req, 1, 1, env.clock.Now())
	require.NoError(t, err)
	cohort, _ := env.cohortRepo.GetByID(ctx, result.CohortID)
	require.NoError(t, env.cohortRepo.UpdateStatus(ctx, cohort.ID, domain.CohortStatusQueued, env.clock.Now()))
	_, err = scheduleSvc.SchedulePending(ctx)
	require.NoError(t, err)
	operation, err := scheduleSvc.AssignOperation(ctx, "exec1")
	require.NoError(t, err)
	require.NotNil(t, operation)
	execResult, err := executeSvc.ProcessOperation(ctx, operation)
	require.NoError(t, err)
	assert.Equal(t, domain.OperationStatusCompleted, execResult.Status)
	assert.Equal(t, 1, execResult.ValidDocs)
	assert.NotEmpty(t, execResult.QualificationID)
}
