-- The Claude call layer's log (yu_llm_call, shared by every feature) and the blog review style
-- guide: its versions and the runs that generate them. Prompts, replies, keys and tokens are never
-- stored: a call row keeps only what was called, how it ended, and the token counts.
-- backend and status are short fixed lists only this service reads, so CHECK constraints hold them
-- instead of code tables, as in 00001.

-- +goose Up
CREATE TABLE yu_llm_call (
    call_id       VARCHAR(26)   NOT NULL,
    feature       VARCHAR(100)  NOT NULL,
    backend       VARCHAR(10)   NOT NULL,
    model         VARCHAR(100)  NOT NULL,
    status        VARCHAR(10)   NOT NULL,
    input_tokens  INTEGER       NOT NULL DEFAULT 0,
    output_tokens INTEGER       NOT NULL DEFAULT 0,
    error_message VARCHAR(1000),
    created_at    TIMESTAMP(6)  NOT NULL,
    finished_at   TIMESTAMP(6),
    creator       VARCHAR(50),
    create_dt     TIMESTAMP(6),
    modifier      VARCHAR(50),
    modify_dt     TIMESTAMP(6),
    CONSTRAINT pk_yu_llm_call PRIMARY KEY (call_id),
    CONSTRAINT ck_yu_llm_call_backend CHECK (backend IN ('API', 'CLI')),
    CONSTRAINT ck_yu_llm_call_status CHECK (status IN ('RUNNING', 'DONE', 'FAILED'))
);

-- The daily limit counts the calls of one Korea-time day.
CREATE INDEX idx_yu_llm_call_created_at ON yu_llm_call (created_at);

CREATE TABLE yu_review_style_guide (
    guide_id            VARCHAR(26)  NOT NULL,
    version             INTEGER      NOT NULL,
    status              VARCHAR(10)  NOT NULL DEFAULT 'DRAFT',
    content             TEXT         NOT NULL,
    batch_summaries     JSONB        NOT NULL,
    stats               JSONB        NOT NULL,
    based_on_post_count INTEGER      NOT NULL,
    post_filter         JSONB        NOT NULL,
    approved_at         TIMESTAMP(6),
    creator             VARCHAR(50),
    create_dt           TIMESTAMP(6),
    modifier            VARCHAR(50),
    modify_dt           TIMESTAMP(6),
    CONSTRAINT pk_yu_review_style_guide PRIMARY KEY (guide_id),
    CONSTRAINT uq_yu_review_style_guide_version UNIQUE (version),
    CONSTRAINT ck_yu_review_style_guide_status CHECK (status IN ('DRAFT', 'APPROVED', 'SUPERSEDED'))
);

-- At most one guide is APPROVED: approving another moves the old one to SUPERSEDED first.
CREATE UNIQUE INDEX uq_yu_review_style_guide_status ON yu_review_style_guide (status) WHERE status = 'APPROVED';

CREATE TABLE yu_review_style_guide_run (
    run_id        VARCHAR(26)  NOT NULL,
    started_at    TIMESTAMP(6) NOT NULL,
    finished_at   TIMESTAMP(6),
    status        VARCHAR(10)  NOT NULL,
    post_filter   JSONB        NOT NULL,
    post_count    INTEGER      NOT NULL DEFAULT 0,
    batch_count   INTEGER      NOT NULL DEFAULT 0,
    done_batches  INTEGER      NOT NULL DEFAULT 0,
    guide_version INTEGER,
    error_message VARCHAR(1000),
    creator       VARCHAR(50),
    create_dt     TIMESTAMP(6),
    modifier      VARCHAR(50),
    modify_dt     TIMESTAMP(6),
    CONSTRAINT pk_yu_review_style_guide_run PRIMARY KEY (run_id),
    CONSTRAINT ck_yu_review_style_guide_run_status CHECK (status IN ('RUNNING', 'DONE', 'FAILED'))
);

-- At most one generation is RUNNING: a second start fails on this index and the API answers 409.
CREATE UNIQUE INDEX uq_yu_review_style_guide_run_status ON yu_review_style_guide_run (status) WHERE status = 'RUNNING';
CREATE INDEX idx_yu_review_style_guide_run_started_at ON yu_review_style_guide_run (started_at DESC);

-- +goose Down
DROP TABLE yu_review_style_guide_run;
DROP TABLE yu_review_style_guide;
DROP TABLE yu_llm_call;
