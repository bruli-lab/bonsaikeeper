ALTER TABLE care_schedules
    ADD COLUMN repeat_season_end text NOT NULL DEFAULT '',
    ADD CONSTRAINT care_schedules_repeat_season_end CHECK (
        repeat_season_end = ''
        OR (
            repeat_season_end ~ '^(0[1-9]|1[0-2])-(0[1-9]|[12][0-9]|3[01])$'
            AND repeat_unit IN ('day', 'week', 'month')
            AND repeat_weekdays = 0
            AND repeat_count IS NULL
            AND repeat_ends_on IS NULL
        )
    );
