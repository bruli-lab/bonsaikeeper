ALTER TABLE tree_works DROP CONSTRAINT tree_works_kind_known;
ALTER TABLE tree_works ADD CONSTRAINT tree_works_kind_known CHECK (kind IN (
    'structural_pruning', 'maintenance_pruning', 'pinching', 'candle_removal', 'defoliation',
    'wiring_on', 'wiring_off', 'transplant', 'deadwood', 'layering', 'inspection', 'other'
));
ALTER TABLE planned_works DROP CONSTRAINT planned_works_kind_known;
ALTER TABLE planned_works ADD CONSTRAINT planned_works_kind_known CHECK (kind IN (
    'structural_pruning', 'maintenance_pruning', 'pinching', 'candle_removal', 'defoliation',
    'wiring_on', 'wiring_off', 'transplant', 'deadwood', 'layering', 'inspection', 'other'
));

DROP TABLE done_memo_trees;
DROP TABLE done_memos;
DROP TABLE memo_trees;
DROP TABLE memos;
