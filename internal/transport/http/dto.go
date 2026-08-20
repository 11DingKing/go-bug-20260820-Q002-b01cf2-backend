package http

import (
	"encoding/json"
	"time"

	"skillflow/internal/domain"
)

type ErrorResponse struct {
	Error  string `json:"error"`
	Code   string `json:"code"`
	Detail string `json:"detail,omitempty"`
}

type PaginatedResponse struct {
	Data       any `json:"data"`
	Page       int `json:"page"`
	PageSize   int `json:"page_size"`
	Total      int `json:"total"`
	TotalPages int `json:"total_pages"`
}

type SubmitTrainingRequest struct {
	ReporterID       string      `json:"reporter_id"`
	OrganizerCode    string      `json:"organizer_code"`
	ReceiverCode     string      `json:"receiver_code"`
	Priority         string      `json:"priority"`
	TrainingSeq      int         `json:"training_seq"`
	EventTime        string      `json:"event_time"`
	Steps            []StepInput `json:"steps"`
	IsRerecovery     bool        `json:"is_rerecovery"`
	OriginalCohortID string      `json:"original_cohort_id"`
}

type StepInput struct {
	Type    string          `json:"type"`
	Format  string          `json:"format"`
	Content json.RawMessage `json:"content"`
}

type SubmitTrainingResponse struct {
	CohortID  string   `json:"cohort_id"`
	StepIDs   []string `json:"step_ids"`
	Status    string   `json:"status"`
	ShardRefs []string `json:"shard_refs"`
}

type CohortResponse struct {
	ID            string `json:"id"`
	ReporterID    string `json:"reporter_id"`
	OrganizerCode string `json:"organizer_code"`
	ReceiverCode  string `json:"receiver_code"`
	TrainingSeq   int    `json:"training_seq"`
	ArrivalSeq    int    `json:"arrival_seq"`
	EventTime     string `json:"event_time"`
	ArrivalTime   string `json:"arrival_time"`
	Priority      string `json:"priority"`
	Status        string `json:"status"`
	StepCount     int    `json:"step_count"`
	IsRerecovery  bool   `json:"is_rerecovery"`
	DataVersion   int    `json:"data_version"`
}

type OperationResponse struct {
	ID           string  `json:"id"`
	CohortID     string  `json:"cohort_id"`
	Assignee     string  `json:"assignee"`
	Status       string  `json:"status"`
	AttemptCount int     `json:"attempt_count"`
	ClaimedAt    *string `json:"claimed_at,omitempty"`
	CompletedAt  *string `json:"completed_at,omitempty"`
	LeaseExpiry  *string `json:"lease_expiry,omitempty"`
	Result       string  `json:"result,omitempty"`
	Error        string  `json:"error,omitempty"`
	CreatedAt    string  `json:"created_at"`
}

type ClaimOperationRequest struct {
	Assignee string `json:"assignee"`
}

type CompleteOperationRequest struct {
	Result string `json:"result"`
}

type QualificationEntryResponse struct {
	ID               string `json:"id"`
	CohortID         string `json:"cohort_id"`
	EntrySeq         int    `json:"entry_seq"`
	SerialNumbers    string `json:"serial_numbers"`
	ValidationResult string `json:"validation_result"`
	EnteredBy        string `json:"entered_by"`
	EnteredAt        string `json:"entered_at"`
	DataVersion      int    `json:"data_version"`
}

type IncidentResponse struct {
	ID         string `json:"id"`
	CohortID   string `json:"cohort_id"`
	StepID     string `json:"step_id,omitempty"`
	Reason     string `json:"reason"`
	Detail     string `json:"detail,omitempty"`
	Status     string `json:"status"`
	RetryCount int    `json:"retry_count"`
	CreatedAt  string `json:"created_at"`
}

type CallbackResponse struct {
	ID         string  `json:"id"`
	CohortID   string  `json:"cohort_id"`
	TargetType string  `json:"target_type"`
	TargetAddr string  `json:"target_addr"`
	Status     string  `json:"status"`
	Attempts   int     `json:"attempts"`
	NextRetry  *string `json:"next_retry_at,omitempty"`
	LastError  string  `json:"last_error,omitempty"`
}

type AuditResponse struct {
	ID         string `json:"id"`
	Actor      string `json:"actor"`
	Action     string `json:"action"`
	EntityType string `json:"entity_type"`
	EntityID   string `json:"entity_id"`
	Details    string `json:"details,omitempty"`
	OccurredAt string `json:"occurred_at"`
}

type FailureResponse struct {
	ID         string `json:"id"`
	EntityType string `json:"entity_type"`
	EntityID   string `json:"entity_id"`
	LastError  string `json:"last_error"`
	Attempts   int    `json:"attempts"`
	Status     string `json:"status"`
	FailedAt   string `json:"failed_at"`
}

