-- The review input becomes a few point lines instead of a memo of fixed fields, plus an optional
-- location the writer may search the web for, and a posting concept: a named prompt (laid-back,
-- neat, playful, ...) that sets the mood of a draft. Concepts are versioned: an edit adds a new
-- version row and archives the one before, so a draft keeps pointing at the exact version that
-- wrote it. origin_id is the concept_id of version 1 and ties the versions of one concept together.
-- The memo column stays for now (the code no longer reads it); dropping it is an open task.
-- Seed concepts hold plain tone instructions only, never the blog owner's own words or posts.

-- +goose Up
CREATE TABLE yu_review_concept (
    concept_id    VARCHAR(26)  NOT NULL,
    origin_id     VARCHAR(26)  NOT NULL,
    version       INTEGER      NOT NULL,
    name          VARCHAR(20)  NOT NULL,
    description   VARCHAR(100) NOT NULL,
    writer_prompt TEXT         NOT NULL,
    editor_prompt TEXT         NOT NULL,
    status        VARCHAR(10)  NOT NULL DEFAULT 'ACTIVE',
    sort_order    INTEGER      NOT NULL,
    creator       VARCHAR(50),
    create_dt     TIMESTAMP(6),
    modifier      VARCHAR(50),
    modify_dt     TIMESTAMP(6),
    CONSTRAINT pk_yu_review_concept PRIMARY KEY (concept_id),
    CONSTRAINT uq_yu_review_concept_version UNIQUE (origin_id, version),
    CONSTRAINT ck_yu_review_concept_status CHECK (status IN ('ACTIVE', 'ARCHIVED')),
    CONSTRAINT ck_yu_review_concept_version CHECK (version >= 1)
);

-- One live version per concept.
CREATE UNIQUE INDEX uq_yu_review_concept_active ON yu_review_concept (origin_id) WHERE status = 'ACTIVE';

INSERT INTO yu_review_concept (concept_id, origin_id, version, name, description, writer_prompt, editor_prompt, status, sort_order,
    creator, create_dt, modifier, modify_dt)
VALUES
    ('01jyuunnmyconcept000000001', '01jyuunnmyconcept000000001', 1, '털털한', '친구에게 말하듯 편하고 솔직한 글',
     '친구에게 이야기하듯 편하고 솔직한 분위기로 쓴다. 꾸미는 말보다 느낀 그대로를 짧게 말하고, 좋았던 점과 아쉬운 점을 숨기지 않는다. 문장은 짧게 끊고 딱딱한 설명투는 피한다.',
     '격식을 차린 문장, 광고 문구 같은 표현, 길게 늘어지는 설명을 지적한다.',
     'ACTIVE', 1, 'system-migration', CURRENT_TIMESTAMP, 'system-migration', CURRENT_TIMESTAMP),
    ('01jyuunnmyconcept000000002', '01jyuunnmyconcept000000002', 1, '단정한', '차분하고 깔끔하게 정리한 글',
     '정보를 차분하고 깔끔하게 정리하는 분위기로 쓴다. 감탄은 줄이고 메뉴, 사진, 포인트를 순서대로 또렷하게 전한다. 문단마다 한 가지 이야기만 한다.',
     '과한 감탄, 들뜬 말투, 흐름 없이 흩어진 문단을 지적한다.',
     'ACTIVE', 2, 'system-migration', CURRENT_TIMESTAMP, 'system-migration', CURRENT_TIMESTAMP),
    ('01jyuunnmyconcept000000003', '01jyuunnmyconcept000000003', 1, '유쾌한', '가볍게 웃음이 나는 글',
     '가볍게 웃음이 나는 분위기로 쓴다. 과장하지 않는 선에서 재치 있는 한마디를 곳곳에 넣되, 사실을 바꾸거나 지어내는 농담은 하지 않는다.',
     '사실처럼 읽히는 농담, 억지스러운 말장난, 지나친 과장을 지적한다.',
     'ACTIVE', 3, 'system-migration', CURRENT_TIMESTAMP, 'system-migration', CURRENT_TIMESTAMP);

ALTER TABLE yu_review ADD COLUMN location VARCHAR(100);
ALTER TABLE yu_review ADD COLUMN points JSONB NOT NULL DEFAULT '[]'::jsonb;
ALTER TABLE yu_review ADD COLUMN concept_id VARCHAR(26);
ALTER TABLE yu_review ADD CONSTRAINT fk_yu_review_concept_id FOREIGN KEY (concept_id) REFERENCES yu_review_concept (concept_id);
ALTER TABLE yu_review ALTER COLUMN memo DROP NOT NULL;

-- Each filled memo field becomes one "label: value" point, in the order the old form showed them.
-- Line breaks inside a value become " / ", and a point is cut at 200 characters like new points.
UPDATE yu_review r SET points = coalesce((
    SELECT jsonb_agg(left(f.label || ': ' || regexp_replace(btrim(r.memo ->> f.key), '\s*[\r\n]+\s*', ' / ', 'g'), 200) ORDER BY f.ord)
    FROM (VALUES (1, 'menu', '메뉴'), (2, 'price', '가격'), (3, 'taste', '맛'), (4, 'good', '좋았던 점'),
                 (5, 'bad', '아쉬운 점'), (6, 'waiting', '웨이팅'), (7, 'etc', '기타')) AS f (ord, key, label)
    WHERE btrim(coalesce(r.memo ->> f.key, '')) <> ''), '[]'::jsonb)
WHERE r.memo IS NOT NULL;

ALTER TABLE yu_review_draft ADD COLUMN concept_id VARCHAR(26);
ALTER TABLE yu_review_draft ADD CONSTRAINT fk_yu_review_draft_concept_id FOREIGN KEY (concept_id) REFERENCES yu_review_concept (concept_id);

ALTER TABLE yu_llm_call ADD COLUMN web_search_requests INTEGER NOT NULL DEFAULT 0;

-- The concept list is for members, like the reviews. The admin half has an /admin segment, which
-- the guard turns into ADMIN whatever the rows say.
INSERT INTO yu_access_policy (policy_id, path_pattern, http_method, access_level, description, use_yn, sort_order,
    creator, create_dt, modifier, modify_dt)
VALUES
    ('01jyuunnmypolicyconcept000', '/api/v1/yuunnmy/review/concepts/**', 'ANY', 'SERVICE_MEMBER', '포스팅 컨셉 목록', 'Y', 21,
     'system-migration', CURRENT_TIMESTAMP, 'system-migration', CURRENT_TIMESTAMP);

-- +goose Down
DELETE FROM yu_access_policy WHERE policy_id = '01jyuunnmypolicyconcept000';
ALTER TABLE yu_llm_call DROP COLUMN web_search_requests;
ALTER TABLE yu_review_draft DROP COLUMN concept_id;
UPDATE yu_review SET memo = '{}'::jsonb WHERE memo IS NULL;
ALTER TABLE yu_review ALTER COLUMN memo SET NOT NULL;
ALTER TABLE yu_review DROP COLUMN concept_id;
ALTER TABLE yu_review DROP COLUMN points;
ALTER TABLE yu_review DROP COLUMN location;
DROP TABLE yu_review_concept;
