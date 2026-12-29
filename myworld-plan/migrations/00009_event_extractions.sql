-- +goose Up

/*
 * plan 일정 후보 뽑기. 허용된 사용자가 사진, 음성, 글을 올리면 일정 후보를 뽑아 임시로 둔다.
 *  pl_event_extractions: 올린 것 하나(뽑기). 요청한 사람만 본다. 원본은 오브젝트 스토리지 plan/extractions/<user_id>/<id>/source 에 있다
 *   kind: image, audio, text. status: PENDING(뽑는 중), READY(끝남), FAILED(실패, fail_code 에 까닭)
 *   transcript: 음성을 받아 적은 글 또는 올린 글. 사진은 NULL. 열린 후보가 없어지거나 뽑기를 버리면 비운다
 *   source_yn: 원본이 스토리지에 남아 있으면 'Y'. 후보가 모두 저장되거나 버려지면 원본을 지우고 'N'. 뽑기를 버려도 같다
 *   attempt_count: 뽑기를 시도한 횟수(처음 1, 다시 시도마다 1씩)
 *   run_dts: 시도한 시각들. 하루 한도는 이것을 센다(다시 시도도 한 번)
 *   started_dt: 지금의 시도를 시작한 시각. 오래 PENDING 인 줄을 FAILED 로 바꿀 때 본다
 *   discard_dt: 사용자가 뽑기를 통째로 버린 시각. 후보, 글, 원본은 그때 지우고 줄은 하루 한도를 세려고 남긴다
 *  pl_event_extraction_items: 뽑기의 일정 후보. status: OPEN(열림), SAVED(일정으로 저장, event_id), DISCARDED(버림)
 *   저장하면 title 과 event_id 만 남기고, 버리면 내용 칸을 모두 비운다
 *   unsure_fields: 확실하지 않은 칸 이름을 쉼표로 이은 것(title,startDt,endDt,allDayYn,memo,calendarId)
 *   source_line: 그 일정을 읽은 원문 한 줄
 * 캘린더로 가는 외래 키는 없다. 캘린더가 지워지거나 사용자가 빠지면 calendar 패키지가 OPEN 후보의 calendar_id 를 비운다.
 * 30일 지난 줄은 extract 패키지가 매일 지운다.
 */

CREATE TABLE pl_event_extractions (
    id character varying(26) NOT NULL,
    user_id character varying(26) NOT NULL,
    kind character varying(10) NOT NULL,
    status character varying(10) NOT NULL,
    fail_code character varying(30),
    upload_key character varying(64),
    transcript text,
    content_type character varying(50),
    byte_size bigint NOT NULL,
    source_yn character varying(1) DEFAULT 'Y' NOT NULL,
    attempt_count integer DEFAULT 1 NOT NULL,
    run_dts timestamp(6) without time zone[] DEFAULT '{}' NOT NULL,
    started_dt timestamp(6) without time zone NOT NULL,
    discard_dt timestamp(6) without time zone,
    creator character varying(50),
    create_dt timestamp(6) without time zone NOT NULL,
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    CONSTRAINT pk_pl_event_extractions PRIMARY KEY (id),
    CONSTRAINT ck_pl_event_extractions_kind CHECK (kind IN ('image', 'audio', 'text')),
    CONSTRAINT ck_pl_event_extractions_status CHECK (status IN ('PENDING', 'READY', 'FAILED')),
    CONSTRAINT ck_pl_event_extractions_source_yn CHECK (source_yn IN ('Y', 'N'))
);

/* 한 사람은 한 번에 하나만 뽑는다 */
CREATE UNIQUE INDEX uq_pl_event_extractions_user_id_pending ON pl_event_extractions (user_id) WHERE status = 'PENDING';
/* 같은 올리기를 다시 보내면 같은 뽑기를 돌려준다 */
CREATE UNIQUE INDEX uq_pl_event_extractions_user_id_upload_key ON pl_event_extractions (user_id, upload_key) WHERE upload_key IS NOT NULL;
/* 내 뽑기 목록과 하루 한도 */
CREATE INDEX idx_pl_event_extractions_user_id_create_dt ON pl_event_extractions (user_id, create_dt);
/* 30일 지난 줄 지우기 */
CREATE INDEX idx_pl_event_extractions_create_dt ON pl_event_extractions (create_dt);

CREATE TABLE pl_event_extraction_items (
    id character varying(26) NOT NULL,
    extraction_id character varying(26) NOT NULL,
    seq integer NOT NULL,
    status character varying(10) DEFAULT 'OPEN' NOT NULL,
    title character varying(200),
    memo character varying(2000),
    start_dt timestamp(6) without time zone,
    end_dt timestamp(6) without time zone,
    all_day_yn character varying(1),
    calendar_id character varying(26),
    color character varying(20),
    unsure_fields character varying(100) DEFAULT '' NOT NULL,
    source_line character varying(500),
    event_id character varying(26),
    creator character varying(50),
    create_dt timestamp(6) without time zone NOT NULL,
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    CONSTRAINT pk_pl_event_extraction_items PRIMARY KEY (id),
    CONSTRAINT fk_pl_event_extraction_items_pl_event_extractions_extraction_id FOREIGN KEY (extraction_id) REFERENCES pl_event_extractions (id),
    CONSTRAINT ck_pl_event_extraction_items_status CHECK (status IN ('OPEN', 'SAVED', 'DISCARDED')),
    CONSTRAINT ck_pl_event_extraction_items_all_day_yn CHECK (all_day_yn IN ('Y', 'N')),
    CONSTRAINT ck_pl_event_extraction_items_fields CHECK (
        (status = 'OPEN' AND title IS NOT NULL AND start_dt IS NOT NULL AND end_dt IS NOT NULL AND all_day_yn IS NOT NULL AND event_id IS NULL)
        OR (status <> 'OPEN' AND memo IS NULL AND start_dt IS NULL AND end_dt IS NULL AND all_day_yn IS NULL AND calendar_id IS NULL
            AND color IS NULL AND unsure_fields = '' AND source_line IS NULL
            AND (title IS NOT NULL) = (status = 'SAVED') AND (event_id IS NOT NULL) = (status = 'SAVED')))
);

CREATE INDEX idx_pl_event_extraction_items_extraction_id ON pl_event_extraction_items (extraction_id, seq);
/* 캘린더가 지워지거나 멤버가 빠질 때 OPEN 후보의 캘린더를 비운다 */
CREATE INDEX idx_pl_event_extraction_items_calendar_id ON pl_event_extraction_items (calendar_id) WHERE calendar_id IS NOT NULL;

-- +goose Down

/* 뽑기와 후보를 모두 지운다. 후보로 만든 일정(pl_events)은 남는다. 스토리지의 plan/extractions/ 파일은 남으므로 되돌린 뒤 따로 지운다. */
DROP TABLE pl_event_extraction_items;
DROP TABLE pl_event_extractions;
