DELETE FROM user_products
WHERE product_id IN (SELECT id FROM products WHERE owner_id IS NULL AND lower(name) = 'adob' AND brand = '');

DELETE FROM products
WHERE owner_id IS NULL AND lower(name) = 'adob' AND brand = '';
