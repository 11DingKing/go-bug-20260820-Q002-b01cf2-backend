package service

import (
	"context"
	"fmt"

	"skillflow/internal/domain"
)

type StatsService struct {
	cohortRepo        CohortRepository
	operationRepo     OperationRepository
	qualificationRepo QualificationRepository
	capacitySvc       *CapacityService
	failureRepo       FailureRepository
}

func NewStatsService(
	cohortRepo CohortRepository,
	operationRepo OperationRepository,
	qualificationRepo QualificationRepository,
	capacitySvc *CapacityService,
	failureRepo FailureRepository,
) *StatsService {
	return &StatsService{
		cohortRepo:        cohortRepo,
		operationRepo:     operationRepo,
		qualificationRepo: qualificationRepo,
		capacitySvc:       capacitySvc,
		failureRepo:       failureRepo,
	}
}

type Stats struct {
	CohortCounts       map[domain.CohortStatus]int    `json:"cohort_counts"`
	OperationCounts    map[domain.OperationStatus]int `json:"operation_counts"`
	QualificationCount int                            `json:"qualification_count"`
	CapacityUsage      *domain.CapacityUsage          `json:"capacity_usage"`
	FailureCount       int                            `json:"failure_count"`
}

func (s *StatsService) GetStats(ctx context.Context) (*Stats, error) {
	stats := &Stats{
		CohortCounts:    make(map[domain.CohortStatus]int),
		OperationCounts: make(map[domain.OperationStatus]int),
	}
	statuses := []domain.CohortStatus{
		domain.CohortStatusReceived,
		domain.CohortStatusQueued,
		domain.CohortStatusAssigned,
		domain.CohortStatusProcessing,
		domain.CohortStatusVerified,
		domain.CohortStatusEntered,
		domain.CohortStatusIsolated,
		domain.CohortStatusRejected,
	}
	for _, status := range statuses {
		count, err := s.cohortRepo.CountByStatus(ctx, status)
		if err != nil {
			return nil, fmt.Errorf("count cohorts by status: %w", err)
		}
		if count > 0 {
			stats.CohortCounts[status] = count
		}
	}
	operationStatuses := []domain.OperationStatus{
		domain.OperationStatusPending,
		domain.OperationStatusClaimed,
		domain.OperationStatusCompleted,
		domain.OperationStatusTimeoutReclaimed,
		domain.OperationStatusFailed,
	}
	for _, status := range operationStatuses {
		count, err := s.operationRepo.CountByStatus(ctx, status)
		if err != nil {
			return nil, fmt.Errorf("count operations by status: %w", err)
		}
		if count > 0 {
			stats.OperationCounts[status] = count
		}
	}
	qualificationCount, err := s.qualificationRepo.Count(ctx)
	if err != nil {
		return nil, fmt.Errorf("count qualification: %w", err)
	}
	stats.QualificationCount = qualificationCount
	usage, err := s.capacitySvc.GetUsage(ctx)
	if err != nil {
		return nil, fmt.Errorf("get capacity usage: %w", err)
	}
	stats.CapacityUsage = usage
	failures, _, err := s.failureRepo.List(ctx, domain.FailureStatusDeadLetter, 1, 1)
	if err != nil {
		return nil, fmt.Errorf("list failures: %w", err)
	}
	if len(failures) > 0 {
		_, total, _ := s.failureRepo.List(ctx, domain.FailureStatusDeadLetter, 1, 1)
		stats.FailureCount = total
	}
	return stats, nil
}
