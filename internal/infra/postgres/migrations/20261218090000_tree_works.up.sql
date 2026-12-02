CREATE TABLE tree_works (
    id         uuid        PRIMARY KEY,
    owner_id   uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    tree_id    uuid        NOT NULL REFERENCES trees (id) ON DELETE CASCADE,
    kind       text        NOT NULL,
    done_on    date        NOT NULL,
    notes      text        NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT tree_works_kind_known CHECK (kind IN (
        'structural_pruning', 'maintenance_pruning', 'pinching', 'candle_removal', 'defoliation',
        'wiring_on', 'wiring_off', 'transplant', 'deadwood', 'other'
    )),
    CONSTRAINT tree_works_notes_length CHECK (char_length(notes) <= 1000)
);

CREATE INDEX tree_works_owner_idx ON tree_works (owner_id, done_on DESC);
CREATE INDEX tree_works_tree_idx ON tree_works (tree_id, done_on DESC);

CREATE TABLE planned_works (
    id         uuid        PRIMARY KEY,
    owner_id   uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    tree_id    uuid        NOT NULL REFERENCES trees (id) ON DELETE CASCADE,
    kind       text        NOT NULL,
    due_on     date        NOT NULL,
    notes      text        NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT planned_works_kind_known CHECK (kind IN (
        'structural_pruning', 'maintenance_pruning', 'pinching', 'candle_removal', 'defoliation',
        'wiring_on', 'wiring_off', 'transplant', 'deadwood', 'other'
    )),
    CONSTRAINT planned_works_notes_length CHECK (char_length(notes) <= 1000)
);

CREATE INDEX planned_works_owner_idx ON planned_works (owner_id, due_on);
CREATE INDEX planned_works_tree_idx ON planned_works (tree_id);
