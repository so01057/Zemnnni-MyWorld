-- A photo's analysis (T-40bk): before the writer runs, a cheap multimodal model reads each photo
-- once and the server keeps its kind, dish, confidence, score and one line (and, for a menu board,
-- the names and prices written on it) as JSON. analysis_at is when that was done; a photo with
-- none is read at the next draft or on POST .../photos/analyze. The prompt and the answer text are
-- never kept. kind_override and use_override are the owner's word: the kind they set wins over the
-- analysis, and IN or OUT says whether the photo goes into the draft (NULL leaves it to the server).

-- +goose Up
ALTER TABLE yu_review_photo ADD COLUMN analysis JSONB;
ALTER TABLE yu_review_photo ADD COLUMN analysis_at TIMESTAMP;
ALTER TABLE yu_review_photo ADD COLUMN kind_override VARCHAR(20);
ALTER TABLE yu_review_photo ADD COLUMN use_override VARCHAR(3);
ALTER TABLE yu_review_photo ADD CONSTRAINT ck_yu_review_photo_kind_override CHECK (
    kind_override IS NULL OR kind_override IN ('exterior', 'interior', 'menuboard', 'food', 'other'));
ALTER TABLE yu_review_photo ADD CONSTRAINT ck_yu_review_photo_use_override CHECK (
    use_override IS NULL OR use_override IN ('IN', 'OUT'));

-- +goose Down
ALTER TABLE yu_review_photo DROP CONSTRAINT ck_yu_review_photo_use_override;
ALTER TABLE yu_review_photo DROP CONSTRAINT ck_yu_review_photo_kind_override;
ALTER TABLE yu_review_photo DROP COLUMN use_override;
ALTER TABLE yu_review_photo DROP COLUMN kind_override;
ALTER TABLE yu_review_photo DROP COLUMN analysis_at;
ALTER TABLE yu_review_photo DROP COLUMN analysis;
