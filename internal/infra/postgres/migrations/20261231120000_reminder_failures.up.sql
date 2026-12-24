CREATE TABLE reminder_failures (
    owner_id     uuid        PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    topic        text        NOT NULL,
    reason       text        NOT NULL,
    failed_since timestamptz NOT NULL,
    CONSTRAINT reminder_failures_reason CHECK (reason IN ('unreachable', 'rejected'))
);
