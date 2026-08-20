package service

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"skillflow/internal/domain"
	"skillflow/internal/store/shard"
)

type IngestRequest struct {
	ReporterID       string
	OrganizerCode    string
	ReceiverCode     string
	Priority         domain.Priority
	Steps            []IngestStep
	IsRerecovery     bool
	OriginalCohortID string
}

type IngestStep struct {
	Type    domain.StepType
	Format  domain.StepFormat
	Content json.RawMessage
}

type IngestResult struct {
	CohortID  string
	StepIDs   []string
	Status    domain.CohortStatus
	ShardRefs []string
}

type IngestService struct {
	cohortRepo  CohortRepository
	docRepo     StepRepository
	shardWriter *shard.Writer
	idGen       *IDGen
	clock       domain.Clock
	mu          sync.Mutex
	seenCohorts map[string]bool
}

func NewIngestService(
	cohortRepo CohortRepository,
	docRepo StepRepository,
	shardWriter *shard.Writer,
	idGen *IDGen,
	clock domain.Clock,
) *IngestService {
	return &IngestService{
		cohortRepo:  cohortRepo,
		docRepo:     docRepo,
		shardWriter: shardWriter,
		idGen:       idGen,
		clock:       clock,
		seenCohorts: make(map[string]bool),
	}
}

func (s *IngestService) Ingest(ctx context.Context, req IngestRequest, trainingSeq, arrivalSeq int, eventTime time.Time) (*IngestResult, error) {
	if err := s.validateRequest(req); err != nil {
		return nil, err
	}
	s.mu.Lock()
	if s.seenCohorts[fmt.Sprintf("%s-%d", req.OrganizerCode, trainingSeq)] {
		s.mu.Unlock()
		return nil, fmt.Errorf("%w: organizer %s training_seq %d", domain.ErrCohortAlreadyExists, req.OrganizerCode, trainingSeq)
	}
	s.mu.Unlock()
	now := s.clock.Now()
	cohortID := s.idGen.CohortID()
	cohort := domain.NewCohort(
		cohortID, req.ReporterID, req.OrganizerCode, req.ReceiverCode,
		trainingSeq, arrivalSeq, eventTime, now, req.Priority,
	)
	cohort.IsRerecovery = req.IsRerecovery
	cohort.OriginalCohortID = req.OriginalCohortID
	cohort.StepCount = len(req.Steps)
	if err := cohort.Validate(); err != nil {
		return nil, fmt.Errorf("cohort validate: %w", err)
	}
	if err := s.cohortRepo.Insert(ctx, cohort); err != nil {
		return nil, fmt.Errorf("cohort insert: %w", err)
	}
	s.mu.Lock()
	s.seenCohorts[fmt.Sprintf("%s-%d", req.OrganizerCode, trainingSeq)] = true
	s.mu.Unlock()
	docIDs := make([]string, 0, len(req.Steps))
	shardRefs := make([]string, 0, len(req.Steps))
	for _, doc := range req.Steps {
		docID := s.idGen.DocID()
		content := shard.StepContent{
			StepID:     docID,
			CohortID:   cohortID,
			DocType:    string(doc.Type),
			Format:     string(doc.Format),
			RawContent: doc.Content,
			WrittenAt:  now.Format(time.RFC3339Nano),
		}
		writeResult, err := s.shardWriter.Write(ctx, content)
		if err != nil {
			return nil, fmt.Errorf("shard write: %w", err)
		}
		domainDoc := &domain.Step{
			ID:         docID,
			CohortID:   cohortID,
			Type:       doc.Type,
			Format:     doc.Format,
			ContentRef: writeResult.ContentRef,
			Checksum:   writeResult.Checksum,
			Status:     domain.DocStatusReceived,
			CreatedAt:  now,
		}
		if err := s.docRepo.Insert(ctx, domainDoc); err != nil {
			return nil, fmt.Errorf("step insert: %w", err)
		}
		docIDs = append(docIDs, docID)
		shardRefs = append(shardRefs, writeResult.ContentRef)
	}
	return &IngestResult{
		CohortID:  cohortID,
		StepIDs:   docIDs,
		Status:    cohort.Status,
		ShardRefs: shardRefs,
	}, nil
}

func (s *IngestService) validateRequest(req IngestRequest) error {
	if req.ReporterID == "" {
		return fmt.Errorf("%w: reporter_id is required", domain.ErrValidationFailed)
	}
	if req.OrganizerCode == "" {
		return fmt.Errorf("%w: organizer_code is required", domain.ErrValidationFailed)
	}
	if req.ReceiverCode == "" {
		return fmt.Errorf("%w: receiver_code is required", domain.ErrValidationFailed)
	}
	if !req.Priority.Valid() {
		return fmt.Errorf("%w: invalid priority %q", domain.ErrValidationFailed, req.Priority)
	}
	if len(req.Steps) == 0 {
		return fmt.Errorf("%w: at least one step is required", domain.ErrValidationFailed)
	}
	if req.IsRerecovery && req.OriginalCohortID == "" {
		return fmt.Errorf("%w: rerecovery requires original_cohort_id", domain.ErrValidationFailed)
	}
	return nil
}

func (s *IngestService) RecoverSeenCohorts(ctx context.Context) error {
	cohorts, err := s.cohortRepo.ListByStatus(ctx, domain.CohortStatusReceived)
	if err != nil {
		return fmt.Errorf("recover seen cohorts: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, b := range cohorts {
		key := fmt.Sprintf("%s-%d", b.OrganizerCode, b.TrainingSeq)
		s.seenCohorts[key] = true
	}
	return nil
}
