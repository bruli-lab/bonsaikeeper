CREATE TABLE care_rules (
    id           uuid        PRIMARY KEY,
    owner_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    trigger_kind text        NOT NULL,
    title        text        NOT NULL DEFAULT '',
    all_species  boolean     NOT NULL DEFAULT false,
    months       smallint[]  NOT NULL DEFAULT '{}',
    method       text        NOT NULL DEFAULT '',
    notes        text        NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL,
    updated_at   timestamptz NOT NULL,
    CONSTRAINT care_rules_trigger_known CHECK (trigger_kind IN (
        'pruning', 'pinching', 'candle_removal', 'defoliation', 'transplant', 'deadwood', 'hail', 'rain', 'heat', 'storm', 'disease', 'other'
    )),
    CONSTRAINT care_rules_title_length CHECK (char_length(title) <= 80),
    CONSTRAINT care_rules_months_known CHECK (months <@ ARRAY[1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12]::smallint[]),
    CONSTRAINT care_rules_method_known CHECK (method IN ('', 'spray', 'watering', 'fertigation', 'bottle', 'granules', 'other')),
    CONSTRAINT care_rules_notes_length CHECK (char_length(notes) <= 1000)
);

CREATE INDEX care_rules_owner_idx ON care_rules (owner_id);

CREATE TABLE care_rule_species (
    rule_id    uuid NOT NULL REFERENCES care_rules (id) ON DELETE CASCADE,
    species_id uuid NOT NULL CONSTRAINT care_rule_species_species_id_fkey REFERENCES species (id),
    PRIMARY KEY (rule_id, species_id)
);

CREATE INDEX care_rule_species_species_idx ON care_rule_species (species_id);

CREATE TABLE care_rule_products (
    rule_id    uuid     NOT NULL REFERENCES care_rules (id) ON DELETE CASCADE,
    position   smallint NOT NULL,
    product_id uuid     NOT NULL CONSTRAINT care_rule_products_product_id_fkey REFERENCES products (id) DEFERRABLE INITIALLY DEFERRED,
    dose       text     NOT NULL DEFAULT '',
    PRIMARY KEY (rule_id, position),
    CONSTRAINT care_rule_products_unique UNIQUE (rule_id, product_id),
    CONSTRAINT care_rule_products_dose_length CHECK (char_length(dose) <= 80)
);

CREATE INDEX care_rule_products_product_idx ON care_rule_products (product_id);

INSERT INTO products (id, owner_id, name, brand, product_type, composition, description, dose, methods, created_at, updated_at)
SELECT '11000000-0000-4000-8000-0000000000b1', NULL, 'Bicarbonat potàssic', '', 'fungicide', 'Bicarbonat de potassi',
       'Fungicida de contacte contra l''oïdi per als dies de més de 30 °C, en lloc del Sulfatodyo. Amb 1–2 ml/L de sabó potàssic, al vespre.',
       '5 g/L', ARRAY['spray'], now(), now()
WHERE NOT EXISTS (SELECT 1 FROM products WHERE owner_id IS NULL AND lower(name) = 'bicarbonat potàssic');

INSERT INTO care_rules (id, owner_id, trigger_kind, title, all_species, months, method, notes, created_at, updated_at)
SELECT seed.id::uuid, admin.id, seed.trigger_kind, seed.title, seed.all_species, seed.months::smallint[], seed.method, seed.notes, now(), now()
FROM (SELECT id FROM users WHERE role = 'admin' ORDER BY created_at, id LIMIT 1) AS admin
CROSS JOIN (VALUES
    ('11000000-0000-4000-8000-000000000001', 'pruning', 'Després de podar l''ullastre', false, '{3}', 'spray',
     'Protegeix els talls de l''ull de gall.'),
    ('11000000-0000-4000-8000-000000000002', 'candle_removal', 'Després de treure les espelmes del pi negre', false, '{6,7}', 'spray', ''),
    ('11000000-0000-4000-8000-000000000003', 'hail', 'Pedregada a l''ullastre', false, '{}', 'spray', 'Com més aviat millor: la pedra obre ferides.'),
    ('11000000-0000-4000-8000-000000000004', 'transplant', 'Després de trasplantar', true, '{}', 'other', 'A les arrels.'),
    ('11000000-0000-4000-8000-000000000005', 'rain', 'Si plou molt a l''abril', false, '{4}', 'spray', ''),
    ('11000000-0000-4000-8000-000000000006', 'rain', 'Tardor plujosa a l''ullastre', false, '{10,11}', 'spray', ''),
    ('11000000-0000-4000-8000-000000000007', 'heat', 'Més de 30 °C un dia de Sulfatodyo', false, '{6,7,8,9}', 'spray',
     'En lloc del Sulfatodyo, que crema les fulles amb calor. Amb 1–2 ml/L de sabó potàssic, al vespre.'),
    ('11000000-0000-4000-8000-000000000008', 'storm', 'Tempesta d''estiu', true, '{6,7,8,9}', 'spray',
     'En lloc del Sulfatodyo. A l''Acer palmatum, només amb la fulla ja dura.'),
    ('11000000-0000-4000-8000-000000000009', 'disease', 'Oïdi als Quercus', false, '{}', 'spray', '')
) AS seed (id, trigger_kind, title, all_species, months, method, notes);

