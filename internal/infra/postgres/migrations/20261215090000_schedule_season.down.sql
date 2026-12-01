UPDATE care_schedules
SET repeat_weekdays = CASE WHEN repeat_unit = 'week' THEN (1 << extract(dow FROM start_on)::int) ELSE 0 END
WHERE repeat_season_end <> '';

ALTER TABLE care_schedules
    DROP CONSTRAINT care_schedules_repeat_season_end,
    DROP COLUMN repeat_season_end;
