ALTER TABLE care_schedules
    ADD COLUMN case_id uuid CONSTRAINT care_schedules_case_id_fkey REFERENCES health_cases (id) ON DELETE CASCADE;
CREATE INDEX care_schedules_case_id_idx ON care_schedules (case_id);

CREATE TABLE care_schedule_trees
(
    schedule_id uuid NOT NULL REFERENCES care_schedules (id) ON DELETE CASCADE,
    tree_id     uuid NOT NULL REFERENCES trees (id) ON DELETE CASCADE,
    PRIMARY KEY (schedule_id, tree_id)
);
CREATE INDEX care_schedule_trees_tree_id_idx ON care_schedule_trees (tree_id);

ALTER TABLE care_applications
    ADD COLUMN case_id uuid CONSTRAINT care_applications_case_id_fkey REFERENCES health_cases (id) ON DELETE SET NULL;
CREATE INDEX care_applications_case_id_idx ON care_applications (case_id);
