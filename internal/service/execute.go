package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"skillflow/internal/domain"
	"skillflow/internal/logging"
)

type ExecuteService struct {
	operationRepo     OperationRepository
	cohortRepo        CohortRepository
	docRepo           StepRepository
	qualificationRepo QualificationRepository
	incidentSvc       *IncidentService
	parser            *MultiFormatParser
	validator         *ValidationService
	idGen             *IDGen
	clock             domain.Clock
	logger            *logging.Logger
}

func NewExecuteService(
	operationRepo OperationRepository,
	cohortRepo CohortRepository,
	docRepo StepRepository,
	qualificationRepo QualificationRepository,
	incidentSvc *IncidentService,
	parser *MultiFormatParser,
	validator *ValidationService,
	idGen *IDGen,
	clock domain.Clock,
	logger *logging.Logger,
) *ExecuteService {
	return &ExecuteService{
		operationRepo:     operationRepo,
		cohortRepo:        cohortRepo,
		docRepo:           docRepo,
		qualificationRepo: qualificationRepo,
		incidentSvc:       incidentSvc,
		parser:            parser,
		validator:         validator,
		idGen:             idGen,
		clock:             clock,
		logger:            logger,
	}
}

type ExecutionResult struct {
	OperationID     string
	CohortID        string
	StepCount       int
	ValidDocs       int
	Isolated        int
	QualificationID string
	Status          domain.OperationStatus
}

func (s *ExecuteService) ProcessOperation(ctx context.Context, operation *domain.ExecutionOperation) (*ExecutionResult, error) {
	now := s.clock.Now()
	// Gate: only a claimed operation (an active, non-expired lease) may be
	// executed. The previous check rejected the *legal* case — it returned an
	// error when the status WAS Claimed — so valid leases were misjudged as
	// unexecutable after restart and the lifecycle stalled before completion.
	// Reject everything that is not Claimed, and log the genuine rejection so
	// real failures remain on record as evidence.
	if operation.Status != domain.OperationStatusClaimed {
		s.logger.Warn().
			Str("operation_id", operation.ID).
			Str("cohort_id", operation.CohortID).
			Str("status", string(operation.Status)).
			Msg("rejecting unclaimed operation; lease not executable")
		return nil, fmt.Errorf("%w: operation %s is not claimed", domain.ErrInvalidTransition, operation.ID)
	}
	cohort, err := s.cohortRepo.GetByID(ctx, operation.CohortID)
	if err != nil {
		return nil, fmt.Errorf("get cohort: %w", err)
	}
	docs, err := s.docRepo.ListByCohort(ctx, cohort.ID)
	if err != nil {
		return nil, fmt.Errorf("list steps: %w", err)
	}
	result := &ExecutionResult{
		OperationID: operation.ID,
		CohortID:    cohort.ID,
		Status:      domain.OperationStatusClaimed,
	}
	var allSerials []string
	for _, doc := range docs {
		parsed, err := s.parser.ParseFromShard(ctx, &doc)
		if err != nil {
			s.handleBadPart(ctx, cohort.ID, doc.ID, domain.IncidentReasonFormatIncomplete, err.Error())
			result.Isolated++
			continue
		}
		parsedAt := s.clock.Now()
		if err := s.docRepo.UpdateStatus(ctx, doc.ID, domain.DocStatusParsed, &parsedAt); err != nil {
			return nil, fmt.Errorf("update doc status: %w", err)
		}
		report, err := s.validator.ValidateStep(ctx, parsed)
		if err != nil {
			s.handleBadPart(ctx, cohort.ID, doc.ID, domain.IncidentReasonFormatIncomplete, err.Error())
			result.Isolated++
			continue
		}
		if report.InvalidRows > 0 {
			detail := s.buildValidationDetail(report)
			s.handleBadPart(ctx, cohort.ID, doc.ID, domain.IncidentReasonMismatched, detail)
			result.Isolated++
		}
		if err := s.docRepo.UpdateStatus(ctx, doc.ID, domain.DocStatusValidated, nil); err != nil {
			return nil, fmt.Errorf("update doc validated: %w", err)
		}
		for _, row := range parsed.Rows {
			if row.IsValid() {
				allSerials = append(allSerials, row.SerialNumber)
			}
		}
		result.ValidDocs++
	}
	result.StepCount = len(docs)
	if len(allSerials) > 0 {
		serialStr := strings.Join(allSerials, ",")
		vResult := s.validator.DetermineOverallResult(&ValidationReport{
			ValidRows:   result.ValidDocs,
			InvalidRows: result.Isolated,
		})
		qualificationEntry := domain.NewQualificationEntry(
			s.idGen.QualificationID(), cohort.ID, cohort.TrainingSeq,
			serialStr, vResult, operation.Assignee, now,
		)
		if err := s.qualificationRepo.Insert(ctx, qualificationEntry); err != nil {
			return nil, fmt.Errorf("qualification insert: %w", err)
		}
		result.QualificationID = qualificationEntry.ID
	}
	if err := s.cohortRepo.UpdateStatus(ctx, cohort.ID, domain.CohortStatusVerified, now); err != nil {
		return nil, fmt.Errorf("cohort to verified: %w", err)
	}
	if err := operation.Complete("processed", now); err != nil {
		return nil, fmt.Errorf("operation complete: %w", err)
	}
	if err := s.operationRepo.Update(ctx, operation); err != nil {
		return nil, fmt.Errorf("operation update: %w", err)
	}
	result.Status = operation.Status
	return result, nil
}

func (s *ExecuteService) handleBadPart(ctx context.Context, cohortID, docID string, reason domain.IncidentReason, detail string) {
	_, err := s.incidentSvc.Isolate(ctx, cohortID, docID, reason, detail)
	if err != nil {
		s.logger.Error().Str("cohort_id", cohortID).Str("doc_id", docID).Err(err).
			Msg("failed to isolate bad part")
	}
}

func (s *ExecuteService) buildValidationDetail(report *ValidationReport) string {
	var b strings.Builder
	for _, r := range report.Results {
		if !r.IsValid && len(r.Errors) > 0 {
			b.WriteString(fmt.Sprintf("row %d: %s; ", r.RowNumber, strings.Join(r.Errors, ", ")))
		}
	}
	return b.String()
}

func (s *ExecuteService) ClaimAndProcess(ctx context.Context, assignee string) (*ExecutionResult, error) {
	now := s.clock.Now()
	operation, err := s.operationRepo.ClaimNext(ctx, assignee, 5*time.Minute, now)
	if err != nil {
		return nil, fmt.Errorf("claim next: %w", err)
	}
	if operation == nil {
		return nil, nil
	}
	return s.ProcessOperation(ctx, operation)
}
