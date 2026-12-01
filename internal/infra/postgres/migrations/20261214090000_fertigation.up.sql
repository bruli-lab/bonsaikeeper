ALTER TABLE users
    ADD COLUMN dosing_water_litres double precision NOT NULL DEFAULT 10 CONSTRAINT users_dosing_water_positive CHECK (dosing_water_litres > 0),
    ADD COLUMN dosing_mix_ml double precision NOT NULL DEFAULT 60 CONSTRAINT users_dosing_mix_positive CHECK (dosing_mix_ml > 0);

ALTER TABLE care_applications
    DROP CONSTRAINT care_applications_method_known,
    ADD CONSTRAINT care_applications_method_known CHECK (method IN ('spray', 'watering', 'fertigation', 'granules', 'other')),
    ADD COLUMN dosing_water_litres double precision,
    ADD COLUMN dosing_mix_ml double precision,
    ADD CONSTRAINT care_applications_dosing CHECK (
        (method = 'fertigation' AND dosing_water_litres > 0 AND dosing_mix_ml > 0)
        OR (method <> 'fertigation' AND dosing_water_litres IS NULL AND dosing_mix_ml IS NULL)
    );

ALTER TABLE care_schedules
    DROP CONSTRAINT care_schedules_method_known,
    ADD CONSTRAINT care_schedules_method_known CHECK (method IN ('spray', 'watering', 'fertigation', 'granules', 'other')),
    ADD COLUMN dosing_water_litres double precision,
    ADD COLUMN dosing_mix_ml double precision,
    ADD CONSTRAINT care_schedules_dosing CHECK (
        (method = 'fertigation' AND dosing_water_litres > 0 AND dosing_mix_ml > 0)
        OR (method <> 'fertigation' AND dosing_water_litres IS NULL AND dosing_mix_ml IS NULL)
    );
