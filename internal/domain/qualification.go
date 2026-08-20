package domain

import (
	"fmt"
	"time"
)

type ValidationResult string

const (
	ValidationResultPassed  ValidationResult = "passed"
	ValidationResultFailed  ValidationResult = "failed"
	ValidationResultPartial ValidationResult = "partial"
)

type QualificationEntry struct {
	ID               string
	CohortID         string
	EntrySeq         int
	SerialNumbers    string
	ValidationResult ValidationResult
	EnteredBy        string
	EnteredAt        time.Time
	DataVersion      int
}

func (e *QualificationEntry) Validate() error {
	if e.ID == "" {
		return fmt.Errorf("%w: qualification entry id is empty", ErrValidationFailed)
	}
	if e.CohortID == "" {
		return fmt.Errorf("%w: cohort id is empty", ErrValidationFailed)
	}
	if e.EntrySeq <= 0 {
		return fmt.Errorf("%w: entry seq must be positive", ErrValidationFailed)
	}
	if e.SerialNumbers == "" {
		return fmt.Errorf("%w: serial numbers are empty", ErrValidationFailed)
	}
	return nil
}

type QualificationEntryBySeq []QualificationEntry

func (s QualificationEntryBySeq) Len() int           { return len(s) }
func (s QualificationEntryBySeq) Less(i, j int) bool { return s[i].EntrySeq < s[j].EntrySeq }
func (s QualificationEntryBySeq) Swap(i, j int)      { s[i], s[j] = s[j], s[i] }

func NewQualificationEntry(id, cohortID string, entrySeq int, serialNumbers string, result ValidationResult, enteredBy string, enteredAt time.Time) *QualificationEntry {
	return &QualificationEntry{
		ID:               id,
		CohortID:         cohortID,
		EntrySeq:         entrySeq,
		SerialNumbers:    serialNumbers,
		ValidationResult: result,
		EnteredBy:        enteredBy,
		EnteredAt:        enteredAt,
		DataVersion:      1,
	}
}
