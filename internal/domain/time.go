package domain

import "time"

type Clock interface {
	Now() time.Time
}

type SystemClock struct{}

func (SystemClock) Now() time.Time { return time.Now() }

type MockClock struct {
	current time.Time
}

func NewMockClock(at time.Time) *MockClock {
	return &MockClock{current: at}
}

func (m *MockClock) Now() time.Time { return m.current }

func (m *MockClock) Advance(d time.Duration) { m.current = m.current.Add(d) }

func (m *MockClock) Set(t time.Time) { m.current = t }
