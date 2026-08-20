-- SkillFlow 数据库初始化迁移
-- 版本: 1



-- 1. 参训批次
CREATE TABLE IF NOT EXISTS cohorts (
    id              TEXT PRIMARY KEY,
    reporter_id     TEXT NOT NULL,
    organizer_code      TEXT NOT NULL,
    receiver_code   TEXT NOT NULL,
    training_seq    INTEGER NOT NULL,
    arrival_seq     INTEGER NOT NULL,
    event_time      TEXT NOT NULL,
    arrival_time    TEXT NOT NULL,
    priority        TEXT NOT NULL DEFAULT 'normal',
    status          TEXT NOT NULL DEFAULT 'received',
    step_count  INTEGER NOT NULL DEFAULT 0,
    is_rerecovery   INTEGER NOT NULL DEFAULT 0,
    original_cohort_id TEXT,
    data_version    INTEGER NOT NULL DEFAULT 1,
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_cohorts_status ON cohorts(status);
CREATE INDEX IF NOT EXISTS idx_cohorts_event_time ON cohorts(event_time);
CREATE INDEX IF NOT EXISTS idx_cohorts_training_seq ON cohorts(training_seq);
CREATE INDEX IF NOT EXISTS idx_cohorts_arrival_seq ON cohorts(arrival_seq);

-- 2. 实训工步定义
CREATE TABLE IF NOT EXISTS steps (
    id           TEXT PRIMARY KEY,
    cohort_id     TEXT NOT NULL,
    doc_type     TEXT NOT NULL,
    format       TEXT NOT NULL,
    content_ref  TEXT NOT NULL,
    checksum     TEXT NOT NULL,
    status       TEXT NOT NULL DEFAULT 'received',
    parsed_at    TEXT,
    created_at   TEXT NOT NULL,
    FOREIGN KEY (cohort_id) REFERENCES cohorts(id)
);

CREATE INDEX IF NOT EXISTS idx_steps_cohort ON steps(cohort_id);

-- 3. 执行作业单
CREATE TABLE IF NOT EXISTS execution_operations (
    id            TEXT PRIMARY KEY,
    cohort_id      TEXT NOT NULL,
    assignee      TEXT,
    lease_expiry  TEXT,
    status        TEXT NOT NULL DEFAULT 'pending',
    claimed_at    TEXT,
    completed_at  TEXT,
    result        TEXT,
    attempt_count INTEGER NOT NULL DEFAULT 0,
    error         TEXT,
    created_at    TEXT NOT NULL,
    updated_at    TEXT NOT NULL,
    FOREIGN KEY (cohort_id) REFERENCES cohorts(id)
);

CREATE INDEX IF NOT EXISTS idx_operations_status ON execution_operations(status);
CREATE INDEX IF NOT EXISTS idx_operations_assignee ON execution_operations(assignee);
CREATE INDEX IF NOT EXISTS idx_operations_cohort ON execution_operations(cohort_id);

-- 4. 资格记录
CREATE TABLE IF NOT EXISTS qualification_records (
    id              TEXT PRIMARY KEY,
    cohort_id        TEXT NOT NULL,
    entry_seq       INTEGER NOT NULL,
    serial_numbers  TEXT NOT NULL,
    validation_result TEXT NOT NULL,
    entered_by      TEXT NOT NULL,
    entered_at      TEXT NOT NULL,
    data_version    INTEGER NOT NULL DEFAULT 1,
    FOREIGN KEY (cohort_id) REFERENCES cohorts(id)
);

CREATE INDEX IF NOT EXISTS idx_qualification_cohort ON qualification_records(cohort_id);
CREATE INDEX IF NOT EXISTS idx_qualification_entry_seq ON qualification_records(entry_seq);

-- 5. 安全事件
CREATE TABLE IF NOT EXISTS isolated_parts (
    id                  TEXT PRIMARY KEY,
    cohort_id            TEXT NOT NULL,
    step_id         TEXT,
    reason              TEXT NOT NULL,
    detail              TEXT,
    status              TEXT NOT NULL DEFAULT 'isolated',
    original_record_ref TEXT,
    notified_at         TEXT,
    retry_count         INTEGER NOT NULL DEFAULT 0,
    created_at          TEXT NOT NULL,
    updated_at          TEXT NOT NULL,
    FOREIGN KEY (cohort_id) REFERENCES cohorts(id),
    FOREIGN KEY (step_id) REFERENCES steps(id)
);

CREATE INDEX IF NOT EXISTS idx_incident_cohort ON isolated_parts(cohort_id);
CREATE INDEX IF NOT EXISTS idx_incident_status ON isolated_parts(status);

-- 6. 回调回执
CREATE TABLE IF NOT EXISTS callback_receipts (
    id            TEXT PRIMARY KEY,
    cohort_id      TEXT NOT NULL,
    target_type   TEXT NOT NULL,
    target_addr   TEXT NOT NULL,
    status        TEXT NOT NULL DEFAULT 'pending',
    attempts      INTEGER NOT NULL DEFAULT 0,
    next_retry_at TEXT,
    last_error    TEXT,
    signature     TEXT,
    payload       TEXT,
    created_at    TEXT NOT NULL,
    updated_at    TEXT NOT NULL,
    FOREIGN KEY (cohort_id) REFERENCES cohorts(id)
);

CREATE INDEX IF NOT EXISTS idx_callbacks_status ON callback_receipts(status);
CREATE INDEX IF NOT EXISTS idx_callbacks_cohort ON callback_receipts(cohort_id);
CREATE INDEX IF NOT EXISTS idx_callbacks_next_retry ON callback_receipts(next_retry_at);

-- 7. 永久失败（死信）
CREATE TABLE IF NOT EXISTS permanent_failures (
    id           TEXT PRIMARY KEY,
    entity_type  TEXT NOT NULL,
    entity_id    TEXT NOT NULL,
    last_error   TEXT NOT NULL,
    attempts     INTEGER NOT NULL DEFAULT 0,
    failed_at    TEXT NOT NULL,
    status       TEXT NOT NULL DEFAULT 'dead_letter',
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_failures_status ON permanent_failures(status);

-- 8. 审计记录
CREATE TABLE IF NOT EXISTS audit_records (
    id           TEXT PRIMARY KEY,
    actor        TEXT NOT NULL,
    action       TEXT NOT NULL,
    entity_type  TEXT NOT NULL,
    entity_id    TEXT NOT NULL,
    details      TEXT,
    occurred_at  TEXT NOT NULL,
    created_at   TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_audit_entity ON audit_records(entity_type, entity_id);
CREATE INDEX IF NOT EXISTS idx_audit_actor ON audit_records(actor);
CREATE INDEX IF NOT EXISTS idx_audit_time ON audit_records(occurred_at);

-- 9. 额度使用
CREATE TABLE IF NOT EXISTS capacity_usage (
    date_key  TEXT PRIMARY KEY,
    used      INTEGER NOT NULL DEFAULT 0,
    limit_val INTEGER NOT NULL DEFAULT 1000,
    queued    INTEGER NOT NULL DEFAULT 0
);

-- 10. 分片清单
CREATE TABLE IF NOT EXISTS shard_manifests (
    shard_id        TEXT PRIMARY KEY,
    date_key        TEXT NOT NULL,
    step_count  INTEGER NOT NULL DEFAULT 0,
    checksum        TEXT NOT NULL,
    status          TEXT NOT NULL DEFAULT 'active',
    file_path       TEXT NOT NULL,
    created_at      TEXT NOT NULL,
    sealed_at       TEXT
);

CREATE INDEX IF NOT EXISTS idx_shards_date ON shard_manifests(date_key);
CREATE INDEX IF NOT EXISTS idx_shards_status ON shard_manifests(status);


