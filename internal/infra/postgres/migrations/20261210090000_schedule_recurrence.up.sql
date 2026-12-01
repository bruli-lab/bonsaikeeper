ALTER TABLE care_schedules
    ADD COLUMN repeat_weekdays smallint NOT NULL DEFAULT 0,
    ADD COLUMN repeat_month_by text NOT NULL DEFAULT '',
    ADD COLUMN repeat_ends_on date,
    ADD COLUMN repeat_count integer;

ALTER TABLE care_schedules DROP CONSTRAINT care_schedules_repeat_known;

ALTER TABLE care_schedules
    ADD CONSTRAINT care_schedules_repeat_known CHECK (
        (repeat_unit = 'once' AND repeat_every = 0) OR (repeat_unit IN ('day', 'week', 'month', 'year') AND repeat_every BETWEEN 1 AND 99)
    ),
    ADD CONSTRAINT care_schedules_repeat_weekdays CHECK (repeat_weekdays BETWEEN 0 AND 127 AND (repeat_weekdays = 0 OR repeat_unit = 'week')),
    ADD CONSTRAINT care_schedules_repeat_month_by CHECK (
        (repeat_unit = 'month' AND repeat_month_by IN ('day', 'weekday', 'last_weekday')) OR (repeat_unit <> 'month' AND repeat_month_by = '')
    ),
    ADD CONSTRAINT care_schedules_repeat_count CHECK (repeat_count IS NULL OR repeat_count BETWEEN 1 AND 999),
    ADD CONSTRAINT care_schedules_repeat_single_end CHECK (repeat_count IS NULL OR repeat_ends_on IS NULL);
