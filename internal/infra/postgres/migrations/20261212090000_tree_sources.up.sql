ALTER TABLE trees
    DROP CONSTRAINT trees_source_known,
    ADD CONSTRAINT trees_source_known CHECK (source IN ('', 'nursery', 'hobbyist', 'online', 'yamadori', 'cutting', 'seed', 'gift', 'other'));
