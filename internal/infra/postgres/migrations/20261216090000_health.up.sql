CREATE TABLE health_problems (
    id         uuid        PRIMARY KEY,
    owner_id   uuid        REFERENCES users (id) ON DELETE CASCADE,
    name_ca    text        NOT NULL,
    name_en    text        NOT NULL,
    kind       text        NOT NULL,
    signs_ca   text        NOT NULL DEFAULT '',
    signs_en   text        NOT NULL DEFAULT '',
    advice_ca  text        NOT NULL DEFAULT '',
    advice_en  text        NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT health_problems_name_length CHECK (
        char_length(btrim(name_ca)) BETWEEN 1 AND 80 AND char_length(btrim(name_en)) BETWEEN 1 AND 80
    ),
    CONSTRAINT health_problems_kind_known CHECK (kind IN ('fungus', 'pest', 'bacteria', 'abiotic')),
    CONSTRAINT health_problems_texts_length CHECK (
        char_length(signs_ca) <= 2000 AND char_length(signs_en) <= 2000
        AND char_length(advice_ca) <= 2000 AND char_length(advice_en) <= 2000
    )
);

CREATE UNIQUE INDEX health_problems_name_key
    ON health_problems (coalesce(owner_id, '00000000-0000-0000-0000-000000000000'::uuid), lower(name_ca));
CREATE INDEX health_problems_owner_id_idx ON health_problems (owner_id);

CREATE TABLE health_cases (
    id           uuid        PRIMARY KEY,
    owner_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    noticed_on   date        NOT NULL,
    symptoms     text        NOT NULL DEFAULT '',
    parts        integer     NOT NULL DEFAULT 0,
    kind         text        NOT NULL,
    problem_id   uuid        REFERENCES health_problems (id),
    problem_name text        NOT NULL DEFAULT '',
    certainty    text        NOT NULL,
    closed_on    date,
    lessons      text        NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL,
    updated_at   timestamptz NOT NULL,
    CONSTRAINT health_cases_parts_known CHECK (parts BETWEEN 0 AND 63),
    CONSTRAINT health_cases_kind_known CHECK (kind IN ('fungus', 'pest', 'bacteria', 'abiotic', 'unknown')),
    CONSTRAINT health_cases_certainty_known CHECK (certainty IN ('suspected', 'confirmed')),
    CONSTRAINT health_cases_one_problem CHECK (problem_id IS NULL OR problem_name = ''),
    CONSTRAINT health_cases_texts_length CHECK (
        char_length(symptoms) <= 2000 AND char_length(lessons) <= 2000 AND char_length(problem_name) <= 80
    ),
    CONSTRAINT health_cases_closed_after_noticed CHECK (closed_on IS NULL OR closed_on >= noticed_on)
);

CREATE INDEX health_cases_owner_idx ON health_cases (owner_id, noticed_on DESC);
CREATE INDEX health_cases_problem_id_idx ON health_cases (problem_id);

CREATE TABLE health_case_trees (
    case_id  uuid    NOT NULL REFERENCES health_cases (id) ON DELETE CASCADE,
    tree_id  uuid    NOT NULL REFERENCES trees (id) ON DELETE CASCADE,
    position integer NOT NULL,
    result   text,
    PRIMARY KEY (case_id, tree_id),
    CONSTRAINT health_case_trees_result_known CHECK (result IS NULL OR result IN ('cured', 'improved', 'no_effect', 'worse', 'lost'))
);

CREATE INDEX health_case_trees_tree_id_idx ON health_case_trees (tree_id);

CREATE TABLE health_observations (
    id                     uuid        PRIMARY KEY,
    case_id                uuid        NOT NULL REFERENCES health_cases (id) ON DELETE CASCADE,
    observed_on            date        NOT NULL,
    trend                  text        NOT NULL DEFAULT '',
    notes                  text        NOT NULL DEFAULT '',
    diagnosis_kind         text,
    diagnosis_problem_id   uuid        REFERENCES health_problems (id),
    diagnosis_problem_name text        NOT NULL DEFAULT '',
    diagnosis_certainty    text,
    created_at             timestamptz NOT NULL,
    CONSTRAINT health_observations_trend_known CHECK (trend IN ('', 'worse', 'same', 'better')),
    CONSTRAINT health_observations_notes_length CHECK (char_length(notes) <= 2000),
    CONSTRAINT health_observations_diagnosis CHECK ((diagnosis_kind IS NULL) = (diagnosis_certainty IS NULL))
);

CREATE INDEX health_observations_case_idx ON health_observations (case_id, observed_on, created_at);
CREATE INDEX health_observations_problem_id_idx ON health_observations (diagnosis_problem_id);

ALTER TABLE photos ADD COLUMN case_id uuid CONSTRAINT photos_case_id_fkey REFERENCES health_cases (id) ON DELETE SET NULL;
CREATE INDEX photos_case_idx ON photos (case_id) WHERE case_id IS NOT NULL;
