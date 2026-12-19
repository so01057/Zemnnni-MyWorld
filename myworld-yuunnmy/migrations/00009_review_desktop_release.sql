-- Builds of the desktop app the blog owner runs (T-40p). The repository is public, so the zip is not
-- on GitHub Releases: ops puts it in the review bucket under desktop/autopost/<version>/<file_name>,
-- an admin registers it here with its size and SHA-256 (checked against the bucket), and members
-- download it through the service. One release is active, the one members get as latest; turning
-- an older one back on is how a bad build is rolled back.
-- version follows the app version rule of the save reports (yu_review_save_result.app_version).

-- +goose Up
CREATE TABLE yu_review_desktop_release (
    release_id VARCHAR(26)  NOT NULL,
    version    VARCHAR(30)  NOT NULL,
    file_name  VARCHAR(100) NOT NULL,
    object_key VARCHAR(200) NOT NULL,
    byte_size  BIGINT       NOT NULL,
    sha256     VARCHAR(64)  NOT NULL,
    note       VARCHAR(500),
    active_yn  VARCHAR(1)   NOT NULL DEFAULT 'N',
    creator    VARCHAR(50),
    create_dt  TIMESTAMP(6),
    modifier   VARCHAR(50),
    modify_dt  TIMESTAMP(6),
    CONSTRAINT pk_yu_review_desktop_release PRIMARY KEY (release_id),
    CONSTRAINT uq_yu_review_desktop_release_version UNIQUE (version),
    CONSTRAINT uq_yu_review_desktop_release_object_key UNIQUE (object_key),
    CONSTRAINT ck_yu_review_desktop_release_byte_size CHECK (byte_size > 0),
    CONSTRAINT ck_yu_review_desktop_release_sha256 CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    CONSTRAINT ck_yu_review_desktop_release_active_yn CHECK (active_yn IN ('Y', 'N'))
);

-- At most one active release.
CREATE UNIQUE INDEX uq_yu_review_desktop_release_active ON yu_review_desktop_release (active_yn) WHERE active_yn = 'Y';

-- The latest release and its file are for members. Registering and listing sit under /admin,
-- which the guard turns into ADMIN whatever the rows say, so they need no row.
INSERT INTO yu_access_policy (policy_id, path_pattern, http_method, access_level, description, use_yn, sort_order,
    creator, create_dt, modifier, modify_dt)
VALUES
    ('01jyuunnmypolicydesktop000', '/api/v1/yuunnmy/review/desktop-releases/**', 'ANY', 'SERVICE_MEMBER', '데스크톱 앱 최신본·내려받기', 'Y', 23,
     'system-migration', CURRENT_TIMESTAMP, 'system-migration', CURRENT_TIMESTAMP);

-- +goose Down
DELETE FROM yu_access_policy WHERE policy_id = '01jyuunnmypolicydesktop000';
DROP TABLE yu_review_desktop_release;
