ALTER TABLE posts
    ADD COLUMN category VARCHAR(255) NOT NULL DEFAULT 'uncategorized';

ALTER TABLE posts
    ADD CONSTRAINT posts_category_slug_check
    CHECK (category ~ '^[a-z0-9]+(-[a-z0-9]+)*$');

CREATE INDEX posts_category_idx ON posts (category);
