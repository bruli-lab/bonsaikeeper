CREATE TABLE user_species (
    user_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    species_id  uuid        NOT NULL REFERENCES species (id) ON DELETE RESTRICT,
    selected_at timestamptz NOT NULL,
    PRIMARY KEY (user_id, species_id)
);

CREATE INDEX user_species_species_id_idx ON user_species (species_id);
