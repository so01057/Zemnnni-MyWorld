-- Blog drafts the service brings in from merged PRs (package draftimport). A worker leaves the
-- draft as a PR comment that starts with <!-- myworld-blog-draft -->; once the PR is merged the
-- service saves it to bl_post as a DRAFT and records it here. One row per PR: a PR is saved
-- once, and a later comment edit or the owner's own edits never write the post again.
-- bl_draft_import_cursor keeps where the next read of the GitHub comment list starts.

-- +goose Up
CREATE TABLE bl_draft_import_status (
    status_code VARCHAR(20) NOT NULL,
    name        VARCHAR(50) NOT NULL,
    sort_order  INTEGER     NOT NULL DEFAULT 0,
    use_yn      CHAR(1)     NOT NULL DEFAULT 'Y',
    creator     VARCHAR(50),
    create_dt   TIMESTAMP(6),
    modifier    VARCHAR(50),
    modify_dt   TIMESTAMP(6),
    CONSTRAINT pk_bl_draft_import_status PRIMARY KEY (status_code),
    CONSTRAINT ck_bl_draft_import_status_use_yn CHECK (use_yn IN ('Y', 'N'))
);

INSERT INTO bl_draft_import_status (status_code, name, sort_order, creator, create_dt) VALUES
    ('WAITING', '머지 기다림', 1, 'system-migration', CURRENT_TIMESTAMP),
    ('SAVED',   '초안 저장',   2, 'system-migration', CURRENT_TIMESTAMP),
    ('EXISTS',  '이미 있음',   3, 'system-migration', CURRENT_TIMESTAMP),
    ('INVALID', '검사 걸림',   4, 'system-migration', CURRENT_TIMESTAMP),
    ('CLOSED',  '머지 없이 닫힘', 5, 'system-migration', CURRENT_TIMESTAMP);

CREATE TABLE bl_draft_import (
    draft_import_id    VARCHAR(26)   NOT NULL,
    pr_number          INTEGER       NOT NULL,
    comment_id         BIGINT        NOT NULL,
    comment_create_dt  TIMESTAMP(6)  NOT NULL,
    comment_update_dt  TIMESTAMP(6)  NOT NULL,
    comment_body       TEXT          NOT NULL,
    status_code        VARCHAR(20)   NOT NULL,
    reason             VARCHAR(1000),
    post_id            VARCHAR(26),
    creator            VARCHAR(50),
    create_dt          TIMESTAMP(6),
    modifier           VARCHAR(50),
    modify_dt          TIMESTAMP(6),
    CONSTRAINT pk_bl_draft_import PRIMARY KEY (draft_import_id),
    CONSTRAINT uk_bl_draft_import_pr_number UNIQUE (pr_number),
    CONSTRAINT fk_bl_draft_import_status_code FOREIGN KEY (status_code)
        REFERENCES bl_draft_import_status (status_code),
    CONSTRAINT fk_bl_draft_import_post_id FOREIGN KEY (post_id)
        REFERENCES bl_post (post_id) ON DELETE SET NULL
);

CREATE INDEX idx_bl_draft_import_status_code ON bl_draft_import (status_code, pr_number);

CREATE TABLE bl_draft_import_cursor (
    cursor_key VARCHAR(50)  NOT NULL,
    since_dt   TIMESTAMP(6) NOT NULL,
    creator    VARCHAR(50),
    create_dt  TIMESTAMP(6),
    modifier   VARCHAR(50),
    modify_dt  TIMESTAMP(6),
    CONSTRAINT pk_bl_draft_import_cursor PRIMARY KEY (cursor_key)
);

-- +goose Down
DROP TABLE IF EXISTS bl_draft_import_cursor;
DROP TABLE IF EXISTS bl_draft_import;
DROP TABLE IF EXISTS bl_draft_import_status;
