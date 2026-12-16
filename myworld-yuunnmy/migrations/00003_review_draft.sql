-- The blog owner's side of the review: membership (who may use yuunnmy, the same go-common tables
-- every member service has), and one review = the owner's memo, the photos, and the drafts the
-- writer and the editor made from them. Photos live in private object storage; a row keeps only
-- the key. Y/N columns are VARCHAR(1) with a CHECK, never BOOLEAN. status columns are short fixed
-- lists only this service reads, so CHECK constraints hold them, as in 00001.

-- +goose Up
CREATE TABLE yu_grade_master (
    grade_code VARCHAR(20)  NOT NULL,
    grade_name VARCHAR(50)  NOT NULL,
    priority   INTEGER      NOT NULL,
    use_yn     VARCHAR(1)   NOT NULL DEFAULT 'Y',
    creator    VARCHAR(50),
    create_dt  TIMESTAMP(6),
    modifier   VARCHAR(50),
    modify_dt  TIMESTAMP(6),
    CONSTRAINT pk_yu_grade_master PRIMARY KEY (grade_code),
    CONSTRAINT ck_yu_grade_master_use_yn CHECK (use_yn IN ('Y', 'N'))
);

CREATE TABLE yu_service_member (
    user_id   VARCHAR(26)  NOT NULL,
    status    VARCHAR(1)   NOT NULL,
    grade     VARCHAR(20)  NOT NULL,
    join_dt   TIMESTAMP(6) NOT NULL,
    creator   VARCHAR(50),
    modifier  VARCHAR(50),
    modify_dt TIMESTAMP(6),
    CONSTRAINT pk_yu_service_member PRIMARY KEY (user_id),
    CONSTRAINT ck_yu_service_member_status CHECK (status IN ('Y', 'N')),
    CONSTRAINT fk_yu_service_member_grade FOREIGN KEY (grade) REFERENCES yu_grade_master (grade_code)
);

CREATE TABLE yu_access_policy (
    policy_id      VARCHAR(26)  NOT NULL,
    path_pattern   VARCHAR(500) NOT NULL,
    http_method    VARCHAR(10)  NOT NULL,
    access_level   VARCHAR(30)  NOT NULL,
    required_grade VARCHAR(20),
    description    VARCHAR(500),
    use_yn         VARCHAR(1)   NOT NULL,
    sort_order     INTEGER      NOT NULL,
    creator        VARCHAR(50),
    create_dt      TIMESTAMP(6),
    modifier       VARCHAR(50),
    modify_dt      TIMESTAMP(6),
    CONSTRAINT pk_yu_access_policy PRIMARY KEY (policy_id),
    CONSTRAINT ck_yu_access_policy_access_level CHECK (access_level IN ('PUBLIC', 'AUTHENTICATED', 'SERVICE_MEMBER', 'SERVICE_GRADE', 'ADMIN')),
    CONSTRAINT ck_yu_access_policy_use_yn CHECK (use_yn IN ('Y', 'N')),
    CONSTRAINT fk_yu_access_policy_required_grade FOREIGN KEY (required_grade) REFERENCES yu_grade_master (grade_code)
);

-- MEMBER is the default grade every new member gets (go-common membership.DefaultGrade).
INSERT INTO yu_grade_master (grade_code, grade_name, priority, use_yn, creator, create_dt, modifier, modify_dt)
VALUES ('MEMBER', '정회원', 1, 'Y', 'system-migration', CURRENT_TIMESTAMP, 'system-migration', CURRENT_TIMESTAMP);

