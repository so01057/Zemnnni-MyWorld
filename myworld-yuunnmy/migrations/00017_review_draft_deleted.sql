-- A draft version the owner deleted (T-40cy). The row stays so the version number is never used
-- again (the next version is max(version) + 1) and a later version's feedback chain, which follows
-- editor_report.ownerFeedback.fromVersion back, does not break: deleting empties the title, the
-- blocks and the report except ownerFeedback. Every read the API and the screens make skips a row
-- with deleted_yn Y; only the chain and the next number see it. Only a DRAFT version is deleted.

-- +goose Up
ALTER TABLE yu_review_draft ADD COLUMN deleted_yn VARCHAR(1) NOT NULL DEFAULT 'N';
ALTER TABLE yu_review_draft ADD CONSTRAINT ck_yu_review_draft_deleted_yn CHECK (deleted_yn IN ('Y', 'N'));
ALTER TABLE yu_review_draft ADD CONSTRAINT ck_yu_review_draft_deleted_status CHECK (deleted_yn = 'N' OR status = 'DRAFT');

-- +goose Down
-- Code before this column cannot hide a deleted version, so its emptied row would show as a blank
-- version: the rows the owner already deleted go. Every other row stays as it was.
DELETE FROM yu_review_draft WHERE deleted_yn = 'Y';
ALTER TABLE yu_review_draft DROP CONSTRAINT ck_yu_review_draft_deleted_status;
ALTER TABLE yu_review_draft DROP CONSTRAINT ck_yu_review_draft_deleted_yn;
ALTER TABLE yu_review_draft DROP COLUMN deleted_yn;
