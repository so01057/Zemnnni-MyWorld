-- Posts are written in the database now, not in blog/posts. A post has a status from the
-- bl_post_status code table: DRAFT (being written, no date yet), PUBLISHED (public), HIDDEN
-- (taken down, kept). Only PUBLISHED posts reach the public API. bl_post.use_yn is no longer
-- read; it stays until blog/posts and its sync are removed, then goes in a later migration.

-- +goose Up
CREATE TABLE IF NOT EXISTS bl_post_status (
    status_code VARCHAR(20) NOT NULL,
    name        VARCHAR(50) NOT NULL,
    sort_order  INTEGER     NOT NULL DEFAULT 0,
    use_yn      CHAR(1)     NOT NULL DEFAULT 'Y',
    creator     VARCHAR(50),
    create_dt   TIMESTAMP(6),
    modifier    VARCHAR(50),
    modify_dt   TIMESTAMP(6),
    CONSTRAINT pk_bl_post_status PRIMARY KEY (status_code),
    CONSTRAINT ck_bl_post_status_use_yn CHECK (use_yn IN ('Y', 'N'))
);

INSERT INTO bl_post_status (status_code, name, sort_order, creator, create_dt) VALUES
    ('DRAFT',     '초안', 1, 'system-migration', CURRENT_TIMESTAMP),
    ('PUBLISHED', '공개', 2, 'system-migration', CURRENT_TIMESTAMP),
    ('HIDDEN',    '숨김', 3, 'system-migration', CURRENT_TIMESTAMP)
ON CONFLICT (status_code) DO NOTHING;

ALTER TABLE bl_post ADD COLUMN IF NOT EXISTS status_code VARCHAR(20);
UPDATE bl_post SET status_code = CASE WHEN use_yn = 'Y' THEN 'PUBLISHED' ELSE 'HIDDEN' END
 WHERE status_code IS NULL;
ALTER TABLE bl_post ALTER COLUMN status_code SET DEFAULT 'DRAFT';
ALTER TABLE bl_post ALTER COLUMN status_code SET NOT NULL;
ALTER TABLE bl_post ADD CONSTRAINT fk_bl_post_status_code
    FOREIGN KEY (status_code) REFERENCES bl_post_status (status_code);

ALTER TABLE bl_post ALTER COLUMN publish_date DROP NOT NULL;
ALTER TABLE bl_post ALTER COLUMN source_dir DROP NOT NULL;
ALTER TABLE bl_post ADD CONSTRAINT ck_bl_post_publish_date
    CHECK (status_code <> 'PUBLISHED' OR publish_date IS NOT NULL);

CREATE INDEX IF NOT EXISTS idx_bl_post_status_code ON bl_post (status_code, publish_date DESC);

-- +goose Down
DROP INDEX IF EXISTS idx_bl_post_status_code;
ALTER TABLE bl_post DROP CONSTRAINT IF EXISTS ck_bl_post_publish_date;
UPDATE bl_post SET use_yn = CASE WHEN status_code = 'PUBLISHED' THEN 'Y' ELSE 'N' END;
UPDATE bl_post SET publish_date = CURRENT_DATE WHERE publish_date IS NULL;
ALTER TABLE bl_post ALTER COLUMN publish_date SET NOT NULL;
UPDATE bl_post SET source_dir = '' WHERE source_dir IS NULL;
ALTER TABLE bl_post ALTER COLUMN source_dir SET NOT NULL;
ALTER TABLE bl_post DROP CONSTRAINT IF EXISTS fk_bl_post_status_code;
ALTER TABLE bl_post DROP COLUMN IF EXISTS status_code;
DROP TABLE IF EXISTS bl_post_status;
