-- The key a screen gives one "make this review" request (T-128m): the same key from the same owner
-- makes one review however often it comes, also at the same time. NULL is a request without a key,
-- and the index leaves those rows out, so they repeat freely. The API checks the key (16 to 64
-- letters, digits, _ or -) and never returns it. Deleting the review frees its key.

-- +goose Up
ALTER TABLE yu_review ADD COLUMN request_key VARCHAR(64);
CREATE UNIQUE INDEX uq_yu_review_owner_user_id_request_key ON yu_review (owner_user_id, request_key) WHERE request_key IS NOT NULL;

-- +goose Down
DROP INDEX uq_yu_review_owner_user_id_request_key;
ALTER TABLE yu_review DROP COLUMN request_key;
