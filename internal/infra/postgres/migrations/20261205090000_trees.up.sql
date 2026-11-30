CREATE TABLE trees (
    id          uuid        PRIMARY KEY,
    owner_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    species_id  uuid        NOT NULL REFERENCES species (id) ON DELETE RESTRICT,
    name        text        NOT NULL,
    acquired_on date,
    source      text        NOT NULL DEFAULT '',
    status      text        NOT NULL,
    notes       text        NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL,
    updated_at  timestamptz NOT NULL,
    CONSTRAINT trees_name_length CHECK (char_length(btrim(name)) BETWEEN 1 AND 80),
    CONSTRAINT trees_source_known CHECK (source IN ('', 'nursery', 'yamadori', 'cutting', 'seed', 'gift', 'other')),
    CONSTRAINT trees_status_known CHECK (status IN ('active', 'sold', 'given_away', 'dead')),
    CONSTRAINT trees_notes_length CHECK (char_length(notes) <= 2000)
);

CREATE INDEX trees_owner_id_idx ON trees (owner_id);
CREATE INDEX trees_species_id_idx ON trees (species_id);
