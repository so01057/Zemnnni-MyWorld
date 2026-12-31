-- Who decided a draft's cover photo (T-40dw). AUTO is the server's pick, the best photo of the main
-- dish; OWNER is the owner's, also when they took the cover off (cover_photo_id is then NULL). NULL
-- is nobody: no dish photo to pick, the photo left the post, or a draft made before this. Every
-- cover there is now was picked by the owner. Down drops the column alone and keeps the covers.

-- +goose Up
ALTER TABLE yu_review_draft ADD COLUMN cover_by TEXT;
UPDATE yu_review_draft SET cover_by = 'OWNER' WHERE cover_photo_id IS NOT NULL;
ALTER TABLE yu_review_draft ADD CONSTRAINT ck_yu_review_draft_cover_by CHECK (
    cover_by IS NULL OR cover_by IN ('AUTO', 'OWNER'));

-- +goose Down
ALTER TABLE yu_review_draft DROP CONSTRAINT ck_yu_review_draft_cover_by;
ALTER TABLE yu_review_draft DROP COLUMN cover_by;
