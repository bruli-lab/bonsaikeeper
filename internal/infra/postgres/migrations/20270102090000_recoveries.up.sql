CREATE TABLE recoveries (
    owner_id       uuid        PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    copy_day       text        NOT NULL,
    requested_at   timestamptz,
    started_at     timestamptz,
    loaded_at      timestamptz,
    attempted_at   timestamptz,
    finished_at    timestamptz,
    failed_since   timestamptz,
    failure_reason text        NOT NULL DEFAULT '',
    photos         integer     NOT NULL DEFAULT 0,
    missing        integer     NOT NULL DEFAULT 0,
    total          integer     NOT NULL DEFAULT 0,
    CONSTRAINT recoveries_failure CHECK ((failed_since IS NULL) = (failure_reason = ''))
);
