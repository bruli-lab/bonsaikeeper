CREATE TABLE care_application_products (
    application_id uuid     NOT NULL REFERENCES care_applications (id) ON DELETE CASCADE,
    position       smallint NOT NULL,
    product_id     uuid     NOT NULL CONSTRAINT care_application_products_product_id_fkey REFERENCES products (id) DEFERRABLE INITIALLY DEFERRED,
    dose           text     NOT NULL DEFAULT '',
    PRIMARY KEY (application_id, position),
    CONSTRAINT care_application_products_unique UNIQUE (application_id, product_id),
    CONSTRAINT care_application_products_dose_length CHECK (char_length(dose) <= 80)
);

CREATE INDEX care_application_products_product_idx ON care_application_products (product_id);

INSERT INTO care_application_products (application_id, position, product_id, dose)
SELECT id, 0, product_id, dose FROM care_applications;

ALTER TABLE care_applications DROP COLUMN product_id, DROP COLUMN dose;

CREATE TABLE care_schedule_products (
    schedule_id uuid     NOT NULL REFERENCES care_schedules (id) ON DELETE CASCADE,
    position    smallint NOT NULL,
    product_id  uuid     NOT NULL CONSTRAINT care_schedule_products_product_id_fkey REFERENCES products (id) DEFERRABLE INITIALLY DEFERRED,
    dose        text     NOT NULL DEFAULT '',
    PRIMARY KEY (schedule_id, position),
    CONSTRAINT care_schedule_products_unique UNIQUE (schedule_id, product_id),
    CONSTRAINT care_schedule_products_dose_length CHECK (char_length(dose) <= 80)
);

CREATE INDEX care_schedule_products_product_idx ON care_schedule_products (product_id);

INSERT INTO care_schedule_products (schedule_id, position, product_id, dose)
SELECT id, 0, product_id, dose FROM care_schedules;

ALTER TABLE care_schedules DROP COLUMN product_id, DROP COLUMN dose;
