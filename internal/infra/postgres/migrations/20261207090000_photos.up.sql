CREATE TABLE photos (
    id         uuid        PRIMARY KEY,
    owner_id   uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    tree_id    uuid        REFERENCES trees (id) ON DELETE CASCADE,
    product_id uuid        REFERENCES products (id) ON DELETE CASCADE,
    format     text        NOT NULL,
    width      integer     NOT NULL,
    height     integer     NOT NULL,
    size_bytes bigint      NOT NULL,
    taken_on   date        NOT NULL,
    caption    text        NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT photos_one_subject CHECK ((tree_id IS NULL) <> (product_id IS NULL)),
    CONSTRAINT photos_format_known CHECK (format IN ('jpeg', 'png', 'webp')),
    CONSTRAINT photos_size_positive CHECK (width > 0 AND height > 0 AND size_bytes > 0),
    CONSTRAINT photos_caption_length CHECK (char_length(caption) <= 300)
);

CREATE INDEX photos_tree_idx ON photos (tree_id, taken_on DESC, created_at DESC) WHERE tree_id IS NOT NULL;
CREATE UNIQUE INDEX photos_product_label_idx ON photos (product_id) WHERE product_id IS NOT NULL;
CREATE INDEX photos_owner_id_idx ON photos (owner_id);

ALTER TABLE trees ADD COLUMN cover_photo_id uuid CONSTRAINT trees_cover_photo_id_fkey REFERENCES photos (id) ON DELETE SET NULL;
