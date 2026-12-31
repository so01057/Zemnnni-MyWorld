-- The photo the server picked as a draft's cover, or the one the owner took off (T-40dw). Who decided
-- the cover is read by comparing it with cover_photo_id: the same is the server's pick; a cover that
-- differs, or has nothing here, is the owner's; no cover with a photo here was taken off by the owner;
-- both NULL is nobody. So every cover there is now reads as the owner's with nothing to fill in, and
-- so does one written by a server that does not know this column.
-- No foreign key on purpose: when a photo the owner took off is deleted later, its id has to stay
-- here, or the draft would read as undecided and get a cover again.
-- Down drops the column alone and keeps the covers.

-- +goose Up
ALTER TABLE yu_review_draft ADD COLUMN auto_cover_photo_id VARCHAR(26);

-- +goose Down
ALTER TABLE yu_review_draft DROP COLUMN auto_cover_photo_id;
