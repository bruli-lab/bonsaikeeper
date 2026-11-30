DELETE FROM user_products
WHERE product_id IN (
    SELECT id FROM products
    WHERE owner_id IS NULL
      AND (lower(name), lower(brand)) IN (
          ('sulfatodyo', ''), ('re-cobre', ''), ('bio-rend', ''), ('duaxo', 'compo'), ('aliette', 'bayer'),
          ('fosfit', ''), ('calci', ''), ('àcids húmics', ''), ('microelements', ''), ('sal d''epsom', '')
      )
);

DELETE FROM products
WHERE owner_id IS NULL
  AND (lower(name), lower(brand)) IN (
      ('sulfatodyo', ''), ('re-cobre', ''), ('bio-rend', ''), ('duaxo', 'compo'), ('aliette', 'bayer'),
      ('fosfit', ''), ('calci', ''), ('àcids húmics', ''), ('microelements', ''), ('sal d''epsom', '')
  );
