ALTER TABLE users
    ADD COLUMN ntfy_topic      text NOT NULL DEFAULT '',
    ADD COLUMN reminder_at     text NOT NULL DEFAULT '09:00',
    ADD COLUMN reminder_locale text NOT NULL DEFAULT '',
    ADD CONSTRAINT users_ntfy_topic_valid CHECK (ntfy_topic ~ '^[A-Za-z0-9_-]{0,64}$'),
    ADD CONSTRAINT users_reminder_at_valid CHECK (reminder_at ~ '^([01][0-9]|2[0-3]):[0-5][0-9](:[0-5][0-9])?$');

ALTER TABLE care_schedules ADD COLUMN reminded_at timestamptz;
