package domain

import (
	"errors"
	"fmt"
)

var (
	ErrCohortNotFound           = errors.New("cohort not found")
	ErrCohortAlreadyExists      = errors.New("cohort already exists")
	ErrInvalidTransition        = errors.New("invalid status transition")
	ErrOperationNotFound        = errors.New("operation not found")
	ErrOperationAlreadyClaimed  = errors.New("operation already claimed")
	ErrLeaseExpired             = errors.New("operation lease expired")
	ErrCapacityExceeded         = errors.New("daily capacity exceeded")
	ErrQueueFull                = errors.New("backpressure queue is full")
	ErrStepMalformed            = errors.New("step malformed")
	ErrValidationFailed         = errors.New("validation failed")
	ErrIncidentActive           = errors.New("part is in incident")
	ErrDuplicateCallback        = errors.New("duplicate callback notification")
	ErrPermanentFailure         = errors.New("permanent failure recorded")
	ErrShardCorrupted           = errors.New("shard corrupted")
	ErrQualificationEntryExists = errors.New("qualification entry already exists")
	ErrRerecoveryBlocked        = errors.New("rerecovery blocked: original record must remain")
	ErrNotReady                 = errors.New("dependency not ready")
	ErrPageOutOfRange           = errors.New("page out of range")
	ErrTransitionReject         = ErrInvalidTransition
)

type TransitionError struct {
	Entity string
	From   string
	To     string
	Err    error
}

func (e *TransitionError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %s -> %s: %v", e.Entity, e.From, e.To, e.Err)
	}
	return fmt.Sprintf("%s: %s -> %s", e.Entity, e.From, e.To)
}

func (e *TransitionError) Unwrap() error {
	if e.Err != nil {
		return e.Err
	}
	return ErrInvalidTransition
}

type ValidationError struct {
	Field   string
	Message string
	Wrapped error
}

func (e *ValidationError) Error() string {
	if e.Wrapped != nil {
		return fmt.Sprintf("validation error [%s]: %s: %v", e.Field, e.Message, e.Wrapped)
	}
	return fmt.Sprintf("validation error [%s]: %s", e.Field, e.Message)
}

func (e *ValidationError) Unwrap() error { return e.Wrapped }

func WrapValidation(field, msg string, err error) error {
	return &ValidationError{
		Field:   field,
		Message: msg,
		Wrapped: fmt.Errorf("%w: %s", ErrValidationFailed, msg),
	}
}
