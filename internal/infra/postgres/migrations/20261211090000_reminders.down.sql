ALTER TABLE care_schedules DROP COLUMN reminded_at;

ALTER TABLE users
    DROP CONSTRAINT users_reminder_at_valid,
    DROP CONSTRAINT users_ntfy_topic_valid,
    DROP COLUMN reminder_locale,
    DROP COLUMN reminder_at,
    DROP COLUMN ntfy_topic;
