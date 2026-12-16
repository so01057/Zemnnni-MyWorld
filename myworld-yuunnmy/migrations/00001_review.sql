-- Blog review, the first yuunnmy feature: the owner's collected Naver blog posts and the runs that
-- collected them. Tables are yu_<feature>_*. Keys are ULIDs, constraint names carry the table name.
-- editor, source and status are short fixed lists only this service reads, so CHECK constraints
-- hold them instead of code tables.

-- +goose Up
CREATE TABLE yu_review_post (
    post_id      VARCHAR(26)  NOT NULL,
    log_no       VARCHAR(30)  NOT NULL,
    title        VARCHAR(500) NOT NULL,
    published_at TIMESTAMP(6),
    category_no  VARCHAR(30),
    editor       VARCHAR(20)  NOT NULL,
    blocks       JSONB        NOT NULL,
    image_count  INTEGER      NOT NULL DEFAULT 0,
    source       VARCHAR(20)  NOT NULL DEFAULT 'UNKNOWN',
    edit_ratio   NUMERIC(5, 4),
    collected_at TIMESTAMP(6) NOT NULL,
    creator      VARCHAR(50),
    create_dt    TIMESTAMP(6),
    modifier     VARCHAR(50),
    modify_dt    TIMESTAMP(6),
    CONSTRAINT pk_yu_review_post PRIMARY KEY (post_id),
    CONSTRAINT uq_yu_review_post_log_no UNIQUE (log_no),
    CONSTRAINT ck_yu_review_post_editor CHECK (editor IN ('SMARTEDITOR_ONE', 'LEGACY')),
    CONSTRAINT ck_yu_review_post_source CHECK (source IN ('ORIGINAL', 'GEMINI', 'PIPELINE', 'UNKNOWN')),
    CONSTRAINT ck_yu_review_post_edit_ratio CHECK (edit_ratio IS NULL OR (edit_ratio >= 0 AND edit_ratio <= 1))
);

CREATE INDEX idx_yu_review_post_published_at ON yu_review_post (published_at DESC, post_id DESC);

CREATE TABLE yu_review_collect_run (
    run_id        VARCHAR(26)  NOT NULL,
    started_at    TIMESTAMP(6) NOT NULL,
    finished_at   TIMESTAMP(6),
    status        VARCHAR(10)  NOT NULL,
    limit_count   INTEGER,
    new_count     INTEGER      NOT NULL DEFAULT 0,
    skipped_count INTEGER      NOT NULL DEFAULT 0,
    failed_count  INTEGER      NOT NULL DEFAULT 0,
    error_message VARCHAR(1000),
    creator       VARCHAR(50),
    create_dt     TIMESTAMP(6),
    modifier      VARCHAR(50),
    modify_dt     TIMESTAMP(6),
    CONSTRAINT pk_yu_review_collect_run PRIMARY KEY (run_id),
    CONSTRAINT ck_yu_review_collect_run_status CHECK (status IN ('RUNNING', 'DONE', 'FAILED'))
);

-- At most one run is RUNNING: a second start fails on this index and the API answers 409.
CREATE UNIQUE INDEX uq_yu_review_collect_run_status ON yu_review_collect_run (status) WHERE status = 'RUNNING';
CREATE INDEX idx_yu_review_collect_run_started_at ON yu_review_collect_run (started_at DESC);

-- +goose Down
DROP TABLE yu_review_collect_run;
DROP TABLE yu_review_post;
