package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCohortStatusTransitionValid(t *testing.T) {
	cases := []struct {
		from, to CohortStatus
		valid    bool
	}{
		{CohortStatusReceived, CohortStatusQueued, true},
		{CohortStatusQueued, CohortStatusAssigned, true},
		{CohortStatusAssigned, CohortStatusProcessing, true},
		{CohortStatusProcessing, CohortStatusVerified, true},
		{CohortStatusVerified, CohortStatusEntered, true},
		{CohortStatusIsolated, CohortStatusReceived, true},
		{CohortStatusReceived, CohortStatusAssigned, false},
		{CohortStatusQueued, CohortStatusProcessing, false},
		{CohortStatusAssigned, CohortStatusEntered, false},
		{CohortStatusEntered, CohortStatusReceived, false},
		{CohortStatusEntered, CohortStatusQueued, false},
		{CohortStatusRejected, CohortStatusQueued, false},
	}
	for _, tc := range cases {
		got := CanTransition(tc.from, tc.to)
		assert.Equal(t, tc.valid, got, "transition %s -> %s", tc.from, tc.to)
	}
}

func TestCohortInvalidTransitionReject(t *testing.T) {
	cohort := &Cohort{Status: CohortStatusEntered}
	err := cohort.Transition(CohortStatusProcessing)
	require.Error(t, err)
	assert.True(t, IsInvalidTransition(err))
}

func TestCohortSameStatusTransitionAllowed(t *testing.T) {
	cohort := &Cohort{Status: CohortStatusQueued}
	err := cohort.Transition(CohortStatusQueued)
	assert.NoError(t, err)
}

func TestCohortIsTerminal(t *testing.T) {
	assert.True(t, (&Cohort{Status: CohortStatusEntered}).IsTerminal())
	assert.True(t, (&Cohort{Status: CohortStatusRejected}).IsTerminal())
	assert.False(t, (&Cohort{Status: CohortStatusQueued}).IsTerminal())
}

func TestCohortValidateRejectsInvalidInput(t *testing.T) {
	cases := []struct {
		name string
		b    Cohort
	}{
		{"empty id", Cohort{}},
		{"empty reporter", Cohort{ID: "b1"}},
		{"empty organizer", Cohort{ID: "b1", ReporterID: "r1"}},
		{"empty receiver", Cohort{ID: "b1", ReporterID: "r1", OrganizerCode: "v1"}},
		{"bad training seq", Cohort{ID: "b1", ReporterID: "r1", OrganizerCode: "v1", ReceiverCode: "rc1"}},
		{"bad priority", Cohort{ID: "b1", ReporterID: "r1", OrganizerCode: "v1", ReceiverCode: "rc1", TrainingSeq: 1, Priority: "invalid"}},
		{"rerecovery without original", Cohort{ID: "b1", ReporterID: "r1", OrganizerCode: "v1", ReceiverCode: "rc1", TrainingSeq: 1, Priority: PriorityNormal, IsRerecovery: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.b.Validate()
			assert.Error(t, err)
		})
	}
}

func TestCohortIsLate(t *testing.T) {
	wm := time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC)
	early := &Cohort{EventTime: time.Date(2026, 8, 18, 10, 0, 0, 0, time.UTC)}
	late := &Cohort{EventTime: time.Date(2026, 8, 19, 12, 0, 0, 0, time.UTC)}
	assert.True(t, early.IsLate(wm))
	assert.False(t, late.IsLate(wm))
}

func TestPriorityValid(t *testing.T) {
	assert.True(t, PriorityEmergency.Valid())
	assert.True(t, PriorityNormal.Valid())
	assert.True(t, PriorityLow.Valid())
	assert.False(t, Priority("unknown").Valid())
}

func TestPriorityWeight(t *testing.T) {
	assert.Greater(t, PriorityEmergency.Weight(), PriorityNormal.Weight())
	assert.Greater(t, PriorityNormal.Weight(), PriorityLow.Weight())
}

func TestTransitionErrorWrapsSentinel(t *testing.T) {
	te := &TransitionError{Entity: "cohort", From: "entered", To: "queued"}
	assert.ErrorIs(t, te, ErrInvalidTransition)
}

func IsInvalidTransition(err error) bool {
	return err != nil && (err == ErrInvalidTransition || isErrorIs(err, ErrInvalidTransition))
}

func isErrorIs(err, target error) bool {
	for err != nil {
		if err == target {
			return true
		}
		type unwrapper interface{ Unwrap() error }
		u, ok := err.(unwrapper)
		if !ok {
			return false
		}
		err = u.Unwrap()
	}
	return false
}

func TestNewCohortSetsDefaults(t *testing.T) {
	now := time.Now()
	b := NewCohort("b1", "r1", "v1", "rc1", 5, 1, now, now, PriorityNormal)
	assert.Equal(t, CohortStatusReceived, b.Status)
	assert.Equal(t, 1, b.DataVersion)
	assert.Equal(t, "b1", b.ID)
}
