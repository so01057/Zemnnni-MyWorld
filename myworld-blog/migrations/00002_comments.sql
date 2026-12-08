-- Comments and one level of replies (design doc §2.1, §6). Anyone can comment: anonymous
-- comments carry a bcrypt password hash, signed-in comments carry the user id.
-- IPs are never stored raw: ip_hash is a salted hash, cleared after 30 days.

-- +goose Up
CREATE TABLE bl_comment_status (
    status_code VARCHAR(20) NOT NULL,
    name        VARCHAR(50) NOT NULL,
    sort_order  INTEGER     NOT NULL DEFAULT 0,
    use_yn      CHAR(1)     NOT NULL DEFAULT 'Y',
    creator     VARCHAR(50),
    create_dt   TIMESTAMP(6),
    modifier    VARCHAR(50),
    modify_dt   TIMESTAMP(6),
    CONSTRAINT pk_bl_comment_status PRIMARY KEY (status_code),
    CONSTRAINT ck_bl_comment_status_use_yn CHECK (use_yn IN ('Y', 'N'))
);

INSERT INTO bl_comment_status (status_code, name, sort_order, creator, create_dt) VALUES
    ('SHOWN',  '공개', 1, 'system-migration', CURRENT_TIMESTAMP),
    ('HELD',   '보류', 2, 'system-migration', CURRENT_TIMESTAMP),
    ('HIDDEN', '숨김', 3, 'system-migration', CURRENT_TIMESTAMP);

CREATE TABLE bl_comment (
    comment_id     VARCHAR(26)  NOT NULL,
    post_id        VARCHAR(26)  NOT NULL,
    parent_id      VARCHAR(26),
    author_user_id VARCHAR(26),
    author_name    VARCHAR(30)  NOT NULL,
    password_hash  VARCHAR(100),
    ip_hash        CHAR(64),
    body           TEXT         NOT NULL,
    status_code    VARCHAR(20)  NOT NULL DEFAULT 'SHOWN',
    deleted_yn     CHAR(1)      NOT NULL DEFAULT 'N',
    creator        VARCHAR(50),
    create_dt      TIMESTAMP(6) NOT NULL,
    modifier       VARCHAR(50),
    modify_dt      TIMESTAMP(6),
    CONSTRAINT pk_bl_comment PRIMARY KEY (comment_id),
    CONSTRAINT fk_bl_comment_post_id FOREIGN KEY (post_id) REFERENCES bl_post (post_id),
    CONSTRAINT fk_bl_comment_parent_id FOREIGN KEY (parent_id) REFERENCES bl_comment (comment_id),
    CONSTRAINT fk_bl_comment_status_code FOREIGN KEY (status_code) REFERENCES bl_comment_status (status_code),
    CONSTRAINT ck_bl_comment_deleted_yn CHECK (deleted_yn IN ('Y', 'N')),
    CONSTRAINT ck_bl_comment_author CHECK (author_user_id IS NOT NULL OR password_hash IS NOT NULL)
);

CREATE INDEX idx_bl_comment_post_id ON bl_comment (post_id, create_dt);
CREATE INDEX idx_bl_comment_parent_id ON bl_comment (parent_id);
CREATE INDEX idx_bl_comment_author_user_id ON bl_comment (author_user_id);
CREATE INDEX idx_bl_comment_ip_hash ON bl_comment (ip_hash, create_dt);

-- +goose Down
DROP TABLE bl_comment;
DROP TABLE bl_comment_status;
