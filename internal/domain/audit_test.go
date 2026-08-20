package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestAuditQueryNormalize(t *testing.T) {
	q := AuditQuery{PageSize: 0, Cursor: -1}
	q.Normalize()
	assert.Equal(t, 50, q.PageSize)
	assert.Equal(t, 0, q.Cursor)
}

func TestAuditQueryNormalizeCapsPageSize(t *testing.T) {
	q := AuditQuery{PageSize: 5000}
	q.Normalize()
	assert.Equal(t, 50, q.PageSize)
}

func TestAuditRecordValidate(t *testing.T) {
	now := time.Now()
	r := NewAuditRecord("a1", "user1", AuditActionCohortSubmitted, "cohort", "b1", "test", now)
	assert.NoError(t, r.Validate())
	r2 := &AuditRecord{}
	assert.Error(t, r2.Validate())
}
