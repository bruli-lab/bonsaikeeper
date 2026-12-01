UPDATE trees SET source = 'other' WHERE source IN ('hobbyist', 'online');

ALTER TABLE trees
    DROP CONSTRAINT trees_source_known,
    ADD CONSTRAINT trees_source_known CHECK (source IN ('', 'nursery', 'yamadori', 'cutting', 'seed', 'gift', 'other'));
