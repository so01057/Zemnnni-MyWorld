-- A review knows whether its post is scheduled or published on Naver (T-40dl). SCHEDULED joins the
-- statuses with scheduled_dt, the time Naver was told; PUBLISHED has published_dt and published_by:
-- the desktop app (APP), a schedule whose time passed (SCHEDULE) or the owner by hand (MANUAL).
-- publish_claim_dt is when an app took the review to publish it and has not told the outcome yet;
-- publish_unknown_yn is Y once an earlier claim ran out that way. Times are Korea's wall clock.
-- Nothing wrote PUBLISHED before this. A row that has it anyway counts as marked by hand when it
-- last changed. Down keeps every row: a scheduled review becomes PUBLISHED, which the code before
-- this never exports, so it cannot go out twice, and reports of the new results become SAVED.

-- +goose Up
ALTER TABLE yu_review ADD COLUMN scheduled_dt TIMESTAMP(6);
ALTER TABLE yu_review ADD COLUMN published_dt TIMESTAMP(6);
ALTER TABLE yu_review ADD COLUMN published_by VARCHAR(10);
ALTER TABLE yu_review ADD COLUMN publish_claim_dt TIMESTAMP(6);
ALTER TABLE yu_review ADD COLUMN publish_unknown_yn VARCHAR(1) NOT NULL DEFAULT 'N';
UPDATE yu_review SET published_by = 'MANUAL',
    published_dt = COALESCE(modify_dt, create_dt, CURRENT_TIMESTAMP AT TIME ZONE 'Asia/Seoul')
WHERE status = 'PUBLISHED';
ALTER TABLE yu_review DROP CONSTRAINT ck_yu_review_status;
ALTER TABLE yu_review ADD CONSTRAINT ck_yu_review_status CHECK (
    status IN ('UPLOADED', 'DRAFTED', 'CONFIRMED', 'SAVED', 'SCHEDULED', 'PUBLISHED'));
ALTER TABLE yu_review ADD CONSTRAINT ck_yu_review_published_by CHECK (
    published_by IS NULL OR published_by IN ('APP', 'SCHEDULE', 'MANUAL'));
ALTER TABLE yu_review ADD CONSTRAINT ck_yu_review_publish_unknown_yn CHECK (publish_unknown_yn IN ('Y', 'N'));
ALTER TABLE yu_review ADD CONSTRAINT ck_yu_review_scheduled CHECK (status <> 'SCHEDULED' OR scheduled_dt IS NOT NULL);
ALTER TABLE yu_review ADD CONSTRAINT ck_yu_review_published CHECK (
    status <> 'PUBLISHED' OR (published_dt IS NOT NULL AND published_by IS NOT NULL));
ALTER TABLE yu_review_save_result DROP CONSTRAINT ck_yu_review_save_result_result;
ALTER TABLE yu_review_save_result ADD CONSTRAINT ck_yu_review_save_result_result CHECK (
    result IN ('SAVED', 'FAILED', 'SCHEDULED', 'PUBLISHED'));

-- +goose Down
UPDATE yu_review_save_result SET result = 'SAVED' WHERE result IN ('SCHEDULED', 'PUBLISHED');
ALTER TABLE yu_review_save_result DROP CONSTRAINT ck_yu_review_save_result_result;
ALTER TABLE yu_review_save_result ADD CONSTRAINT ck_yu_review_save_result_result CHECK (result IN ('SAVED', 'FAILED'));
ALTER TABLE yu_review DROP CONSTRAINT ck_yu_review_published;
ALTER TABLE yu_review DROP CONSTRAINT ck_yu_review_scheduled;
ALTER TABLE yu_review DROP CONSTRAINT ck_yu_review_status;
UPDATE yu_review SET status = 'PUBLISHED' WHERE status = 'SCHEDULED';
ALTER TABLE yu_review ADD CONSTRAINT ck_yu_review_status CHECK (
    status IN ('UPLOADED', 'DRAFTED', 'CONFIRMED', 'SAVED', 'PUBLISHED'));
ALTER TABLE yu_review DROP COLUMN publish_unknown_yn;
ALTER TABLE yu_review DROP COLUMN publish_claim_dt;
ALTER TABLE yu_review DROP COLUMN published_by;
ALTER TABLE yu_review DROP COLUMN published_dt;
ALTER TABLE yu_review DROP COLUMN scheduled_dt;
