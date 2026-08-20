package service

import (
	"context"
	"fmt"
	"sort"
	"time"

	"skillflow/internal/domain"
	"skillflow/internal/logging"
)

type RescheduleService struct {
	cohortRepo        CohortRepository
	qualificationRepo QualificationRepository
	callbackSvc       *CallbackService
	idGen             *IDGen
	clock             domain.Clock
	logger            *logging.Logger
	watermark         time.Time
}

func NewRescheduleService(
	cohortRepo CohortRepository,
	qualificationRepo QualificationRepository,
	callbackSvc *CallbackService,
	idGen *IDGen,
	clock domain.Clock,
	logger *logging.Logger,
) *RescheduleService {
	return &RescheduleService{
		cohortRepo:        cohortRepo,
		qualificationRepo: qualificationRepo,
		callbackSvc:       callbackSvc,
		idGen:             idGen,
		clock:             clock,
		logger:            logger,
	}
}

type RescheduleResult struct {
	EnteredCount int
	LateCount    int
	SkippedCount int
	EntryOrder   []string
}

func (s *RescheduleService) RescheduleAndEnter(ctx context.Context) (*RescheduleResult, error) {
	pending, err := s.cohortRepo.ListPendingReschedule(ctx)
	if err != nil {
		return nil, fmt.Errorf("list pending reschedule: %w", err)
	}
	if len(pending) == 0 {
		return &RescheduleResult{}, nil
	}
	sort.Slice(pending, func(i, j int) bool {
		if pending[i].TrainingSeq == pending[j].TrainingSeq {
			return pending[i].ArrivalTime.Before(pending[j].ArrivalTime)
		}
		return pending[i].TrainingSeq < pending[j].TrainingSeq
	})
	now := s.clock.Now()
	result := &RescheduleResult{}
	for _, cohort := range pending {
		isLate := s.watermark.After(cohort.EventTime) && !s.watermark.IsZero()
		existingEntries, _ := s.qualificationRepo.GetByCohort(ctx, cohort.ID)
		if len(existingEntries) > 0 {
			result.SkippedCount++
			continue
		}
		entries, err := s.createEntryFromCohort(ctx, cohort, now)
		if err != nil {
			s.logger.Error().Str("cohort_id", cohort.ID).Err(err).
				Msg("failed to create qualification entry")
			continue
		}
		for _, entry := range entries {
			if err := s.qualificationRepo.Insert(ctx, entry); err != nil {
				s.logger.Error().Str("cohort_id", cohort.ID).Err(err).
					Msg("failed to insert qualification entry")
				continue
			}
			result.EnteredCount++
			result.EntryOrder = append(result.EntryOrder, entry.ID)
		}
		if isLate {
			result.LateCount++
		}
		if s.watermark.IsZero() || cohort.EventTime.After(s.watermark) {
			s.watermark = cohort.EventTime
		}
		if err := s.cohortRepo.UpdateStatus(ctx, cohort.ID, domain.CohortStatusEntered, now); err != nil {
			s.logger.Error().Str("cohort_id", cohort.ID).Err(err).
				Msg("failed to update cohort to entered")
		}
		if s.callbackSvc != nil {
			if err := s.callbackSvc.NotifyCohortEntered(ctx, cohort); err != nil {
				s.logger.Error().Str("cohort_id", cohort.ID).Err(err).
					Msg("callback notification failed")
			}
		}
	}
	return result, nil
}

func (s *RescheduleService) createEntryFromCohort(ctx context.Context, cohort domain.Cohort, now time.Time) ([]*domain.QualificationEntry, error) {
	maxSeq, err := s.qualificationRepo.MaxEntrySeq(ctx)
	if err != nil {
		return nil, fmt.Errorf("get max entry seq: %w", err)
	}
	_ = maxSeq
	serials := fmt.Sprintf("cohort:%s:training_seq:%d", cohort.ID, cohort.TrainingSeq)
	entry := domain.NewQualificationEntry(
		s.idGen.QualificationID(),
		cohort.ID,
		cohort.TrainingSeq,
		serials,
		domain.ValidationResultPassed,
		cohort.ReporterID,
		now,
	)
	return []*domain.QualificationEntry{entry}, nil
}

func (s *RescheduleService) SetWatermark(t time.Time) {
	s.watermark = t
}

func (s *RescheduleService) GetWatermark() time.Time {
	return s.watermark
}
