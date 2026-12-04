CREATE TABLE work_template_declines (
    owner_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    template_id uuid NOT NULL REFERENCES work_templates (id) ON DELETE CASCADE,
    tree_id uuid NOT NULL REFERENCES trees (id) ON DELETE CASCADE,
    declined_at timestamptz NOT NULL,
    PRIMARY KEY (owner_id, tree_id, template_id)
);
