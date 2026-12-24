ALTER TABLE care_schedules ADD COLUMN postponements integer NOT NULL DEFAULT 0 CONSTRAINT care_schedules_postponements CHECK (postponements >= 0);
ALTER TABLE planned_works ADD COLUMN postponements integer NOT NULL DEFAULT 0 CONSTRAINT planned_works_postponements CHECK (postponements >= 0);
ALTER TABLE memos ADD COLUMN postponements integer NOT NULL DEFAULT 0 CONSTRAINT memos_postponements CHECK (postponements >= 0);

ALTER TABLE users
    ADD COLUMN alert_postponements integer NOT NULL DEFAULT 3 CONSTRAINT users_alert_postponements CHECK (alert_postponements BETWEEN 2 AND 20),
    ADD COLUMN alert_wire_on_months integer NOT NULL DEFAULT 3 CONSTRAINT users_alert_wire_on_months CHECK (alert_wire_on_months BETWEEN 1 AND 24),
    ADD COLUMN alert_case_quiet_days integer NOT NULL DEFAULT 14 CONSTRAINT users_alert_case_quiet_days CHECK (alert_case_quiet_days BETWEEN 1 AND 365),
    ADD COLUMN alert_tree_forgotten_days integer NOT NULL DEFAULT 60
        CONSTRAINT users_alert_tree_forgotten_days CHECK (alert_tree_forgotten_days BETWEEN 1 AND 365),
    ADD COLUMN alert_tree_no_photo_months integer NOT NULL DEFAULT 6
        CONSTRAINT users_alert_tree_no_photo_months CHECK (alert_tree_no_photo_months BETWEEN 1 AND 24);
