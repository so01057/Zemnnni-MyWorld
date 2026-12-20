-- Closes a hole in 00010's ck_yu_review_sponsor_banner: banner_size > 0 is NULL, not false, when
-- banner_size is NULL, so a row with a banner key and type but no size passed. The API never writes
-- such a row and the two seeds have no banner, so up first refuses to run if one exists instead of
-- guessing a size or dropping the banner: an operator fixes the row and runs it again.

-- +goose Up
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM yu_review_sponsor
               WHERE banner_object_key IS NOT NULL AND banner_size IS NULL) THEN
        RAISE EXCEPTION 'yu_review_sponsor has a banner without banner_size: fix those rows before 00011';
    END IF;
END
$$;
-- +goose StatementEnd

ALTER TABLE yu_review_sponsor DROP CONSTRAINT ck_yu_review_sponsor_banner;
ALTER TABLE yu_review_sponsor ADD CONSTRAINT ck_yu_review_sponsor_banner CHECK (
    (banner_object_key IS NULL AND banner_content_type IS NULL AND banner_size IS NULL)
    OR (banner_object_key IS NOT NULL AND banner_content_type IS NOT NULL
        AND banner_size IS NOT NULL AND banner_size > 0));

-- +goose Down
ALTER TABLE yu_review_sponsor DROP CONSTRAINT ck_yu_review_sponsor_banner;
ALTER TABLE yu_review_sponsor ADD CONSTRAINT ck_yu_review_sponsor_banner CHECK (
    (banner_object_key IS NULL AND banner_content_type IS NULL AND banner_size IS NULL)
    OR (banner_object_key IS NOT NULL AND banner_content_type IS NOT NULL AND banner_size > 0));
