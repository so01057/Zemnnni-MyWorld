-- A review can become a vlog post (T-128): post_type says which kind of post its drafts are, REVIEW
-- for every review made before. A vlog has places, the ones visited in order (none to ten, each like
-- place), instead of place; a store review's list is empty. taken_at is when the camera says a photo
-- was taken, by its own clock with no zone, read from the file at upload; it is NULL when the file
-- does not say and for photos uploaded before. The location in a photo file is never read.
-- Going down, a vlog stays as a store review with the first of its places; the others are lost.

-- +goose Up
ALTER TABLE yu_review ADD COLUMN post_type VARCHAR(10) NOT NULL DEFAULT 'REVIEW';
ALTER TABLE yu_review ADD COLUMN places JSONB NOT NULL DEFAULT '[]'::jsonb;
ALTER TABLE yu_review ADD CONSTRAINT ck_yu_review_post_type CHECK (post_type IN ('REVIEW', 'VLOG'));
ALTER TABLE yu_review ADD CONSTRAINT ck_yu_review_places CHECK (
    CASE WHEN jsonb_typeof(places) = 'array' THEN jsonb_array_length(places) <= 10 ELSE FALSE END);
ALTER TABLE yu_review_photo ADD COLUMN taken_at TIMESTAMP;

-- +goose Down
UPDATE yu_review SET place = places->0 WHERE place IS NULL AND jsonb_array_length(places) > 0;
ALTER TABLE yu_review_photo DROP COLUMN taken_at;
ALTER TABLE yu_review DROP CONSTRAINT ck_yu_review_places;
ALTER TABLE yu_review DROP CONSTRAINT ck_yu_review_post_type;
ALTER TABLE yu_review DROP COLUMN places;
ALTER TABLE yu_review DROP COLUMN post_type;
