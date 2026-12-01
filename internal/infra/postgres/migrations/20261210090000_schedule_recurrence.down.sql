DELETE FROM care_schedules WHERE repeat_unit = 'day';

ALTER TABLE care_schedules
    DROP CONSTRAINT care_schedules_repeat_single_end,
    DROP CONSTRAINT care_schedules_repeat_count,
    DROP CONSTRAINT care_schedules_repeat_month_by,
    DROP CONSTRAINT care_schedules_repeat_weekdays,
    DROP CONSTRAINT care_schedules_repeat_known;

ALTER TABLE care_schedules
    DROP COLUMN repeat_count,
    DROP COLUMN repeat_ends_on,
    DROP COLUMN repeat_month_by,
    DROP COLUMN repeat_weekdays;

ALTER TABLE care_schedules
    ADD CONSTRAINT care_schedules_repeat_known CHECK (
        (repeat_unit = 'once' AND repeat_every = 0) OR (repeat_unit IN ('week', 'month', 'year') AND repeat_every BETWEEN 1 AND 99)
    );
