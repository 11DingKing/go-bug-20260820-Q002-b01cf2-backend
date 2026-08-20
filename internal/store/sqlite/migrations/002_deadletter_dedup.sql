-- Dead letter dedup support and operation retry backoff
-- 版本: 2

-- Index to accelerate the active-dead-letter dedup lookup performed on every Bury.
CREATE INDEX IF NOT EXISTS idx_failures_entity ON permanent_failures(entity_type, entity_id);

-- Operation retry backoff: a reclaimed operation that is repended should not be immediately
-- claimable again. next_retry_at holds the earliest time the operation may be claimed.
ALTER TABLE execution_operations ADD COLUMN next_retry_at TEXT;
CREATE INDEX IF NOT EXISTS idx_operations_next_retry ON execution_operations(next_retry_at);
