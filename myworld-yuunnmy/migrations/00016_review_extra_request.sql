-- A review's extra request to the writer (T-40bi): free text the owner adds for this one review,
-- apart from the concept, such as a fact to look up or a point to stress. The writer follows it
-- inside its rules and the editor reports whether it was followed. NULL is no request; the API
-- trims it and keeps 1 to 1000 characters.

-- +goose Up
ALTER TABLE yu_review ADD COLUMN extra_request TEXT;
ALTER TABLE yu_review ADD CONSTRAINT ck_yu_review_extra_request CHECK (
    extra_request IS NULL OR char_length(extra_request) BETWEEN 1 AND 1000);

-- +goose Down
ALTER TABLE yu_review DROP CONSTRAINT ck_yu_review_extra_request;
ALTER TABLE yu_review DROP COLUMN extra_request;
