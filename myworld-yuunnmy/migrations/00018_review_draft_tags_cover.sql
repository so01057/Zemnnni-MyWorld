-- A draft's suggested tags and its cover photo (T-40da). tags is a JSON array of 0 to 20 strings,
-- [] for every draft made before it; the server cleans them (Hangul, Latin letters, digits, 2 to 20
-- each). cover_photo_id is the photo the owner picked as the post's cover, NULL when none (the blog
-- picks it then). It points at the photo row, not its file name, since the file name changes when
-- the photos are reordered; deleting the photo clears it.

-- +goose Up
ALTER TABLE yu_review_draft ADD COLUMN tags JSONB NOT NULL DEFAULT '[]'::jsonb;
ALTER TABLE yu_review_draft ADD CONSTRAINT ck_yu_review_draft_tags CHECK (
    jsonb_typeof(tags) = 'array' AND jsonb_array_length(tags) <= 20);
ALTER TABLE yu_review_draft ADD COLUMN cover_photo_id VARCHAR(26);
ALTER TABLE yu_review_draft ADD CONSTRAINT fk_yu_review_draft_cover_photo_id FOREIGN KEY (cover_photo_id)
    REFERENCES yu_review_photo (photo_id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE yu_review_draft DROP CONSTRAINT fk_yu_review_draft_cover_photo_id;
ALTER TABLE yu_review_draft DROP COLUMN cover_photo_id;
ALTER TABLE yu_review_draft DROP CONSTRAINT ck_yu_review_draft_tags;
ALTER TABLE yu_review_draft DROP COLUMN tags;
