CREATE TABLE care_schedules (
    id           uuid        PRIMARY KEY,
    owner_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    product_id   uuid        NOT NULL CONSTRAINT care_schedules_product_id_fkey REFERENCES products (id),
    method       text        NOT NULL,
    dose         text        NOT NULL DEFAULT '',
    notes        text        NOT NULL DEFAULT '',
    repeat_unit  text        NOT NULL,
    repeat_every integer     NOT NULL,
    start_on     date        NOT NULL,
    next_on      date        NOT NULL,
    postponed_to date,
    paused       boolean     NOT NULL DEFAULT false,
    created_at   timestamptz NOT NULL,
    updated_at   timestamptz NOT NULL,
    CONSTRAINT care_schedules_method_known CHECK (method IN ('spray', 'watering', 'granules', 'other')),
    CONSTRAINT care_schedules_repeat_known CHECK (
        (repeat_unit = 'once' AND repeat_every = 0) OR (repeat_unit IN ('week', 'month', 'year') AND repeat_every BETWEEN 1 AND 99)
    ),
    CONSTRAINT care_schedules_dose_length CHECK (char_length(dose) <= 80),
    CONSTRAINT care_schedules_notes_length CHECK (char_length(notes) <= 1000)
);

CREATE INDEX care_schedules_owner_idx ON care_schedules (owner_id, next_on);
CREATE INDEX care_schedules_product_idx ON care_schedules (product_id);

CREATE TABLE care_schedule_species (
    schedule_id uuid NOT NULL REFERENCES care_schedules (id) ON DELETE CASCADE,
    species_id  uuid NOT NULL REFERENCES species (id),
    PRIMARY KEY (schedule_id, species_id)
);

CREATE INDEX care_schedule_species_species_idx ON care_schedule_species (species_id);
