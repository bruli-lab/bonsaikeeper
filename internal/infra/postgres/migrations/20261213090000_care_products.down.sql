ALTER TABLE care_schedules
    ADD COLUMN product_id uuid CONSTRAINT care_schedules_product_id_fkey REFERENCES products (id),
    ADD COLUMN dose text NOT NULL DEFAULT '' CONSTRAINT care_schedules_dose_length CHECK (char_length(dose) <= 80);

UPDATE care_schedules s SET product_id = p.product_id, dose = p.dose
FROM care_schedule_products p WHERE p.schedule_id = s.id AND p.position = 0;

ALTER TABLE care_schedules ALTER COLUMN product_id SET NOT NULL;

CREATE INDEX care_schedules_product_idx ON care_schedules (product_id);

DROP TABLE care_schedule_products;

ALTER TABLE care_applications
    ADD COLUMN product_id uuid CONSTRAINT care_applications_product_id_fkey REFERENCES products (id),
    ADD COLUMN dose text NOT NULL DEFAULT '' CONSTRAINT care_applications_dose_length CHECK (char_length(dose) <= 80);

UPDATE care_applications a SET product_id = p.product_id, dose = p.dose
FROM care_application_products p WHERE p.application_id = a.id AND p.position = 0;

ALTER TABLE care_applications ALTER COLUMN product_id SET NOT NULL;

CREATE INDEX care_applications_product_idx ON care_applications (product_id);

DROP TABLE care_application_products;
