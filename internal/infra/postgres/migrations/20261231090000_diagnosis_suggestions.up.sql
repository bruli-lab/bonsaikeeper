CREATE TABLE health_case_suggestions (
    case_id     uuid        PRIMARY KEY REFERENCES health_cases (id) ON DELETE CASCADE,
    owner_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    fingerprint text        NOT NULL,
    model       text        NOT NULL,
    candidates  jsonb       NOT NULL,
    created_at  timestamptz NOT NULL,
    CONSTRAINT health_case_suggestions_fingerprint_length CHECK (char_length(fingerprint) BETWEEN 1 AND 120),
    CONSTRAINT health_case_suggestions_model_length CHECK (char_length(model) BETWEEN 1 AND 120),
    CONSTRAINT health_case_suggestions_candidates_array CHECK (jsonb_typeof(candidates) = 'array')
);

CREATE TABLE diagnosis_requests (
    id         bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    owner_id   uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    case_id    uuid        REFERENCES health_cases (id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL
);

CREATE INDEX diagnosis_requests_owner_created ON diagnosis_requests (owner_id, created_at);
