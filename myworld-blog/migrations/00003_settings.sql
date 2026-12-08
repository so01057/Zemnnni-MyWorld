-- Blog settings an admin changes at runtime from the manage screen (shared admin settings contract,
-- docs/reference/service-settings.md). Values are text; value_type says how to check and show them.
-- New settings are added here with their default, never typed into the database by hand.

-- +goose Up
CREATE TABLE bl_setting (
    setting_key   VARCHAR(100) NOT NULL,
    setting_value VARCHAR(500) NOT NULL,
    value_type    VARCHAR(10)  NOT NULL,
    min_value     INTEGER,
    max_value     INTEGER,
    unit          VARCHAR(20),
    description   VARCHAR(200) NOT NULL,
    sort_order    INTEGER      NOT NULL DEFAULT 0,
    creator       VARCHAR(50),
    create_dt     TIMESTAMP(6),
    modifier      VARCHAR(50),
    modify_dt     TIMESTAMP(6),
    CONSTRAINT pk_bl_setting PRIMARY KEY (setting_key),
    CONSTRAINT ck_bl_setting_value_type CHECK (value_type IN ('INT', 'YN', 'TEXT'))
);

INSERT INTO bl_setting (setting_key, setting_value, value_type, min_value, max_value, unit, description, sort_order, creator, create_dt) VALUES
    ('comment.enabled',           'Y',  'YN',  NULL, NULL, NULL, '댓글 받기',                         1, 'system-migration', CURRENT_TIMESTAMP),
    ('comment.rate.per_minute',   '3',  'INT', 1,    60,   '개', '같은 IP가 1분에 쓸 수 있는 댓글 수',   2, 'system-migration', CURRENT_TIMESTAMP),
    ('comment.rate.per_day',      '30', 'INT', 1,    1000, '개', '같은 IP가 하루에 쓸 수 있는 댓글 수',  3, 'system-migration', CURRENT_TIMESTAMP),
    ('comment.hold.link_count',   '3',  'INT', 0,    20,   '개', '링크가 이 수보다 많으면 보류',        4, 'system-migration', CURRENT_TIMESTAMP),
    ('comment.ip_hash.keep_days', '30', 'INT', 1,    365,  '일', 'IP 해시를 남겨 두는 기간',            5, 'system-migration', CURRENT_TIMESTAMP);

-- +goose Down
DROP TABLE bl_setting;
