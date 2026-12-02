CREATE TABLE planned_work_trees (
    planned_work_id uuid NOT NULL REFERENCES planned_works (id) ON DELETE CASCADE,
    tree_id         uuid NOT NULL CONSTRAINT planned_work_trees_tree_id_fkey REFERENCES trees (id) ON DELETE CASCADE,
    PRIMARY KEY (planned_work_id, tree_id)
);

CREATE INDEX planned_work_trees_tree_idx ON planned_work_trees (tree_id);

INSERT INTO planned_work_trees (planned_work_id, tree_id) SELECT id, tree_id FROM planned_works;

DROP INDEX IF EXISTS planned_works_tree_idx;
ALTER TABLE planned_works DROP COLUMN tree_id;
