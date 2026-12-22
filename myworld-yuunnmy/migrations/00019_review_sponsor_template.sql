-- Sponsor code templates (T-40dd): a review site's sponsor code HTML is the same for every campaign
-- but its code, so an admin registers the site's HTML once with {{code}} where the code goes, and a
-- review picks the site and gives only the code value. The API merges the two, filters the result
-- (blocks.CleanSponsorCode) and keeps it in sponsor_code_html (00012), so editing or turning off a
-- template never changes a review's code. A pasted code (no template) leaves both new columns NULL.
-- The repository is public: no site's HTML is seeded, the owner registers them on the admin screen.
-- The live names are unique; a turned-off template frees its name. The members' list path gets a
-- policy row; registering, editing and turning off sit under /admin, which the guard makes ADMIN.

-- +goose Up
CREATE TABLE yu_review_sponsor_template (
    template_id VARCHAR(26)  NOT NULL,
    name        VARCHAR(50)  NOT NULL,
    html        TEXT         NOT NULL,
    code_hint   VARCHAR(300),
    use_yn      VARCHAR(1)   NOT NULL DEFAULT 'Y',
    sort_order  INTEGER      NOT NULL DEFAULT 0,
    creator     VARCHAR(50),
    create_dt   TIMESTAMP(6),
    modifier    VARCHAR(50),
    modify_dt   TIMESTAMP(6),
    CONSTRAINT pk_yu_review_sponsor_template PRIMARY KEY (template_id),
    CONSTRAINT ck_yu_review_sponsor_template_name CHECK (char_length(btrim(name)) >= 1),
    CONSTRAINT ck_yu_review_sponsor_template_html CHECK (
        char_length(html) <= 8000 AND position('{{code}}' IN html) > 0),
    CONSTRAINT ck_yu_review_sponsor_template_use_yn CHECK (use_yn IN ('Y', 'N'))
);
CREATE UNIQUE INDEX uq_yu_review_sponsor_template_name ON yu_review_sponsor_template (name) WHERE use_yn = 'Y';

ALTER TABLE yu_review ADD COLUMN sponsor_template_id VARCHAR(26);
ALTER TABLE yu_review ADD COLUMN sponsor_code_value VARCHAR(200);
ALTER TABLE yu_review ADD CONSTRAINT fk_yu_review_sponsor_template_id
    FOREIGN KEY (sponsor_template_id) REFERENCES yu_review_sponsor_template (template_id);
ALTER TABLE yu_review ADD CONSTRAINT ck_yu_review_sponsor_template_pair CHECK (
    (sponsor_template_id IS NULL AND sponsor_code_value IS NULL)
    OR (sponsor_template_id IS NOT NULL AND sponsor_code_value IS NOT NULL AND sponsor_code_html IS NOT NULL));

INSERT INTO yu_access_policy (policy_id, path_pattern, http_method, access_level, description, use_yn, sort_order,
    creator, create_dt, modifier, modify_dt)
VALUES
    ('01jyuunnmypolicysptmpl0000', '/api/v1/yuunnmy/review/sponsor-templates/**', 'ANY', 'SERVICE_MEMBER', '협찬 코드 템플릿 목록', 'Y', 25,
     'system-migration', CURRENT_TIMESTAMP, 'system-migration', CURRENT_TIMESTAMP);

-- +goose Down
DELETE FROM yu_access_policy WHERE policy_id = '01jyuunnmypolicysptmpl0000';
ALTER TABLE yu_review DROP CONSTRAINT ck_yu_review_sponsor_template_pair;
ALTER TABLE yu_review DROP CONSTRAINT fk_yu_review_sponsor_template_id;
ALTER TABLE yu_review DROP COLUMN sponsor_code_value;
ALTER TABLE yu_review DROP COLUMN sponsor_template_id;
DROP TABLE yu_review_sponsor_template;
