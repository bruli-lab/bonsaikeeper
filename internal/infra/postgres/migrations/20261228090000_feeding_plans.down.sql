DROP TABLE feeding_plan_marks;
DROP TABLE feeding_plan_weeks;
DROP TABLE feeding_bottle_products;
DROP TABLE feeding_bottles;
DROP TABLE feeding_plans;

DELETE FROM care_schedules WHERE method = 'bottle';
ALTER TABLE care_schedules
    DROP CONSTRAINT care_schedules_dosing,
    ADD CONSTRAINT care_schedules_dosing CHECK (
        (method = 'fertigation' AND dosing_water_litres > 0 AND dosing_mix_ml > 0)
        OR (method <> 'fertigation' AND dosing_water_litres IS NULL AND dosing_mix_ml IS NULL)
    ),
    DROP CONSTRAINT care_schedules_method_known,
    ADD CONSTRAINT care_schedules_method_known CHECK (method IN ('spray', 'watering', 'fertigation', 'granules', 'other'));

UPDATE care_applications SET method = 'watering', dosing_mix_ml = NULL WHERE method = 'bottle';
ALTER TABLE care_applications
    DROP CONSTRAINT care_applications_dosing,
    ADD CONSTRAINT care_applications_dosing CHECK (
        (method = 'fertigation' AND dosing_water_litres > 0 AND dosing_mix_ml > 0)
        OR (method <> 'fertigation' AND dosing_water_litres IS NULL AND dosing_mix_ml IS NULL)
    ),
    DROP CONSTRAINT care_applications_method_known,
    ADD CONSTRAINT care_applications_method_known CHECK (method IN ('spray', 'watering', 'fertigation', 'granules', 'other'));