type CapacityResponse struct {
	DateKey string `json:"date_key"`
	Used    int    `json:"used"`
	Limit   int    `json:"limit"`
	Queued  int    `json:"queued"`
}

type StatsResponse struct {
	CohortCounts       map[string]int    `json:"cohort_counts"`
	OperationCounts    map[string]int    `json:"operation_counts"`
	QualificationCount int               `json:"qualification_count"`
	CapacityUsage      *CapacityResponse `json:"capacity_usage"`
	FailureCount       int               `json:"failure_count"`
}

type RerecoveryRequest struct {
	OriginalIncidentID string `json:"original_incident_id"`
}

func cohortToResponse(b *domain.Cohort) CohortResponse {
	return CohortResponse{
		ID:            b.ID,
		ReporterID:    b.ReporterID,
		OrganizerCode: b.OrganizerCode,
		ReceiverCode:  b.ReceiverCode,
		TrainingSeq:   b.TrainingSeq,
		ArrivalSeq:    b.ArrivalSeq,
		EventTime:     b.EventTime.Format(time.RFC3339Nano),
		ArrivalTime:   b.ArrivalTime.Format(time.RFC3339Nano),
		Priority:      string(b.Priority),
		Status:        string(b.Status),
		StepCount:     b.StepCount,
		IsRerecovery:  b.IsRerecovery,
		DataVersion:   b.DataVersion,
	}
}

func operationToResponse(t *domain.ExecutionOperation) OperationResponse {
	resp := OperationResponse{
		ID:           t.ID,
		CohortID:     t.CohortID,
		Assignee:     t.Assignee,
		Status:       string(t.Status),
		AttemptCount: t.AttemptCount,
		Result:       t.Result,
		Error:        t.Error,
		CreatedAt:    t.CreatedAt.Format(time.RFC3339Nano),
	}
	if t.ClaimedAt != nil {
		s := t.ClaimedAt.Format(time.RFC3339Nano)
		resp.ClaimedAt = &s
	}
	if t.CompletedAt != nil {
		s := t.CompletedAt.Format(time.RFC3339Nano)
		resp.CompletedAt = &s
	}
	if t.LeaseExpiry != nil {
		s := t.LeaseExpiry.Format(time.RFC3339Nano)
		resp.LeaseExpiry = &s
	}
	return resp
}

func qualificationToResponse(e *domain.QualificationEntry) QualificationEntryResponse {
	return QualificationEntryResponse{
		ID:               e.ID,
		CohortID:         e.CohortID,
		EntrySeq:         e.EntrySeq,
		SerialNumbers:    e.SerialNumbers,
		ValidationResult: string(e.ValidationResult),
		EnteredBy:        e.EnteredBy,
		EnteredAt:        e.EnteredAt.Format(time.RFC3339Nano),
		DataVersion:      e.DataVersion,
	}
}

func incidentToResponse(q *domain.IsolatedPart) IncidentResponse {
	return IncidentResponse{
		ID:         q.ID,
		CohortID:   q.CohortID,
		StepID:     q.StepID,
		Reason:     string(q.Reason),
		Detail:     q.Detail,
		Status:     string(q.Status),
		RetryCount: q.RetryCount,
		CreatedAt:  q.CreatedAt.Format(time.RFC3339Nano),
	}
}

func callbackToResponse(c *domain.CallbackReceipt) CallbackResponse {
	resp := CallbackResponse{
		ID:         c.ID,
		CohortID:   c.CohortID,
		TargetType: string(c.TargetType),
		TargetAddr: c.TargetAddr,
		Status:     string(c.Status),
		Attempts:   c.Attempts,
		LastError:  c.LastError,
	}
	if c.NextRetryAt != nil {
		s := c.NextRetryAt.Format(time.RFC3339Nano)
		resp.NextRetry = &s
	}
	return resp
}

func auditToResponse(r *domain.AuditRecord) AuditResponse {
	return AuditResponse{
		ID:         r.ID,
		Actor:      r.Actor,
		Action:     string(r.Action),
		EntityType: r.EntityType,
		EntityID:   r.EntityID,
		Details:    r.Details,
		OccurredAt: r.OccurredAt.Format(time.RFC3339Nano),
	}
}

func failureToResponse(f *domain.PermanentFailure) FailureResponse {
	return FailureResponse{
		ID:         f.ID,
		EntityType: f.EntityType,
		EntityID:   f.EntityID,
		LastError:  f.LastError,
		Attempts:   f.Attempts,
		Status:     string(f.Status),
		FailedAt:   f.FailedAt.Format(time.RFC3339Nano),
	}
}

func capacityToResponse(q *domain.CapacityUsage) CapacityResponse {
	return CapacityResponse{
		DateKey: q.DateKey,
		Used:    q.Used,
		Limit:   q.Limit,
		Queued:  q.Queued,
	}
}
