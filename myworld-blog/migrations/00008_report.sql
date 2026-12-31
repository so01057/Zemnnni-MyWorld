-- Work reports (T-167a): the daily report and the release notes a user keeps for themselves.
-- They live apart from bl_post on purpose: no query over the public posts (list, search, series,
-- comments) can ever return one. Every read and write is by user_id.
--
-- bl_report_usage counts what each user saved in the current minute and Korean day, one row a
-- user. It stands apart from bl_report so that deleting a report gives no count back.
--
-- bl_notify_outbox is the notification outbox of the contract, column for column
-- (docs/reference/notification-events.md): saving a new report writes one row in the same
-- transaction, notifyevent.Relay sends it to the Redis stream and deletes it.

-- +goose Up
CREATE TABLE bl_report (
    report_id   VARCHAR(26)  NOT NULL,
    user_id     VARCHAR(50)  NOT NULL,
    kind        VARCHAR(10)  NOT NULL,
    report_key  VARCHAR(80)  NOT NULL,
    service     VARCHAR(20),
    report_date DATE         NOT NULL,
    title       VARCHAR(200) NOT NULL,
    summary     VARCHAR(200) NOT NULL DEFAULT '',
    body_md     TEXT         NOT NULL,
    creator     VARCHAR(50),
    create_dt   TIMESTAMP(6) NOT NULL,
    modifier    VARCHAR(50),
    modify_dt   TIMESTAMP(6),
    CONSTRAINT pk_bl_report PRIMARY KEY (report_id),
    CONSTRAINT uk_bl_report_user_id_kind_report_key UNIQUE (user_id, kind, report_key),
    CONSTRAINT ck_bl_report_kind CHECK (kind IN ('daily', 'release')),
    CONSTRAINT ck_bl_report_service CHECK ((kind = 'release') = (service IS NOT NULL))
);

CREATE INDEX idx_bl_report_user_id ON bl_report (user_id, report_date DESC, report_id DESC);

CREATE TABLE bl_report_usage (
    user_id      VARCHAR(50)  NOT NULL,
    use_date     DATE         NOT NULL,
    create_count INTEGER      NOT NULL,
    notify_count INTEGER      NOT NULL,
    window_dt    TIMESTAMP(6) NOT NULL,
    save_count   INTEGER      NOT NULL,
    creator      VARCHAR(50),
    create_dt    TIMESTAMP(6) NOT NULL,
    modifier     VARCHAR(50),
    modify_dt    TIMESTAMP(6),
    CONSTRAINT pk_bl_report_usage PRIMARY KEY (user_id)
);

CREATE TABLE bl_notify_outbox (
    event_id    VARCHAR(26)   NOT NULL,
    version     VARCHAR(10)   NOT NULL,
    user_id     VARCHAR(50)   NOT NULL,
    service     VARCHAR(20)   NOT NULL,
    type        VARCHAR(60)   NOT NULL,
    title       VARCHAR(200)  NOT NULL,
    body        VARCHAR(1000) NOT NULL DEFAULT '',
    path        VARCHAR(500)  NOT NULL DEFAULT '',
    level       VARCHAR(10)   NOT NULL,
    dedupe_key  VARCHAR(200)  NOT NULL,
    occurred_at TIMESTAMP(6)  NOT NULL,
    creator     VARCHAR(50),
    create_dt   TIMESTAMP(6),
    modifier    VARCHAR(50),
    modify_dt   TIMESTAMP(6),
    CONSTRAINT pk_bl_notify_outbox PRIMARY KEY (event_id)
);

-- +goose Down
DROP TABLE bl_notify_outbox;
DROP TABLE bl_report_usage;
DROP TABLE bl_report;
