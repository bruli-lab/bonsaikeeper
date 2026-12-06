ALTER TABLE care_applications
    DROP CONSTRAINT care_applications_method_known,
    ADD CONSTRAINT care_applications_method_known CHECK (method IN ('spray', 'watering', 'fertigation', 'bottle', 'granules', 'other')),
    DROP CONSTRAINT care_applications_dosing,
    ADD CONSTRAINT care_applications_dosing CHECK (
        (method = 'fertigation' AND dosing_water_litres > 0 AND dosing_mix_ml > 0)
        OR (method = 'bottle' AND dosing_water_litres IS NULL AND dosing_mix_ml > 0)
        OR (method NOT IN ('fertigation', 'bottle') AND dosing_water_litres IS NULL AND dosing_mix_ml IS NULL)
    );

ALTER TABLE care_schedules
    DROP CONSTRAINT care_schedules_method_known,
    ADD CONSTRAINT care_schedules_method_known CHECK (method IN ('spray', 'watering', 'fertigation', 'bottle', 'granules', 'other')),
    DROP CONSTRAINT care_schedules_dosing,
    ADD CONSTRAINT care_schedules_dosing CHECK (
        (method = 'fertigation' AND dosing_water_litres > 0 AND dosing_mix_ml > 0)
        OR (method = 'bottle' AND dosing_water_litres IS NULL AND dosing_mix_ml > 0)
        OR (method NOT IN ('fertigation', 'bottle') AND dosing_water_litres IS NULL AND dosing_mix_ml IS NULL)
    );

CREATE TABLE feeding_plans (
    id           uuid             PRIMARY KEY,
    owner_id     uuid             NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name         text             NOT NULL,
    prep_day     smallint         NOT NULL,
    start_on     date             NOT NULL,
    bottle_ml    double precision NOT NULL,
    postponed_to date,
    paused       boolean          NOT NULL DEFAULT false,
    created_at   timestamptz      NOT NULL,
    updated_at   timestamptz      NOT NULL,
    CONSTRAINT feeding_plans_name_length CHECK (char_length(name) BETWEEN 1 AND 80),
    CONSTRAINT feeding_plans_bottle_positive CHECK (bottle_ml > 0),
    CONSTRAINT feeding_plans_prep_day CHECK (prep_day BETWEEN 0 AND 6)
);

CREATE INDEX feeding_plans_owner_idx ON feeding_plans (owner_id, name);

CREATE TABLE feeding_bottles (
    id       uuid     PRIMARY KEY,
    plan_id  uuid     NOT NULL REFERENCES feeding_plans (id) ON DELETE CASCADE,
    position smallint NOT NULL,
    notes    text     NOT NULL DEFAULT '',
    CONSTRAINT feeding_bottles_notes_length CHECK (char_length(notes) <= 1000)
);

CREATE INDEX feeding_bottles_plan_idx ON feeding_bottles (plan_id, position);

CREATE TABLE feeding_bottle_products (
    bottle_id  uuid     NOT NULL REFERENCES feeding_bottles (id) ON DELETE CASCADE,
    position   smallint NOT NULL,
    product_id uuid     NOT NULL CONSTRAINT feeding_bottle_products_product_id_fkey REFERENCES products (id) DEFERRABLE INITIALLY DEFERRED,
    dose       text     NOT NULL DEFAULT '',
    PRIMARY KEY (bottle_id, position),
    CONSTRAINT feeding_bottle_products_unique UNIQUE (bottle_id, product_id),
    CONSTRAINT feeding_bottle_products_dose_length CHECK (char_length(dose) <= 80)
);

CREATE INDEX feeding_bottle_products_product_idx ON feeding_bottle_products (product_id);

CREATE TABLE feeding_plan_weeks (
    plan_id   uuid     NOT NULL REFERENCES feeding_plans (id) ON DELETE CASCADE,
    week      smallint NOT NULL,
    bottle_id uuid     NOT NULL REFERENCES feeding_bottles (id) ON DELETE CASCADE,
    PRIMARY KEY (plan_id, week),
    CONSTRAINT feeding_plan_weeks_range CHECK (week BETWEEN 1 AND 53)
);

CREATE INDEX feeding_plan_weeks_bottle_idx ON feeding_plan_weeks (bottle_id);

CREATE TABLE feeding_plan_marks (
    plan_id        uuid     NOT NULL REFERENCES feeding_plans (id) ON DELETE CASCADE,
    year           smallint NOT NULL,
    week           smallint NOT NULL,
    state          text     NOT NULL,
    application_id uuid     CONSTRAINT feeding_plan_marks_application_id_fkey REFERENCES care_applications (id) ON DELETE CASCADE,
    PRIMARY KEY (plan_id, year, week),
    CONSTRAINT feeding_plan_marks_range CHECK (week BETWEEN 1 AND 53),
    CONSTRAINT feeding_plan_marks_state CHECK (
        (state = 'done' AND application_id IS NOT NULL) OR (state = 'skipped' AND application_id IS NULL)
    )
);

CREATE INDEX feeding_plan_marks_application_idx ON feeding_plan_marks (application_id);
