DROP INDEX IF EXISTS planned_works_case_id_idx;
ALTER TABLE planned_works DROP COLUMN IF EXISTS case_id;
DELETE FROM planned_works WHERE kind = 'inspection';
ALTER TABLE planned_works DROP CONSTRAINT planned_works_kind_known;
ALTER TABLE planned_works ADD CONSTRAINT planned_works_kind_known CHECK (kind IN (
    'structural_pruning', 'maintenance_pruning', 'pinching', 'candle_removal', 'defoliation',
    'wiring_on', 'wiring_off', 'transplant', 'deadwood', 'other'
));

DROP INDEX IF EXISTS tree_works_case_id_idx;
ALTER TABLE tree_works DROP COLUMN IF EXISTS case_id;
UPDATE tree_works SET kind = 'other', notes = CASE WHEN notes = '' THEN 'Inspection' ELSE notes END WHERE kind = 'inspection';
ALTER TABLE tree_works DROP CONSTRAINT tree_works_kind_known;
ALTER TABLE tree_works ADD CONSTRAINT tree_works_kind_known CHECK (kind IN (
    'structural_pruning', 'maintenance_pruning', 'pinching', 'candle_removal', 'defoliation',
    'wiring_on', 'wiring_off', 'transplant', 'deadwood', 'other'
));
