package http

import (
	"context"
	"net/http"

	"skillflow/internal/domain"
	"skillflow/internal/logging"
	"skillflow/internal/resource"
	"skillflow/internal/service"
	"skillflow/internal/store/shard"
	"skillflow/internal/store/sqlite"
)

type Dependencies struct {
	IngestSvc        *service.IngestService
	ScheduleSvc      *service.ScheduleService
	ExecuteSvc       *service.ExecuteService
	RescheduleSvc    *service.RescheduleService
	CapacitySvc      *service.CapacityService
	CallbackSvc      *service.CallbackService
	QualificationSvc *service.QualificationService
	IncidentSvc      *service.IncidentService
	FailureSvc       *service.FailureService
	DeadLetterSvc    DeadLetterSvcInterface
	StatsSvc         *service.StatsService
	ResumeSvc        *service.ResumeService
	ShardRecovery    *shard.Recovery
	CohortRepo       service.CohortRepository
	DB               *sqlite.DB
	Logger           *logging.Logger
	DataDir          string
	ShardDir         string
	ReadyChecker     ReadyChecker
	AuditSvc         AuditSvcInterface
	ResourceSvc      *resource.Service
}

type AuditSvcInterface interface {
	Record(ctx context.Context, actor string, action domain.AuditAction, entityType, entityID, details string) error
	Query(ctx context.Context, query domain.AuditQuery) ([]domain.AuditRecord, int, error)
	Get(ctx context.Context, id string) (*domain.AuditRecord, error)
}

type ReadyChecker interface {
	Ready(ctx context.Context) error
}

// DeadLetterSvcInterface exposes the dead-letter lifecycle operations the HTTP
// layer needs: query and manual requeue. The transport layer never touches SQL
// or storage directly.
type DeadLetterSvcInterface interface {
	List(ctx context.Context, status domain.FailureStatus, page, pageSize int) ([]domain.PermanentFailure, int, error)
	Get(ctx context.Context, id string) (*domain.PermanentFailure, error)
	Requeue(ctx context.Context, id string) (*domain.PermanentFailure, error)
}

func NewDependencies() *Dependencies {
	return &Dependencies{}
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = encodeJSON(w, data)
}

func encodeJSON(w http.ResponseWriter, data any) error {
	enc := jsonNewEncoder(w)
	return enc.Encode(data)
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, ErrorResponse{
		Error: msg,
		Code:  code,
	})
}

func parsePage(r *http.Request) (int, int) {
	page := 1
	pageSize := 50
	q := r.URL.Query()
	if v := q.Get("page"); v != "" {
		if n, err := parseIntSafe(v); err == nil && n > 0 {
			page = n
		}
	}
	if v := q.Get("page_size"); v != "" {
		if n, err := parseIntSafe(v); err == nil && n > 0 && n <= 500 {
			pageSize = n
		}
	}
	return page, pageSize
}

func paginate(data any, page, pageSize, total int) PaginatedResponse {
	totalPages := 0
	if pageSize > 0 {
		totalPages = (total + pageSize - 1) / pageSize
	}
	return PaginatedResponse{
		Data:       data,
		Page:       page,
		PageSize:   pageSize,
		Total:      total,
		TotalPages: totalPages,
	}
}
