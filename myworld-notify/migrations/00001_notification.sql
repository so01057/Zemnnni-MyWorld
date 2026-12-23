-- The inbox: one row is one notification for one user, received from the
-- myworld:events:notification stream (docs/reference/notification-events.md). Tables are
-- nt_<feature>_*; chat will add nt_chat_* beside this one.
--
-- id is a ULID whose time part is occurred_at (never later than the time of receipt), so id order
-- is the order the user sees and one index serves the room list, paging and "read up to here".
-- COLLATE "C" keeps that order byte order whatever the database locale is.
-- Column lengths are the contract's limits. service and level have no CHECK: the contract may add
-- values without a new version, and notifyevent.Parse is the one place that decides what is valid.
-- read_at is NULL until the user reads it; there is no read flag column beside it.

-- +goose Up
CREATE TABLE nt_notification (
    id          VARCHAR(26) COLLATE "C" NOT NULL,
    user_id     VARCHAR(50)   NOT NULL,
    service     VARCHAR(20)   NOT NULL,
    type        VARCHAR(60)   NOT NULL,
    title       VARCHAR(200)  NOT NULL,
    body        VARCHAR(1000) NOT NULL DEFAULT '',
    path        VARCHAR(500)  NOT NULL DEFAULT '',
    level       VARCHAR(10)   NOT NULL,
    dedupe_key  VARCHAR(200)  NOT NULL,
    occurred_at TIMESTAMP(6)  NOT NULL,
    read_at     TIMESTAMP(6),
    creator     VARCHAR(50),
    create_dt   TIMESTAMP(6),
    modifier    VARCHAR(50),
    modify_dt   TIMESTAMP(6),
    CONSTRAINT pk_nt_notification PRIMARY KEY (id),
    CONSTRAINT uq_nt_notification_dedupe UNIQUE (user_id, service, dedupe_key)
);

CREATE INDEX idx_nt_notification_room ON nt_notification (user_id, service, id);
-- The daily retention sweep deletes by occurred_at.
CREATE INDEX idx_nt_notification_occurred_at ON nt_notification (occurred_at);

-- +goose Down
DROP TABLE nt_notification;
