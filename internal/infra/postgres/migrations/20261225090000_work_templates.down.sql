ALTER TABLE planned_work_trees DROP COLUMN done;
ALTER TABLE planned_works DROP COLUMN template_id, DROP COLUMN yearly_on;
DROP TABLE work_templates;
