DELETE FROM tree_works WHERE kind = 'layering';
DELETE FROM planned_works WHERE kind = 'layering';
ALTER TABLE tree_works DROP CONSTRAINT tree_works_kind_known;
ALTER TABLE tree_works ADD CONSTRAINT tree_works_kind_known CHECK (kind IN (
    'structural_pruning', 'maintenance_pruning', 'pinching', 'candle_removal', 'defoliation',
    'wiring_on', 'wiring_off', 'transplant', 'deadwood', 'inspection', 'other'
));
ALTER TABLE planned_works DROP CONSTRAINT planned_works_kind_known;
ALTER TABLE planned_works ADD CONSTRAINT planned_works_kind_known CHECK (kind IN (
    'structural_pruning', 'maintenance_pruning', 'pinching', 'candle_removal', 'defoliation',
    'wiring_on', 'wiring_off', 'transplant', 'deadwood', 'inspection', 'other'
));
