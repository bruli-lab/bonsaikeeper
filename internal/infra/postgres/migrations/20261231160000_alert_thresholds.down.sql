ALTER TABLE users
    DROP COLUMN alert_postponements,
    DROP COLUMN alert_wire_on_months,
    DROP COLUMN alert_case_quiet_days,
    DROP COLUMN alert_tree_forgotten_days,
    DROP COLUMN alert_tree_no_photo_months;

ALTER TABLE memos DROP COLUMN postponements;
ALTER TABLE planned_works DROP COLUMN postponements;
ALTER TABLE care_schedules DROP COLUMN postponements;
