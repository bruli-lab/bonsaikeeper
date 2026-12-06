INSERT INTO products (id, owner_id, name, brand, product_type, composition, description, dose, methods, created_at, updated_at)
VALUES
    (gen_random_uuid(), NULL, 'Adob', '', 'fertilizer', '',
     'Adob líquid de l''ampolla setmanal. La dosi canvia segons la setmana del pla d''adob.',
     '8–32 ml per ampolla de 450 ml', ARRAY['watering'], now(), now())
ON CONFLICT DO NOTHING;
