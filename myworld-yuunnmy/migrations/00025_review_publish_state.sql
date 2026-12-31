-- A review knows whether its post is scheduled or published on Naver (T-40dl). SCHEDULED joins the
-- statuses with scheduled_dt, the time Naver was told; PUBLISHED has published_dt and published_by:
-- the desktop app (APP), a schedule whose time passed (SCHEDULE) or the owner by hand (MANUAL).
-- yu_review_publish_claim has a row for each time an app took the review to publish it (claim_dt).
-- claim_id is random and only that app knows it, so a report settles its own claim alone. result is
-- NULL until the app tells, or OWNER when the owner decided instead, at result_dt. undone_yn is Y when
-- the owner took the review back after that post went out, twice_yn when it went out next to another
-- one and the owner has not looked yet. The rows go with the review. Times are Korea's wall clock.
-- Nothing wrote PUBLISHED before this. A row that has it anyway counts as marked by hand when it
-- last changed. Down keeps every row: a scheduled review becomes PUBLISHED, which the code before
-- this never exports, so it cannot go out twice, and reports of the new results become SAVED. The
-- claims go. Stop the server before going down: it locks a review before its reports, down after them.

-- +goose Up
ALTER TABLE yu_review ADD COLUMN scheduled_dt TIMESTAMP(6);
ALTER TABLE yu_review ADD COLUMN published_dt TIMESTAMP(6);
ALTER TABLE yu_review ADD COLUMN published_by VARCHAR(10);
UPDATE yu_review SET published_by = 'MANUAL',
    published_dt = COALESCE(modify_dt, create_dt, CURRENT_TIMESTAMP AT TIME ZONE 'Asia/Seoul')
WHERE status = 'PUBLISHED';
ALTER TABLE yu_review DROP CONSTRAINT ck_yu_review_status;
ALTER TABLE yu_review ADD CONSTRAINT ck_yu_review_status CHECK (
    status IN ('UPLOADED', 'DRAFTED', 'CONFIRMED', 'SAVED', 'SCHEDULED', 'PUBLISHED'));
ALTER TABLE yu_review ADD CONSTRAINT ck_yu_review_published_by CHECK (
    published_by IS NULL OR published_by IN ('APP', 'SCHEDULE', 'MANUAL'));
ALTER TABLE yu_review ADD CONSTRAINT ck_yu_review_scheduled CHECK (status <> 'SCHEDULED' OR scheduled_dt IS NOT NULL);
ALTER TABLE yu_review ADD CONSTRAINT ck_yu_review_published CHECK (
    status <> 'PUBLISHED' OR (published_dt IS NOT NULL AND published_by IS NOT NULL));
ALTER TABLE yu_review_save_result DROP CONSTRAINT ck_yu_review_save_result_result;
ALTER TABLE yu_review_save_result ADD CONSTRAINT ck_yu_review_save_result_result CHECK (
    result IN ('SAVED', 'FAILED', 'SCHEDULED', 'PUBLISHED'));

CREATE TABLE yu_review_publish_claim (
    claim_id   VARCHAR(26)  NOT NULL,
    review_id  VARCHAR(26)  NOT NULL,
    claim_dt   TIMESTAMP(6) NOT NULL,
    result     VARCHAR(10),
    result_dt  TIMESTAMP(6),
    undone_yn  VARCHAR(1)   NOT NULL DEFAULT 'N',
    twice_yn   VARCHAR(1)   NOT NULL DEFAULT 'N',
    creator    VARCHAR(50),
    create_dt  TIMESTAMP(6),
    modifier   VARCHAR(50),
    modify_dt  TIMESTAMP(6),
    CONSTRAINT pk_yu_review_publish_claim PRIMARY KEY (claim_id),
    CONSTRAINT fk_yu_review_publish_claim_review_id FOREIGN KEY (review_id) REFERENCES yu_review (review_id) ON DELETE CASCADE,
    CONSTRAINT ck_yu_review_publish_claim_result CHECK (result IS NULL OR result IN ('FAILED', 'SCHEDULED', 'PUBLISHED', 'OWNER')),
    CONSTRAINT ck_yu_review_publish_claim_result_dt CHECK ((result IS NULL) = (result_dt IS NULL)),
    CONSTRAINT ck_yu_review_publish_claim_undone_yn CHECK (undone_yn IN ('Y', 'N')),
    CONSTRAINT ck_yu_review_publish_claim_twice_yn CHECK (twice_yn IN ('Y', 'N')),
    CONSTRAINT ck_yu_review_publish_claim_out CHECK (
        (undone_yn = 'N' AND twice_yn = 'N') OR COALESCE(result, '') IN ('SCHEDULED', 'PUBLISHED'))
);

CREATE INDEX idx_yu_review_publish_claim_review_id ON yu_review_publish_claim (review_id, claim_dt);

-- +goose Down
DROP TABLE yu_review_publish_claim;
UPDATE yu_review_save_result SET result = 'SAVED' WHERE result IN ('SCHEDULED', 'PUBLISHED');
ALTER TABLE yu_review_save_result DROP CONSTRAINT ck_yu_review_save_result_result;
ALTER TABLE yu_review_save_result ADD CONSTRAINT ck_yu_review_save_result_result CHECK (result IN ('SAVED', 'FAILED'));
ALTER TABLE yu_review DROP CONSTRAINT ck_yu_review_published;
ALTER TABLE yu_review DROP CONSTRAINT ck_yu_review_scheduled;
ALTER TABLE yu_review DROP CONSTRAINT ck_yu_review_status;
UPDATE yu_review SET status = 'PUBLISHED' WHERE status = 'SCHEDULED';
ALTER TABLE yu_review ADD CONSTRAINT ck_yu_review_status CHECK (
    status IN ('UPLOADED', 'DRAFTED', 'CONFIRMED', 'SAVED', 'PUBLISHED'));
ALTER TABLE yu_review DROP COLUMN published_by;
ALTER TABLE yu_review DROP COLUMN published_dt;
ALTER TABLE yu_review DROP COLUMN scheduled_dt;
