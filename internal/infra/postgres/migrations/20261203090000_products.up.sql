CREATE TABLE products (
    id           uuid        PRIMARY KEY,
    owner_id     uuid        REFERENCES users (id) ON DELETE CASCADE,
    name         text        NOT NULL,
    brand        text        NOT NULL DEFAULT '',
    product_type text        NOT NULL,
    composition  text        NOT NULL DEFAULT '',
    description  text        NOT NULL DEFAULT '',
    dose         text        NOT NULL DEFAULT '',
    methods      text[]      NOT NULL,
    created_at   timestamptz NOT NULL,
    updated_at   timestamptz NOT NULL,
    CONSTRAINT products_name_length CHECK (char_length(btrim(name)) BETWEEN 1 AND 80),
    CONSTRAINT products_brand_length CHECK (char_length(brand) <= 80),
    CONSTRAINT products_composition_length CHECK (char_length(composition) <= 500),
    CONSTRAINT products_description_length CHECK (char_length(description) <= 2000),
    CONSTRAINT products_dose_length CHECK (char_length(dose) <= 80),
    CONSTRAINT products_type_known CHECK (product_type IN ('fungicide', 'insecticide', 'acaricide', 'fertilizer', 'biostimulant', 'other')),
    CONSTRAINT products_methods_known CHECK (
        cardinality(methods) >= 1 AND methods <@ ARRAY['spray', 'watering', 'granules', 'other']::text[]
    )
);

CREATE UNIQUE INDEX products_name_key
    ON products (coalesce(owner_id, '00000000-0000-0000-0000-000000000000'::uuid), lower(name), lower(brand));
CREATE INDEX products_owner_id_idx ON products (owner_id);

CREATE TABLE user_products (
    user_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    product_id  uuid        NOT NULL REFERENCES products (id) ON DELETE RESTRICT,
    selected_at timestamptz NOT NULL,
    PRIMARY KEY (user_id, product_id)
);

CREATE INDEX user_products_product_id_idx ON user_products (product_id);
