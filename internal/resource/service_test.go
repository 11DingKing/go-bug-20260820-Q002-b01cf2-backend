package resource

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"skillflow/internal/store/sqlite"
)

func newTestService(t *testing.T) (*Service, *sqlite.DB) {
	t.Helper()
	ctx := context.Background()
	db, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "resource.db"))
	require.NoError(t, err)
	require.NoError(t, db.Migrate(ctx))
	t.Cleanup(func() { _ = db.Close() })
	svc := NewService(NewRepository(db.Conn()), nil)
	base := time.Date(2026, 8, 20, 8, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return base }
	return svc, db
}

func seedCohort(t *testing.T, db *sqlite.DB, id string) {
	t.Helper()
	now := time.Date(2026, 8, 20, 8, 0, 0, 0, time.UTC).Format(time.RFC3339Nano)
	_, err := db.Conn().Exec(`INSERT INTO cohorts
		(id,reporter_id,organizer_code,receiver_code,training_seq,arrival_seq,event_time,arrival_time,priority,status,step_count,is_rerecovery,data_version,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, id, "reporter", "organizer", "facility", 1, 1, now, now, "normal", "queued", 1, 0, 1, now, now)
	require.NoError(t, err)
}

func TestConcurrentWindowLockHasSingleWinner(t *testing.T) {
	svc, db := newTestService(t)
	ctx := context.Background()
	seedCohort(t, db, "cohort-a")
	seedCohort(t, db, "cohort-b")
	custodian := Actor{ID: "custodian-1", Role: RoleCustodian, Organization: "factory"}
	unit, err := svc.CreateUnit(ctx, custodian, ResourceUnit{Name: "robot cell", FacilityCode: "F1", Capacity: 12, SupervisorCapacity: 2})
	require.NoError(t, err)
	window, err := svc.CreateWindow(ctx, custodian, ResourceWindow{ResourceID: unit.ID, StartsAt: svc.now().Add(time.Hour), EndsAt: svc.now().Add(2 * time.Hour), Capacity: 10, RequiredSupervisors: 1})
	require.NoError(t, err)
	organizer := Actor{ID: "organizer-1", Role: RoleOrganizer, Organization: "training-center"}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, cohortID := range []string{"cohort-a", "cohort-b"} {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			_, err := svc.LockWindow(ctx, organizer, Reservation{WindowID: window.ID, ResourceID: unit.ID, CohortID: id, PlanVersion: 1, Participants: 8, Supervisors: 1}, 1, 30*time.Minute)
			results <- err
		}(cohortID)
	}
	wg.Wait()
	close(results)
	success, conflict := 0, 0
	for err := range results {
		if err == nil {
			success++
		} else {
			conflict++
		}
	}
	require.Equal(t, 1, success)
	require.Equal(t, 1, conflict)
}

func TestReleaseRequiresWitnessedPassingAssessment(t *testing.T) {
	svc, db := newTestService(t)
	ctx := context.Background()
	seedCohort(t, db, "cohort-1")
	assessor := Actor{ID: "assessor-1", Role: RoleAssessor, Organization: "assessment"}
	record, err := svc.SubmitAssessment(ctx, assessor, AssessmentRecord{CohortID: "cohort-1", ReservationID: "reservation-1", Qualification: "automation", Witnessed: true, Passed: true, EvidenceDigest: "sha256:abc"})
	require.NoError(t, err)
	coordinator := Actor{ID: "coord-1", Role: RoleCoordinator, Organization: "employer"}
	decision, err := svc.IssueRelease(ctx, coordinator, ReleaseDecision{CohortID: "cohort-1", State: ReleaseGranted, AssessmentID: record.ID, PlanVersion: 1})
	require.NoError(t, err)
	require.Equal(t, ReleaseGranted, decision.State)
}

func TestRoleBoundaryAndOptimisticVersion(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	wrong := Actor{ID: "organizer", Role: RoleOrganizer, Organization: "org"}
	_, err := svc.CreateUnit(ctx, wrong, ResourceUnit{Name: "cell", FacilityCode: "F1", Capacity: 1, SupervisorCapacity: 1})
	require.ErrorIs(t, err, ErrForbidden)
	custodian := Actor{ID: "custodian", Role: RoleCustodian, Organization: "factory"}
	unit, err := svc.CreateUnit(ctx, custodian, ResourceUnit{Name: "cell", FacilityCode: "F1", Capacity: 1, SupervisorCapacity: 1})
	require.NoError(t, err)
	require.ErrorIs(t, svc.SetUnitState(ctx, custodian, unit.ID, 99, UnitUnavailable, "maintenance"), ErrConflict)
}
