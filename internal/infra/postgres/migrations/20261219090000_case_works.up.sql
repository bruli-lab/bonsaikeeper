ALTER TABLE tree_works DROP CONSTRAINT tree_works_kind_known;
ALTER TABLE tree_works ADD CONSTRAINT tree_works_kind_known CHECK (kind IN (
    'structural_pruning', 'maintenance_pruning', 'pinching', 'candle_removal', 'defoliation',
    'wiring_on', 'wiring_off', 'transplant', 'deadwood', 'inspection', 'other'
));
ALTER TABLE tree_works
    ADD COLUMN case_id uuid CONSTRAINT tree_works_case_id_fkey REFERENCES health_cases (id) ON DELETE SET NULL;
CREATE INDEX tree_works_case_id_idx ON tree_works (case_id);

ALTER TABLE planned_works DROP CONSTRAINT planned_works_kind_known;
ALTER TABLE planned_works ADD CONSTRAINT planned_works_kind_known CHECK (kind IN (
    'structural_pruning', 'maintenance_pruning', 'pinching', 'candle_removal', 'defoliation',
    'wiring_on', 'wiring_off', 'transplant', 'deadwood', 'inspection', 'other'
));
ALTER TABLE planned_works
    ADD COLUMN case_id uuid CONSTRAINT planned_works_case_id_fkey REFERENCES health_cases (id) ON DELETE CASCADE;
CREATE INDEX planned_works_case_id_idx ON planned_works (case_id);
