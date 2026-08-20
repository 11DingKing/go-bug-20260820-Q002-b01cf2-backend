package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"skillflow/internal/domain"
	"skillflow/internal/retry"
)

type CallbackService struct {
	repo           CallbackRepository
	idGen          *IDGen
	clock          domain.Clock
	secret         string
	maxRetries     int
	initialBackoff time.Duration
	maxBackoff     time.Duration
	sender         CallbackSender
	retryPolicy    *retry.Policy
	burier         DeadLetterBurier
}

// DeadLetterBurier records a permanent failure (dead letter) when an entity
// exhausts its retries. The callback service calls it from
// handleMaxRetriesExceeded so exhausted callbacks leave a queryable, manually
// re-sendable record.
type DeadLetterBurier interface {
	Bury(ctx context.Context, entityType, entityID, lastError string, attempts int) error
}

// WithRetryPolicy injects a retry policy (with jitter) used to compute the next
// backoff. When unset, the service falls back to plain exponential backoff.
func (s *CallbackService) WithRetryPolicy(p *retry.Policy) *CallbackService {
	s.retryPolicy = p
	return s
}

// WithDeadLetter injects a dead-letter burier so exhausted callbacks are
// recorded as permanent failures instead of silently looping.
func (s *CallbackService) WithDeadLetter(b DeadLetterBurier) *CallbackService {
	s.burier = b
	return s
}

type CallbackSender interface {
	Send(ctx context.Context, targetAddr string, payload []byte, signature string) error
}

type NoopCallbackSender struct{}

func (NoopCallbackSender) Send(ctx context.Context, targetAddr string, payload []byte, signature string) error {
	return nil
}

func NewCallbackService(
	repo CallbackRepository,
	idGen *IDGen,
	clock domain.Clock,
	secret string,
	maxRetries int,
	initialBackoff time.Duration,
	maxBackoff time.Duration,
	sender CallbackSender,
) *CallbackService {
	if sender == nil {
		sender = NoopCallbackSender{}
	}
	return &CallbackService{
		repo:           repo,
		idGen:          idGen,
		clock:          clock,
		secret:         secret,
		maxRetries:     maxRetries,
		initialBackoff: initialBackoff,
		maxBackoff:     maxBackoff,
		sender:         sender,
	}
}

func (s *CallbackService) NotifyCohortEntered(ctx context.Context, cohort domain.Cohort) error {
	payload, _ := json.Marshal(map[string]any{
		"cohort_id":      cohort.ID,
		"organizer_code": cohort.OrganizerCode,
		"receiver_code":  cohort.ReceiverCode,
		"training_seq":   cohort.TrainingSeq,
		"event_time":     cohort.EventTime,
		"entered_at":     s.clock.Now(),
	})
	for _, targetType := range []domain.CallbackTargetType{
		domain.CallbackTargetSupplyFactory,
		domain.CallbackTargetAssemblyReceiver,
	} {
		exists, err := s.repo.ExistsForCohort(ctx, cohort.ID, targetType)
		if err != nil {
			return fmt.Errorf("check callback exists: %w", err)
		}
		if exists {
			continue
		}
		targetAddr := s.targetAddr(cohort, targetType)
		signature := s.sign(payload)
		receipt := domain.NewCallbackReceipt(
			s.idGen.CallbackID(),
			cohort.ID,
			targetType,
			targetAddr,
			string(payload),
			signature,
			s.clock.Now(),
		)
		if err := s.repo.Insert(ctx, receipt); err != nil {
			return fmt.Errorf("callback insert: %w", err)
		}
	}
	return nil
}

func (s *CallbackService) DispatchPending(ctx context.Context) (int, int, error) {
	now := s.clock.Now()
	pending, err := s.repo.ListPendingRetry(ctx, now)
	if err != nil {
		return 0, 0, fmt.Errorf("list pending callbacks: %w", err)
	}
	sent := 0
	failed := 0
	for _, receipt := range pending {
		if receipt.Attempts >= s.maxRetries {
			if err := s.handleMaxRetriesExceeded(ctx, &receipt); err != nil {
				continue
			}
			failed++
			continue
		}
		err := s.sender.Send(ctx, receipt.TargetAddr, []byte(receipt.Payload), receipt.Signature)
		if err == nil {
			_ = receipt.MarkSent(s.clock.Now())
			_ = s.repo.Update(ctx, &receipt)
			sent++
		} else {
			nextRetry := s.calculateNextRetry(receipt.Attempts)
			_ = receipt.MarkFailed(err.Error(), &nextRetry, s.clock.Now())
			_ = s.repo.Update(ctx, &receipt)
			failed++
		}
	}
	return sent, failed, nil
}

func (s *CallbackService) handleMaxRetriesExceeded(ctx context.Context, receipt *domain.CallbackReceipt) error {
	now := s.clock.Now()
	if s.burier != nil {
		if err := s.burier.Bury(ctx, "callback", receipt.ID, "max retries exceeded", receipt.Attempts); err != nil {
			return fmt.Errorf("bury dead letter for callback %s: %w", receipt.ID, err)
		}
	}
	if err := receipt.Bury(now); err != nil {
		return fmt.Errorf("callback bury transition: %w", err)
	}
	return s.repo.Update(ctx, receipt)
}

func (s *CallbackService) calculateNextRetry(attempts int) time.Time {
	if s.retryPolicy != nil {
		return s.clock.Now().Add(s.retryPolicy.NextBackoff(attempts))
	}
	backoff := s.initialBackoff
	for i := 0; i < attempts; i++ {
		backoff *= 2
		if backoff > s.maxBackoff {
			backoff = s.maxBackoff
		}
	}
	return s.clock.Now().Add(backoff)
}

func (s *CallbackService) sign(payload []byte) string {
	mac := hmac.New(sha256.New, []byte(s.secret))
	mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *CallbackService) targetAddr(cohort domain.Cohort, targetType domain.CallbackTargetType) string {
	switch targetType {
	case domain.CallbackTargetSupplyFactory:
		return fmt.Sprintf("organizer://%s/callback", cohort.OrganizerCode)
	case domain.CallbackTargetAssemblyReceiver:
		return fmt.Sprintf("receiver://%s/callback", cohort.ReceiverCode)
	default:
		return ""
	}
}

func (s *CallbackService) List(ctx context.Context, status domain.CallbackStatus, page, pageSize int) ([]domain.CallbackReceipt, int, error) {
	return s.repo.List(ctx, status, page, pageSize)
}

func (s *CallbackService) Get(ctx context.Context, id string) (*domain.CallbackReceipt, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *CallbackService) Retry(ctx context.Context, id string) (*domain.CallbackReceipt, error) {
	receipt, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("callback get: %w", err)
	}
	now := s.clock.Now()
	if err := receipt.Repending(now); err != nil {
		return nil, fmt.Errorf("callback repending: %w", err)
	}
	if err := s.repo.Update(ctx, receipt); err != nil {
		return nil, fmt.Errorf("callback update: %w", err)
	}
	return receipt, nil
}
