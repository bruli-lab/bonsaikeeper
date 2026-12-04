CREATE TABLE memos (
    id                uuid        PRIMARY KEY,
    owner_id          uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    title             text        NOT NULL,
    notes             text        NOT NULL DEFAULT '',
    case_id           uuid        CONSTRAINT memos_case_id_fkey REFERENCES health_cases (id) ON DELETE CASCADE,
    repeat_unit       text        NOT NULL,
    repeat_every      integer     NOT NULL,
    repeat_weekdays   smallint    NOT NULL DEFAULT 0,
    repeat_month_by   text        NOT NULL DEFAULT '',
    repeat_ends_on    date,
    repeat_count      integer,
    repeat_season_end text        NOT NULL DEFAULT '',
    start_on          date        NOT NULL,
    next_on           date        NOT NULL,
    postponed_to      date,
    reminded_at       timestamptz,
    created_at        timestamptz NOT NULL,
    updated_at        timestamptz NOT NULL,
    CONSTRAINT memos_title_length CHECK (char_length(title) BETWEEN 1 AND 120),
    CONSTRAINT memos_notes_length CHECK (char_length(notes) <= 1000),
    CONSTRAINT memos_repeat_known CHECK (
        (repeat_unit = 'once' AND repeat_every = 0) OR (repeat_unit IN ('day', 'week', 'month', 'year') AND repeat_every BETWEEN 1 AND 99)
    ),
    CONSTRAINT memos_repeat_weekdays CHECK (repeat_weekdays BETWEEN 0 AND 127 AND (repeat_weekdays = 0 OR repeat_unit = 'week')),
    CONSTRAINT memos_repeat_month_by CHECK (
        (repeat_unit = 'month' AND repeat_month_by IN ('day', 'weekday', 'last_weekday')) OR (repeat_unit <> 'month' AND repeat_month_by = '')
    ),
    CONSTRAINT memos_repeat_count CHECK (repeat_count IS NULL OR repeat_count BETWEEN 1 AND 999),
    CONSTRAINT memos_repeat_single_end CHECK (repeat_count IS NULL OR repeat_ends_on IS NULL),
    CONSTRAINT memos_repeat_season_end CHECK (
        repeat_season_end = ''
        OR (
            repeat_season_end ~ '^(0[1-9]|1[0-2])-(0[1-9]|[12][0-9]|3[01])$'
            AND repeat_unit IN ('day', 'week', 'month')
            AND repeat_weekdays = 0
            AND repeat_count IS NULL
            AND repeat_ends_on IS NULL
        )
    )
);

CREATE INDEX memos_owner_idx ON memos (owner_id, next_on);
CREATE INDEX memos_case_id_idx ON memos (case_id);

CREATE TABLE memo_trees (
    memo_id uuid NOT NULL REFERENCES memos (id) ON DELETE CASCADE,
    tree_id uuid NOT NULL CONSTRAINT memo_trees_tree_id_fkey REFERENCES trees (id) ON DELETE CASCADE,
    PRIMARY KEY (memo_id, tree_id)
);

CREATE INDEX memo_trees_tree_idx ON memo_trees (tree_id);

CREATE TABLE done_memos (
    id         uuid        PRIMARY KEY,
    owner_id   uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    memo_id    uuid,
    title      text        NOT NULL,
    notes      text        NOT NULL DEFAULT '',
    case_id    uuid        CONSTRAINT done_memos_case_id_fkey REFERENCES health_cases (id) ON DELETE SET NULL,
    due_on     date        NOT NULL,
    done_on    date        NOT NULL,
    created_at timestamptz NOT NULL,
    CONSTRAINT done_memos_title_length CHECK (char_length(title) BETWEEN 1 AND 120),
    CONSTRAINT done_memos_notes_length CHECK (char_length(notes) <= 1000)
);

CREATE INDEX done_memos_owner_idx ON done_memos (owner_id, done_on DESC);
CREATE INDEX done_memos_case_id_idx ON done_memos (case_id);

CREATE TABLE done_memo_trees (
    done_memo_id uuid NOT NULL REFERENCES done_memos (id) ON DELETE CASCADE,
    tree_id      uuid NOT NULL REFERENCES trees (id) ON DELETE CASCADE,
    PRIMARY KEY (done_memo_id, tree_id)
);

CREATE INDEX done_memo_trees_tree_idx ON done_memo_trees (tree_id);

INSERT INTO memos (id, owner_id, title, notes, case_id, repeat_unit, repeat_every, start_on, next_on, reminded_at, created_at, updated_at)
SELECT id, owner_id, 'Inspecció', notes, case_id, 'once', 0, due_on, due_on, reminded_at, created_at, updated_at
FROM planned_works WHERE kind = 'inspection';

INSERT INTO memo_trees (memo_id, tree_id)
SELECT pt.planned_work_id, pt.tree_id FROM planned_work_trees pt JOIN planned_works p ON p.id = pt.planned_work_id
WHERE p.kind = 'inspection' AND NOT pt.done;

INSERT INTO done_memos (id, owner_id, title, notes, case_id, due_on, done_on, created_at)
SELECT id, owner_id, 'Inspecció', notes, case_id, done_on, done_on, created_at
FROM tree_works WHERE kind = 'inspection';

INSERT INTO done_memo_trees (done_memo_id, tree_id)
SELECT id, tree_id FROM tree_works WHERE kind = 'inspection';

DELETE FROM planned_works WHERE kind = 'inspection';
DELETE FROM tree_works WHERE kind = 'inspection';

ALTER TABLE tree_works DROP CONSTRAINT tree_works_kind_known;
ALTER TABLE tree_works ADD CONSTRAINT tree_works_kind_known CHECK (kind IN (
    'structural_pruning', 'maintenance_pruning', 'pinching', 'candle_removal', 'defoliation',
    'wiring_on', 'wiring_off', 'transplant', 'deadwood', 'layering', 'other'
));
ALTER TABLE planned_works DROP CONSTRAINT planned_works_kind_known;
ALTER TABLE planned_works ADD CONSTRAINT planned_works_kind_known CHECK (kind IN (
    'structural_pruning', 'maintenance_pruning', 'pinching', 'candle_removal', 'defoliation',
    'wiring_on', 'wiring_off', 'transplant', 'deadwood', 'layering', 'other'
));
