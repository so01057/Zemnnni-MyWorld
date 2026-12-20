-- A review's sponsor code (T-40ba): the campaign's "blog traffic check" HTML the sponsor site gives
-- for this one review (a link around a tracking image). Each campaign has its own, so it lives on
-- the review, not on the sponsor. The API keeps only the cleaned HTML (blocks.CleanSponsorCode,
-- at most 8000 characters), and a sponsored review's draft opens with it instead of the sponsor's
-- banner. NULL is no code.

-- +goose Up
ALTER TABLE yu_review ADD COLUMN sponsor_code_html TEXT;
ALTER TABLE yu_review ADD CONSTRAINT ck_yu_review_sponsor_code_html CHECK (
    sponsor_code_html IS NULL OR char_length(sponsor_code_html) BETWEEN 1 AND 8000);

-- +goose Down
ALTER TABLE yu_review DROP CONSTRAINT ck_yu_review_sponsor_code_html;
ALTER TABLE yu_review DROP COLUMN sponsor_code_html;
