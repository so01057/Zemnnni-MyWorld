-- The review input is point lines and a concept now; the API refuses a memo (REVIEW024) and the
-- code has not read the memo column since 00005. Whatever is left in it is dropped with it: it is
-- not moved anywhere first, whether 00005 already turned it into points or not.

-- +goose Up
ALTER TABLE yu_review DROP COLUMN memo;

-- +goose Down
-- Only the column comes back, empty and nullable as 00005 left it: the dropped values are gone.
ALTER TABLE yu_review ADD COLUMN memo JSONB;
