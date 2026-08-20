package resource

import (
	"context"

	"skillflow/internal/audit"
	"skillflow/internal/domain"
)

type AuditAdapter struct{ service *audit.Service }

func NewAuditAdapter(service *audit.Service) *AuditAdapter { return &AuditAdapter{service: service} }

func (a *AuditAdapter) RecordResourceAction(ctx context.Context, actor Actor, action, entityType, entityID, details string) error {
	return a.service.Record(ctx, actor.ID, domain.AuditAction(action), entityType, entityID, "organization="+actor.Organization+";"+details)
}
