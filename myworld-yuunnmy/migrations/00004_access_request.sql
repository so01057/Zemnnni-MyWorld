-- Access requests: a signed-in user asks to use yuunnmy, and an admin approves before the user
-- becomes a member. One row per user; asking again after a rejection or a revoke reopens it.
-- status is a short fixed list only this service reads, so a CHECK holds it, as in 00001 and 00003.
-- note is what the applicant wrote about themselves; a member that joined before this table
-- existed and is then revoked gets a row without one, so it may be NULL.

-- +goose Up
CREATE TABLE yu_access_request (
    request_id VARCHAR(26)  NOT NULL,
    user_id    VARCHAR(26)  NOT NULL,
    note       VARCHAR(100),
    status     VARCHAR(10)  NOT NULL DEFAULT 'PENDING',
    decided_by VARCHAR(26),
    decided_at TIMESTAMP(6),
    creator    VARCHAR(50),
    create_dt  TIMESTAMP(6),
    modifier   VARCHAR(50),
    modify_dt  TIMESTAMP(6),
    CONSTRAINT pk_yu_access_request PRIMARY KEY (request_id),
    CONSTRAINT uq_yu_access_request_user_id UNIQUE (user_id),
    CONSTRAINT ck_yu_access_request_status CHECK (status IN ('PENDING', 'APPROVED', 'REJECTED', 'REVOKED'))
);

-- The admin list filters by status, newest first.
CREATE INDEX idx_yu_access_request_status ON yu_access_request (status, modify_dt DESC);

-- Asking and reading one's own request need only a sign-in. The admin half also has an /admin
-- segment, which the guard turns into ADMIN whatever the rows say; its own row says the same and
-- sorts first so the broader row never matches it.
INSERT INTO yu_access_policy (policy_id, path_pattern, http_method, access_level, description, use_yn, sort_order,
    creator, create_dt, modifier, modify_dt)
VALUES
    ('01jyuunnmypolicyaccessadm0', '/api/v1/yuunnmy/access/admin/**', 'ANY', 'ADMIN', '사용 신청 승인·거절·정회원 취소', 'Y', 4,
     'system-migration', CURRENT_TIMESTAMP, 'system-migration', CURRENT_TIMESTAMP),
    ('01jyuunnmypolicyaccess0000', '/api/v1/yuunnmy/access/**', 'ANY', 'AUTHENTICATED', '사용 신청·내 신청 상태', 'Y', 5,
     'system-migration', CURRENT_TIMESTAMP, 'system-migration', CURRENT_TIMESTAMP);

-- +goose Down
DELETE FROM yu_access_policy WHERE policy_id IN ('01jyuunnmypolicyaccessadm0', '01jyuunnmypolicyaccess0000');
DROP TABLE yu_access_request;
