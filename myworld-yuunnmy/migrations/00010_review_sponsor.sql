-- Sponsors of a review (T-40ao): the site that gave the meal, with its link and banner. A sponsored
-- review that picks one opens with the sponsor's banner (image and link) and its notice. Banners and
-- links differ from blogger to blogger, so they are not in the repository: an admin registers them
-- here and uploads the banner to the review bucket under sponsors/{sponsorId}/banner-<ULID>.
-- sponsor_text is the sponsor's own notice; a review's own sponsor_text still comes first, and with
-- neither the default notice is used. The two seed rows are names only, with no link or banner.

-- +goose Up
CREATE TABLE yu_review_sponsor (
    sponsor_id          VARCHAR(26)  NOT NULL,
    name                VARCHAR(50)  NOT NULL,
    link_url            VARCHAR(500),
    banner_object_key   VARCHAR(200),
    banner_content_type VARCHAR(50),
    banner_size         BIGINT,
    sponsor_text        VARCHAR(300),
    sort_order          INTEGER      NOT NULL,
    active_yn           VARCHAR(1)   NOT NULL DEFAULT 'Y',
    creator             VARCHAR(50),
    create_dt           TIMESTAMP(6),
    modifier            VARCHAR(50),
    modify_dt           TIMESTAMP(6),
    CONSTRAINT pk_yu_review_sponsor PRIMARY KEY (sponsor_id),
    CONSTRAINT uq_yu_review_sponsor_name UNIQUE (name),
    CONSTRAINT ck_yu_review_sponsor_name CHECK (char_length(btrim(name)) >= 1),
    CONSTRAINT ck_yu_review_sponsor_link_url CHECK (link_url IS NULL OR link_url ~* '^https?://'),
    CONSTRAINT ck_yu_review_sponsor_banner CHECK (
        (banner_object_key IS NULL AND banner_content_type IS NULL AND banner_size IS NULL)
        OR (banner_object_key IS NOT NULL AND banner_content_type IS NOT NULL AND banner_size > 0)),
    CONSTRAINT ck_yu_review_sponsor_active_yn CHECK (active_yn IN ('Y', 'N'))
);

INSERT INTO yu_review_sponsor (sponsor_id, name, sort_order, active_yn, creator, create_dt, modifier, modify_dt)
VALUES
    ('01jyuunnmysponsor000000001', '데일리뷰', 1, 'Y', 'system-migration', CURRENT_TIMESTAMP, 'system-migration', CURRENT_TIMESTAMP),
    ('01jyuunnmysponsor000000002', '강남맛집', 2, 'Y', 'system-migration', CURRENT_TIMESTAMP, 'system-migration', CURRENT_TIMESTAMP);

ALTER TABLE yu_review ADD COLUMN sponsor_id VARCHAR(26);
ALTER TABLE yu_review ADD CONSTRAINT fk_yu_review_sponsor_id FOREIGN KEY (sponsor_id) REFERENCES yu_review_sponsor (sponsor_id);

-- The active sponsors and their banners are for members to pick and paste. Registering, editing
-- and uploading banners sit under /admin, which the guard turns into ADMIN whatever the rows say.
INSERT INTO yu_access_policy (policy_id, path_pattern, http_method, access_level, description, use_yn, sort_order,
    creator, create_dt, modifier, modify_dt)
VALUES
    ('01jyuunnmypolicysponsor000', '/api/v1/yuunnmy/review/sponsors/**', 'ANY', 'SERVICE_MEMBER', '협찬처 목록·배너', 'Y', 24,
     'system-migration', CURRENT_TIMESTAMP, 'system-migration', CURRENT_TIMESTAMP);

-- +goose Down
DELETE FROM yu_access_policy WHERE policy_id = '01jyuunnmypolicysponsor000';
ALTER TABLE yu_review DROP CONSTRAINT fk_yu_review_sponsor_id;
ALTER TABLE yu_review DROP COLUMN sponsor_id;
DROP TABLE yu_review_sponsor;
