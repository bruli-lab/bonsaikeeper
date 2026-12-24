DROP TABLE care_rule_products;
DROP TABLE care_rule_species;
DROP TABLE care_rules;

DELETE FROM products p
WHERE p.id = '11000000-0000-4000-8000-0000000000b1'
  AND NOT EXISTS (SELECT 1 FROM care_application_products a WHERE a.product_id = p.id)
  AND NOT EXISTS (SELECT 1 FROM care_schedule_products s WHERE s.product_id = p.id)
  AND NOT EXISTS (SELECT 1 FROM feeding_bottle_products b WHERE b.product_id = p.id)
  AND NOT EXISTS (SELECT 1 FROM user_products u WHERE u.product_id = p.id);
