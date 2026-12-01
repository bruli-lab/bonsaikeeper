ALTER TABLE care_schedules DROP CONSTRAINT care_schedules_dosing, DROP COLUMN dosing_water_litres, DROP COLUMN dosing_mix_ml;
UPDATE care_schedules SET method = 'watering' WHERE method = 'fertigation';
ALTER TABLE care_schedules
    DROP CONSTRAINT care_schedules_method_known,
    ADD CONSTRAINT care_schedules_method_known CHECK (method IN ('spray', 'watering', 'granules', 'other'));

ALTER TABLE care_applications DROP CONSTRAINT care_applications_dosing, DROP COLUMN dosing_water_litres, DROP COLUMN dosing_mix_ml;
UPDATE care_applications SET method = 'watering' WHERE method = 'fertigation';
ALTER TABLE care_applications
    DROP CONSTRAINT care_applications_method_known,
    ADD CONSTRAINT care_applications_method_known CHECK (method IN ('spray', 'watering', 'granules', 'other'));

ALTER TABLE users DROP COLUMN dosing_water_litres, DROP COLUMN dosing_mix_ml;