-- Paths no row matches need a signed-in user (the guard's default). Anything with an /admin
-- segment needs ADMIN whatever the rows say. Joining must stay open to signed-in users, and the
-- owner's review API needs a member. The review handler checks membership itself as well.
INSERT INTO yu_access_policy (policy_id, path_pattern, http_method, access_level, description, use_yn, sort_order,
    creator, create_dt, modifier, modify_dt)
VALUES
    ('01jyuunnmypolicyhealth0000', '/health', 'GET', 'PUBLIC', 'k8s liveness/readiness/startup probe', 'Y', 0,
     'system-migration', CURRENT_TIMESTAMP, 'system-migration', CURRENT_TIMESTAMP),
    ('01jyuunnmypolicymember0000', '/api/v1/yuunnmy/membership/**', 'ANY', 'AUTHENTICATED', '정회원 가입·탈퇴·상태', 'Y', 10,
     'system-migration', CURRENT_TIMESTAMP, 'system-migration', CURRENT_TIMESTAMP),
    ('01jyuunnmypolicyreview0000', '/api/v1/yuunnmy/review/reviews/**', 'ANY', 'SERVICE_MEMBER', '블로그 리뷰 사진·메모·초안', 'Y', 20,
     'system-migration', CURRENT_TIMESTAMP, 'system-migration', CURRENT_TIMESTAMP);

CREATE TABLE yu_review (
    review_id        VARCHAR(26)   NOT NULL,
    owner_user_id    VARCHAR(26)   NOT NULL,
    status           VARCHAR(20)   NOT NULL DEFAULT 'UPLOADED',
    store_name       VARCHAR(100)  NOT NULL,
    memo             JSONB         NOT NULL,
    sponsored_yn     VARCHAR(1)    NOT NULL DEFAULT 'N',
    sponsor_text     VARCHAR(300),
    category         VARCHAR(50),
    drafting_yn      VARCHAR(1)    NOT NULL DEFAULT 'N',
    draft_started_at TIMESTAMP(6),
    draft_error      VARCHAR(1000),
    creator          VARCHAR(50),
    create_dt        TIMESTAMP(6),
    modifier         VARCHAR(50),
    modify_dt        TIMESTAMP(6),
    CONSTRAINT pk_yu_review PRIMARY KEY (review_id),
    CONSTRAINT ck_yu_review_status CHECK (status IN ('UPLOADED', 'DRAFTED', 'CONFIRMED', 'SAVED', 'PUBLISHED')),
    CONSTRAINT ck_yu_review_sponsored_yn CHECK (sponsored_yn IN ('Y', 'N')),
    CONSTRAINT ck_yu_review_drafting_yn CHECK (drafting_yn IN ('Y', 'N'))
);

-- "My reviews": one owner's rows, newest first.
CREATE INDEX idx_yu_review_owner_user_id ON yu_review (owner_user_id, create_dt DESC);

CREATE TABLE yu_review_photo (
    photo_id      VARCHAR(26)  NOT NULL,
    review_id     VARCHAR(26)  NOT NULL,
    sort_order    INTEGER      NOT NULL,
    object_key    VARCHAR(200) NOT NULL,
    original_name VARCHAR(255) NOT NULL,
    content_type  VARCHAR(50)  NOT NULL,
    file_size     BIGINT       NOT NULL,
    caption       VARCHAR(500),
    creator       VARCHAR(50),
    create_dt     TIMESTAMP(6),
    modifier      VARCHAR(50),
    modify_dt     TIMESTAMP(6),
    CONSTRAINT pk_yu_review_photo PRIMARY KEY (photo_id),
    CONSTRAINT fk_yu_review_photo_review_id FOREIGN KEY (review_id) REFERENCES yu_review (review_id),
    -- Deferred, so a reorder can swap two numbers inside one transaction.
    CONSTRAINT uq_yu_review_photo_sort_order UNIQUE (review_id, sort_order) DEFERRABLE INITIALLY DEFERRED,
    CONSTRAINT uq_yu_review_photo_object_key UNIQUE (object_key),
    CONSTRAINT ck_yu_review_photo_sort_order CHECK (sort_order >= 1),
    CONSTRAINT ck_yu_review_photo_content_type CHECK (content_type IN ('image/jpeg', 'image/png', 'image/webp', 'image/heic')),
    CONSTRAINT ck_yu_review_photo_file_size CHECK (file_size > 0)
);

CREATE TABLE yu_review_draft (
    draft_id            VARCHAR(26)  NOT NULL,
    review_id           VARCHAR(26)  NOT NULL,
    version             INTEGER      NOT NULL,
    title               VARCHAR(200) NOT NULL,
    blocks              JSONB        NOT NULL,
    editor_report       JSONB        NOT NULL,
    rounds              INTEGER      NOT NULL DEFAULT 0,
    style_guide_version INTEGER      NOT NULL,
    status              VARCHAR(10)  NOT NULL DEFAULT 'DRAFT',
    creator             VARCHAR(50),
    create_dt           TIMESTAMP(6),
    modifier            VARCHAR(50),
    modify_dt           TIMESTAMP(6),
    CONSTRAINT pk_yu_review_draft PRIMARY KEY (draft_id),
    CONSTRAINT fk_yu_review_draft_review_id FOREIGN KEY (review_id) REFERENCES yu_review (review_id),
    CONSTRAINT uq_yu_review_draft_version UNIQUE (review_id, version),
    CONSTRAINT ck_yu_review_draft_status CHECK (status IN ('DRAFT', 'CONFIRMED')),
    CONSTRAINT ck_yu_review_draft_rounds CHECK (rounds >= 0)
);

-- At most one confirmed draft per review.
CREATE UNIQUE INDEX uq_yu_review_draft_confirmed ON yu_review_draft (review_id) WHERE status = 'CONFIRMED';

-- +goose Down
DROP TABLE yu_review_draft;
DROP TABLE yu_review_photo;
DROP TABLE yu_review;
DROP TABLE yu_access_policy;
DROP TABLE yu_service_member;
DROP TABLE yu_grade_master;
