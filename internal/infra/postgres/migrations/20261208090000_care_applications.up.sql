CREATE TABLE care_applications (
    id         uuid        PRIMARY KEY,
    owner_id   uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    product_id uuid        NOT NULL CONSTRAINT care_applications_product_id_fkey REFERENCES products (id),
    applied_on date        NOT NULL,
    method     text        NOT NULL,
    dose       text        NOT NULL DEFAULT '',
    notes      text        NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT care_applications_method_known CHECK (method IN ('spray', 'watering', 'granules', 'other')),
    CONSTRAINT care_applications_dose_length CHECK (char_length(dose) <= 80),
    CONSTRAINT care_applications_notes_length CHECK (char_length(notes) <= 1000)
);

CREATE INDEX care_applications_owner_idx ON care_applications (owner_id, applied_on DESC, created_at DESC);
CREATE INDEX care_applications_product_idx ON care_applications (product_id);

CREATE TABLE care_application_species (
    application_id uuid NOT NULL REFERENCES care_applications (id) ON DELETE CASCADE,
    species_id     uuid NOT NULL REFERENCES species (id),
    PRIMARY KEY (application_id, species_id)
);

CREATE INDEX care_application_species_species_idx ON care_application_species (species_id);

CREATE TABLE care_application_trees (
    application_id uuid NOT NULL REFERENCES care_applications (id) ON DELETE CASCADE,
    tree_id        uuid NOT NULL REFERENCES trees (id) ON DELETE CASCADE,
    PRIMARY KEY (application_id, tree_id)
);

CREATE INDEX care_application_trees_tree_idx ON care_application_trees (tree_id);