INSERT INTO care_rule_species (rule_id, species_id)
SELECT r.id, s.id
FROM (VALUES
    ('11000000-0000-4000-8000-000000000001', 'Olea europaea'),
    ('11000000-0000-4000-8000-000000000001', 'Olea europaea var. sylvestris'),
    ('11000000-0000-4000-8000-000000000002', 'Pinus thunbergii'),
    ('11000000-0000-4000-8000-000000000003', 'Olea europaea'),
    ('11000000-0000-4000-8000-000000000003', 'Olea europaea var. sylvestris'),
    ('11000000-0000-4000-8000-000000000005', 'Acer palmatum'),
    ('11000000-0000-4000-8000-000000000005', 'Ulmus%'),
    ('11000000-0000-4000-8000-000000000006', 'Olea europaea'),
    ('11000000-0000-4000-8000-000000000006', 'Olea europaea var. sylvestris'),
    ('11000000-0000-4000-8000-000000000007', 'Acer buergerianum'),
    ('11000000-0000-4000-8000-000000000007', 'Ulmus%'),
    ('11000000-0000-4000-8000-000000000007', 'Punica granatum'),
    ('11000000-0000-4000-8000-000000000007', 'Quercus faginea'),
    ('11000000-0000-4000-8000-000000000009', 'Quercus%')
) AS seed (rule_id, name)
JOIN care_rules r ON r.id = seed.rule_id::uuid
JOIN species s ON s.scientific_name ILIKE seed.name;

CREATE TEMPORARY TABLE care_rule_seed_products AS
SELECT seed.rule_id::uuid AS rule_id, seed.position::smallint AS position, seed.name, seed.dose,
       (SELECT p.id FROM products p WHERE p.owner_id IS NULL AND lower(p.name) = lower(seed.name) ORDER BY p.created_at, p.id LIMIT 1) AS product_id
FROM (VALUES
    ('11000000-0000-4000-8000-000000000001', 0, 'Re-cobre', '3 ml/L'),
    ('11000000-0000-4000-8000-000000000001', 1, 'Bio-Rend', '3–5 ml/L'),
    ('11000000-0000-4000-8000-000000000002', 0, 'Re-cobre', '3 ml/L'),
    ('11000000-0000-4000-8000-000000000002', 1, 'Bio-Rend', '3–5 ml/L'),
    ('11000000-0000-4000-8000-000000000003', 0, 'Re-cobre', '3 ml/L'),
    ('11000000-0000-4000-8000-000000000003', 1, 'Bio-Rend', '3–5 ml/L'),
    ('11000000-0000-4000-8000-000000000004', 0, 'Re-cobre', '2–3 ml/L'),
    ('11000000-0000-4000-8000-000000000004', 1, 'Bio-Rend', '10 ml/L'),
    ('11000000-0000-4000-8000-000000000005', 0, 'Duaxo', '5 ml/L'),
    ('11000000-0000-4000-8000-000000000006', 0, 'Duaxo', '5 ml/L'),
    ('11000000-0000-4000-8000-000000000007', 0, 'Bicarbonat potàssic', '5 g/L'),
    ('11000000-0000-4000-8000-000000000008', 0, 'Re-cobre', '3 ml/L'),
    ('11000000-0000-4000-8000-000000000009', 0, 'Duaxo', '5 ml/L')
) AS seed (rule_id, position, name, dose)
JOIN care_rules r ON r.id = seed.rule_id::uuid;

INSERT INTO care_rule_products (rule_id, position, product_id, dose)
SELECT rule_id, position, product_id, dose FROM care_rule_seed_products WHERE product_id IS NOT NULL;

UPDATE care_rules r
SET notes = btrim(missing.text || E'\n' || r.notes, E'\n')
FROM (
    SELECT rule_id, string_agg(name || ' ' || dose, ' + ' ORDER BY position) AS text
    FROM care_rule_seed_products WHERE product_id IS NULL GROUP BY rule_id
) AS missing
WHERE missing.rule_id = r.id;

UPDATE care_rules r SET method = '' WHERE NOT EXISTS (SELECT 1 FROM care_rule_products p WHERE p.rule_id = r.id);

DROP TABLE care_rule_seed_products;
