CREATE TABLE IF NOT EXISTS resource_units (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    facility_code TEXT NOT NULL,
    capability_tags TEXT NOT NULL DEFAULT '',
    capacity INTEGER NOT NULL,
    supervisor_capacity INTEGER NOT NULL,
    state TEXT NOT NULL,
    state_reason TEXT NOT NULL DEFAULT '',
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_resource_units_facility_state ON resource_units(facility_code,state);

CREATE TABLE IF NOT EXISTS resource_windows (
    id TEXT PRIMARY KEY,
    resource_id TEXT NOT NULL REFERENCES resource_units(id),
    starts_at TEXT NOT NULL,
    ends_at TEXT NOT NULL,
    capacity INTEGER NOT NULL,
    required_supervisors INTEGER NOT NULL,
    state TEXT NOT NULL,
    version INTEGER NOT NULL DEFAULT 1,
    created_by TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_resource_windows_lookup ON resource_windows(resource_id,state,starts_at);

CREATE TABLE IF NOT EXISTS resource_reservations (
    id TEXT PRIMARY KEY,
    window_id TEXT NOT NULL REFERENCES resource_windows(id),
    resource_id TEXT NOT NULL REFERENCES resource_units(id),
    cohort_id TEXT NOT NULL REFERENCES cohorts(id),
    plan_version INTEGER NOT NULL,
    priority INTEGER NOT NULL,
    participants INTEGER NOT NULL,
    supervisors INTEGER NOT NULL,
    state TEXT NOT NULL,
    lease_owner TEXT NOT NULL,
    lease_expires_at TEXT NOT NULL,
    cancel_reason TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_active_reservation_window ON resource_reservations(window_id) WHERE state IN ('locked','executing');
CREATE INDEX IF NOT EXISTS idx_reservations_cohort ON resource_reservations(cohort_id,state);

CREATE TABLE IF NOT EXISTS compensation_actions (
    id TEXT PRIMARY KEY,
    cohort_id TEXT NOT NULL REFERENCES cohorts(id),
    reservation_id TEXT NOT NULL,
    reason TEXT NOT NULL,
    resume_from_step TEXT NOT NULL,
    state TEXT NOT NULL,
    attempt_count INTEGER NOT NULL DEFAULT 0,
    next_attempt_at TEXT,
    last_error TEXT NOT NULL DEFAULT '',
    created_by TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_compensation_due ON compensation_actions(state,next_attempt_at);

CREATE TABLE IF NOT EXISTS assessment_records (
    id TEXT PRIMARY KEY,
    cohort_id TEXT NOT NULL REFERENCES cohorts(id),
    reservation_id TEXT NOT NULL,
    assessor_id TEXT NOT NULL,
    qualification TEXT NOT NULL,
    witnessed INTEGER NOT NULL,
    passed INTEGER NOT NULL,
    evidence_digest TEXT NOT NULL,
    submitted_at TEXT NOT NULL,
    UNIQUE(cohort_id,reservation_id,assessor_id)
);

CREATE TABLE IF NOT EXISTS release_decisions (
    id TEXT PRIMARY KEY,
    cohort_id TEXT NOT NULL REFERENCES cohorts(id),
    coordinator_id TEXT NOT NULL,
    state TEXT NOT NULL,
    reason TEXT NOT NULL DEFAULT '',
    assessment_id TEXT NOT NULL REFERENCES assessment_records(id),
    plan_version INTEGER NOT NULL,
    decided_at TEXT NOT NULL,
    UNIQUE(cohort_id,plan_version)
);
