CREATE TABLE dismissed_alerts (
    owner_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    fingerprint  text        NOT NULL,
    dismissed_at timestamptz NOT NULL,
    PRIMARY KEY (owner_id, fingerprint),
    CONSTRAINT dismissed_alerts_fingerprint_length CHECK (char_length(fingerprint) BETWEEN 1 AND 120)
);
