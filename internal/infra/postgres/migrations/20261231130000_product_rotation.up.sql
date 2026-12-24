ALTER TABLE products
    ADD COLUMN rotation text NOT NULL DEFAULT '' CHECK (rotation IN ('', 'copper', 'sulphur', 'oil')),
    ADD COLUMN yearly_limit integer CHECK (yearly_limit BETWEEN 1 AND 52);

UPDATE products SET rotation = 'copper' WHERE owner_id IS NULL AND lower(name) = 're-cobre';
UPDATE products SET rotation = 'sulphur' WHERE owner_id IS NULL AND lower(name) = 'sulfatodyo';
UPDATE products SET yearly_limit = 4 WHERE owner_id IS NULL AND lower(name) = 'duaxo';
