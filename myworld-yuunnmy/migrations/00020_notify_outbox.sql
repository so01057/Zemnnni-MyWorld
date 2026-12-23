-- Notification outbox (T-57f): a draft generation that ends or fails writes one row here in the
-- same transaction as its result, and notifyevent.Relay moves the rows to the Redis stream
-- myworld:events:notification. The columns are the contract's
-- (docs/reference/notification-events.md); a row is deleted once it is sent, so the table is
-- nearly empty. Rows hold the receiver's user id, a fixed title and the store name of their own
-- review, nothing else.

-- +goose Up
CREATE TABLE yu_notify_outbox (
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
    CONSTRAINT pk_yu_notify_outbox PRIMARY KEY (event_id)
);

-- +goose Down
DROP TABLE yu_notify_outbox;
