ALTER TABLE health_case_suggestions ADD COLUMN dismissed uuid[] NOT NULL DEFAULT '{}';
