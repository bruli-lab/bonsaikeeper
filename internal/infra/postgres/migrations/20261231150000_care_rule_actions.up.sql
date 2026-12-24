ALTER TABLE care_rules
    ADD COLUMN replaces_product_id uuid,
    ADD COLUMN problem_id uuid,
    ADD CONSTRAINT care_rules_replaces_product_id_fkey FOREIGN KEY (replaces_product_id) REFERENCES products (id) DEFERRABLE INITIALLY DEFERRED,
    ADD CONSTRAINT care_rules_problem_id_fkey FOREIGN KEY (problem_id) REFERENCES health_problems (id) DEFERRABLE INITIALLY DEFERRED,
    ADD CONSTRAINT care_rules_problem_disease CHECK (problem_id IS NULL OR trigger_kind = 'disease');

CREATE INDEX care_rules_replaces_idx ON care_rules (replaces_product_id) WHERE replaces_product_id IS NOT NULL;
CREATE INDEX care_rules_problem_idx ON care_rules (problem_id) WHERE problem_id IS NOT NULL;

UPDATE care_rules r
SET replaces_product_id = p.id
FROM products p
WHERE p.owner_id IS NULL AND lower(p.name) = 'sulfatodyo'
  AND r.id IN ('11000000-0000-4000-8000-000000000007', '11000000-0000-4000-8000-000000000008')
  AND EXISTS (SELECT 1 FROM care_rule_products rp WHERE rp.rule_id = r.id)
  AND NOT EXISTS (SELECT 1 FROM care_rule_products rp WHERE rp.rule_id = r.id AND rp.product_id = p.id);

UPDATE care_rules r
SET problem_id = h.id
FROM health_problems h
WHERE h.owner_id IS NULL AND h.name_ca = 'Oïdi'
  AND r.id = '11000000-0000-4000-8000-000000000009' AND r.trigger_kind = 'disease';
