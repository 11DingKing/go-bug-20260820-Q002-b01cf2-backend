package domain

import "time"

type CapacityUsage struct {
	DateKey string
	Used    int
	Limit   int
	Queued  int
}

func (q *CapacityUsage) Remaining() int {
	r := q.Limit - q.Used
	if r < 0 {
		return 0
	}
	return r
}

func (q *CapacityUsage) CanAdmit() bool {
	return q.Used < q.Limit
}

func (q *CapacityUsage) CanQueue(maxQueue int) bool {
	return q.Queued < maxQueue
}

func (q *CapacityUsage) Admit() {
	q.Used++
}

func (q *CapacityUsage) Enqueue() {
	q.Queued++
}

func (q *CapacityUsage) DequeueToAdmit() {
	if q.Queued > 0 {
		q.Queued--
	}
	q.Used++
}

func DateKey(t time.Time) string {
	return t.Format("2006-01-02")
}

type QueueEntry struct {
	CohortID   string
	Priority   Priority
	EnqueuedAt time.Time
}

type QueueEntryByPriority []QueueEntry

func (s QueueEntryByPriority) Len() int { return len(s) }
func (s QueueEntryByPriority) Less(i, j int) bool {
	if s[i].Priority.Weight() != s[j].Priority.Weight() {
		return s[i].Priority.Weight() > s[j].Priority.Weight()
	}
	return s[i].EnqueuedAt.Before(s[j].EnqueuedAt)
}
func (s QueueEntryByPriority) Swap(i, j int) { s[i], s[j] = s[j], s[i] }

type CapacityDecision string

const (
	CapacityDecisionAdmitted CapacityDecision = "admitted"
	CapacityDecisionQueued   CapacityDecision = "queued"
	CapacityDecisionRejected CapacityDecision = "rejected"
)

type CapacityResult struct {
	Decision CapacityDecision
	Reason   string
	Position int
}

func NewCapacityUsage(dateKey string, limit int) *CapacityUsage {
	return &CapacityUsage{
		DateKey: dateKey,
		Limit:   limit,
	}
}
