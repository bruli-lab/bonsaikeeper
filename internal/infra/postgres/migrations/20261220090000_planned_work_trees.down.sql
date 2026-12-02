ALTER TABLE planned_works ADD COLUMN tree_id uuid REFERENCES trees (id) ON DELETE CASCADE;

UPDATE planned_works p SET tree_id = (SELECT min(t.tree_id::text)::uuid FROM planned_work_trees t WHERE t.planned_work_id = p.id);
DELETE FROM planned_works WHERE tree_id IS NULL;

ALTER TABLE planned_works ALTER COLUMN tree_id SET NOT NULL;
CREATE INDEX planned_works_tree_idx ON planned_works (tree_id);

DROP TABLE planned_work_trees;
