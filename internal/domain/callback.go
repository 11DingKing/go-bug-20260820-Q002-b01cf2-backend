package domain

import (
	"fmt"
	"time"
)

type CallbackTargetType string

const (
	CallbackTargetSupplyFactory    CallbackTargetType = "supply_factory"
	CallbackTargetAssemblyReceiver CallbackTargetType = "assembly_receiver"
)

type CallbackStatus string

const (
	CallbackStatusPending      CallbackStatus = "pending"
	CallbackStatusSent         CallbackStatus = "sent"
	CallbackStatusAcknowledged CallbackStatus = "acknowledged"
	CallbackStatusFailed       CallbackStatus = "failed"
	CallbackStatusDeduped      CallbackStatus = "deduped"
	CallbackStatusBuried       CallbackStatus = "buried"
)

var callbackTransitions = map[CallbackStatus][]CallbackStatus{
	CallbackStatusPending:      {CallbackStatusSent, CallbackStatusFailed, CallbackStatusDeduped, CallbackStatusBuried},
	CallbackStatusSent:         {CallbackStatusAcknowledged, CallbackStatusFailed},
	CallbackStatusAcknowledged: {},
	CallbackStatusFailed:       {CallbackStatusPending, CallbackStatusBuried, CallbackStatusFailed},
	CallbackStatusBuried:       {CallbackStatusPending},
	CallbackStatusDeduped:      {},
}

func CanTransitionCallback(from, to CallbackStatus) bool {
	allowed, ok := callbackTransitions[from]
	if !ok {
		return false
	}
	for _, c := range allowed {
		if c == to {
			return true
		}
	}
	return false
}

type CallbackReceipt struct {
	ID          string
	CohortID    string
	TargetType  CallbackTargetType
	TargetAddr  string
	Status      CallbackStatus
	Attempts    int
	NextRetryAt *time.Time
	LastError   string
	Signature   string
	Payload     string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (c *CallbackReceipt) MarkSent(now time.Time) error {
	if !CanTransitionCallback(c.Status, CallbackStatusSent) {
		return &TransitionError{Entity: "callback", From: string(c.Status), To: string(CallbackStatusSent)}
	}
	c.Status = CallbackStatusSent
	c.Attempts++
	c.NextRetryAt = nil
	c.UpdatedAt = now
	return nil
}

func (c *CallbackReceipt) MarkAcknowledged(now time.Time) error {
	if !CanTransitionCallback(c.Status, CallbackStatusAcknowledged) {
		return &TransitionError{Entity: "callback", From: string(c.Status), To: string(CallbackStatusAcknowledged)}
	}
	c.Status = CallbackStatusAcknowledged
	c.UpdatedAt = now
	return nil
}

func (c *CallbackReceipt) MarkFailed(errMsg string, nextRetry *time.Time, now time.Time) error {
	if !CanTransitionCallback(c.Status, CallbackStatusFailed) {
		return &TransitionError{Entity: "callback", From: string(c.Status), To: string(CallbackStatusFailed)}
	}
	c.Status = CallbackStatusFailed
	c.Attempts++
	c.LastError = errMsg
	c.NextRetryAt = nextRetry
	c.UpdatedAt = now
	return nil
}

func (c *CallbackReceipt) MarkDeduped(now time.Time) error {
	if !CanTransitionCallback(c.Status, CallbackStatusDeduped) {
		return &TransitionError{Entity: "callback", From: string(c.Status), To: string(CallbackStatusDeduped)}
	}
	c.Status = CallbackStatusDeduped
	c.UpdatedAt = now
	return nil
}

func (c *CallbackReceipt) Bury(now time.Time) error {
	if !CanTransitionCallback(c.Status, CallbackStatusBuried) {
		return &TransitionError{Entity: "callback", From: string(c.Status), To: string(CallbackStatusBuried)}
	}
	c.Status = CallbackStatusBuried
	c.NextRetryAt = nil
	c.UpdatedAt = now
	return nil
}

func (c *CallbackReceipt) Repending(now time.Time) error {
	if c.Status == CallbackStatusPending {
		c.NextRetryAt = nil
		c.UpdatedAt = now
		return nil
	}
	if !CanTransitionCallback(c.Status, CallbackStatusPending) {
		return &TransitionError{Entity: "callback", From: string(c.Status), To: string(CallbackStatusPending)}
	}
	c.Status = CallbackStatusPending
	c.NextRetryAt = nil
	c.UpdatedAt = now
	return nil
}

func (c *CallbackReceipt) IsTerminal() bool {
	return c.Status == CallbackStatusAcknowledged || c.Status == CallbackStatusDeduped || c.Status == CallbackStatusBuried
}

func (c *CallbackReceipt) Validate() error {
	if c.ID == "" {
		return fmt.Errorf("%w: callback id is empty", ErrValidationFailed)
	}
	if c.CohortID == "" {
		return fmt.Errorf("%w: cohort id is empty", ErrValidationFailed)
	}
	if c.TargetAddr == "" {
		return fmt.Errorf("%w: target addr is empty", ErrValidationFailed)
	}
	return nil
}

func NewCallbackReceipt(id, cohortID string, targetType CallbackTargetType, targetAddr, payload, signature string, now time.Time) *CallbackReceipt {
	return &CallbackReceipt{
		ID:         id,
		CohortID:   cohortID,
		TargetType: targetType,
		TargetAddr: targetAddr,
		Status:     CallbackStatusPending,
		Payload:    payload,
		Signature:  signature,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
}
