DROP INDEX IF EXISTS posts_category_idx;

ALTER TABLE posts DROP CONSTRAINT IF EXISTS posts_category_slug_check;
ALTER TABLE posts DROP COLUMN IF EXISTS category;
