-- A review site gives one sponsor code HTML for every campaign (T-139a, the owner's decision of
-- 2026-12-27), so a template is only a name and that HTML: no {{code}} placeholder and no code value.
-- A review made from a template keeps the template's id and the filtered HTML; sponsor_code_value is
-- NULL for it and stays only for the reviews made before. A value without a template is still refused.
-- Live templates that hold {{code}} are turned off, not deleted: used as they are, their links would
-- be broken. An admin registers the site's HTML again. Reviews made from them keep their code.
-- Going down deletes nothing, so the 00019 checks come back NOT VALID: they hold for rows written
-- from then on, not for the rows already there. What does not fit after going down:
--   - a review made from a template without a code value refuses every UPDATE until its code is
--     pasted again or cleared (that empties the template id)
--   - if such a review was generating a draft when this went down, the one UPDATE that closes every
--     interrupted draft when the server starts is refused as a whole, so other reviews' drafts stay
--     "generating" too, until that review's code is pasted again or cleared
--   - a template without {{code}} refuses every UPDATE, turning it off too, until its HTML has one
--   - the templates turned off here stay off, since nothing tells them from those an admin turned off

-- +goose Up
ALTER TABLE yu_review_sponsor_template DROP CONSTRAINT ck_yu_review_sponsor_template_html;
ALTER TABLE yu_review_sponsor_template ADD CONSTRAINT ck_yu_review_sponsor_template_html CHECK (
    char_length(html) <= 8000 AND char_length(btrim(html)) >= 1);
ALTER TABLE yu_review DROP CONSTRAINT ck_yu_review_sponsor_template_pair;
ALTER TABLE yu_review ADD CONSTRAINT ck_yu_review_sponsor_template_pair CHECK (
    (sponsor_template_id IS NULL AND sponsor_code_value IS NULL)
    OR (sponsor_template_id IS NOT NULL AND sponsor_code_html IS NOT NULL));
UPDATE yu_review_sponsor_template SET use_yn = 'N', modifier = 'system-migration',
    modify_dt = CURRENT_TIMESTAMP AT TIME ZONE 'Asia/Seoul'
WHERE use_yn = 'Y' AND position('{{code}}' IN html) > 0;

-- +goose Down
ALTER TABLE yu_review DROP CONSTRAINT ck_yu_review_sponsor_template_pair;
ALTER TABLE yu_review ADD CONSTRAINT ck_yu_review_sponsor_template_pair CHECK (
    (sponsor_template_id IS NULL AND sponsor_code_value IS NULL)
    OR (sponsor_template_id IS NOT NULL AND sponsor_code_value IS NOT NULL AND sponsor_code_html IS NOT NULL)) NOT VALID;
ALTER TABLE yu_review_sponsor_template DROP CONSTRAINT ck_yu_review_sponsor_template_html;
ALTER TABLE yu_review_sponsor_template ADD CONSTRAINT ck_yu_review_sponsor_template_html CHECK (
    char_length(html) <= 8000 AND position('{{code}}' IN html) > 0) NOT VALID;
