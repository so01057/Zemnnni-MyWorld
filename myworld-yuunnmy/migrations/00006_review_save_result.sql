-- The desktop app on the blog owner's PC pastes a confirmed draft and its original photos into the
-- blog editor, saves it there as a draft, and reports the outcome here. Each report is one row:
-- which draft version it pasted, SAVED or FAILED, a short reason when it failed, and the app's
-- version. A SAVED report moves the review to SAVED. The post's address, account and text are
-- never sent or stored (public repository, personal data).
-- sha256 lets the app check the bytes it downloaded. Photos uploaded from now on get it at upload;
-- older ones get it the first time they are exported, so the column stays nullable.

-- +goose Up
ALTER TABLE yu_review_photo ADD COLUMN sha256 VARCHAR(64);
ALTER TABLE yu_review_photo ADD CONSTRAINT ck_yu_review_photo_sha256 CHECK (sha256 IS NULL OR sha256 ~ '^[0-9a-f]{64}$');

CREATE TABLE yu_review_save_result (
    result_id     VARCHAR(26)  NOT NULL,
    review_id     VARCHAR(26)  NOT NULL,
    draft_version INTEGER      NOT NULL,
    result        VARCHAR(10)  NOT NULL,
    error_message VARCHAR(500),
    app_version   VARCHAR(30)  NOT NULL,
    creator       VARCHAR(50),
    create_dt     TIMESTAMP(6),
    modifier      VARCHAR(50),
    modify_dt     TIMESTAMP(6),
    CONSTRAINT pk_yu_review_save_result PRIMARY KEY (result_id),
    CONSTRAINT fk_yu_review_save_result_review_id FOREIGN KEY (review_id) REFERENCES yu_review (review_id),
    CONSTRAINT ck_yu_review_save_result_result CHECK (result IN ('SAVED', 'FAILED')),
    CONSTRAINT ck_yu_review_save_result_draft_version CHECK (draft_version >= 1)
);

CREATE INDEX idx_yu_review_save_result_review_id ON yu_review_save_result (review_id, create_dt DESC);

-- +goose Down
DROP TABLE yu_review_save_result;
ALTER TABLE yu_review_photo DROP COLUMN sha256;
