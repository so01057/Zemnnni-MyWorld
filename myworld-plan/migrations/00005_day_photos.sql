-- +goose Up

/*
 * plan 날짜별 사진. 사진은 캘린더의 한 날짜에 붙고 그 캘린더 멤버가 함께 본다.
 *  1. pl_day_photo_actions: 변경 이력의 행동 코드(등록, 교체, 대표 지정, 삭제)와 이름
 *  2. pl_day_photos: 사진 한 장. 원본과 썸네일은 오브젝트 스토리지 plan/day-photos/<calendarId>/<date>/<photoId>/ 아래에 있다
 *     대표사진은 cover_yn = 'Y'. 한 캘린더의 한 날짜에 대표는 하나뿐이라 부분 유니크 인덱스로 막는다
 *  3. pl_day_photo_logs: 누가 언제 어떤 사진에 무엇을 했는지. 사진이 지워져도 이력은 남으므로 photo_id 에는 외래 키를 걸지 않는다
 * 캘린더가 지워지면 calendar.Purge 가 세 테이블의 행을, 서비스가 스토리지의 파일을 지운다.
 */

CREATE TABLE pl_day_photo_actions (
    action_code character varying(20) NOT NULL,
    action_name character varying(50) NOT NULL,
    sort_order integer NOT NULL,
    use_yn character varying(1) NOT NULL,
    creator character varying(50),
    create_dt timestamp(6) without time zone,
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    CONSTRAINT pk_pl_day_photo_actions PRIMARY KEY (action_code)
);

INSERT INTO pl_day_photo_actions (action_code, action_name, sort_order, use_yn, creator, create_dt, modifier, modify_dt) VALUES
    ('UPLOAD', '사진 등록', 1, 'Y', 'system-migration', CURRENT_TIMESTAMP, 'system-migration', CURRENT_TIMESTAMP),
    ('REPLACE', '사진 교체', 2, 'Y', 'system-migration', CURRENT_TIMESTAMP, 'system-migration', CURRENT_TIMESTAMP),
    ('COVER', '대표사진 지정', 3, 'Y', 'system-migration', CURRENT_TIMESTAMP, 'system-migration', CURRENT_TIMESTAMP),
    ('DELETE', '사진 삭제', 4, 'Y', 'system-migration', CURRENT_TIMESTAMP, 'system-migration', CURRENT_TIMESTAMP)
ON CONFLICT (action_code) DO NOTHING;

CREATE TABLE pl_day_photos (
    id character varying(26) NOT NULL,
    calendar_id character varying(26) NOT NULL,
    photo_date date NOT NULL,
    uploader_id character varying(26) NOT NULL,
    content_type character varying(50) NOT NULL,
    byte_size bigint NOT NULL,
    width integer NOT NULL,
    height integer NOT NULL,
    image_version integer NOT NULL,
    cover_yn character varying(1) NOT NULL,
    creator character varying(50),
    create_dt timestamp(6) without time zone NOT NULL,
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    CONSTRAINT pk_pl_day_photos PRIMARY KEY (id),
    CONSTRAINT fk_pl_day_photos_pl_calendars_calendar_id FOREIGN KEY (calendar_id) REFERENCES pl_calendars (id),
    CONSTRAINT ck_pl_day_photos_cover_yn CHECK (cover_yn IN ('Y', 'N'))
);

CREATE INDEX idx_pl_day_photos_calendar_id_photo_date ON pl_day_photos (calendar_id, photo_date, create_dt);
CREATE UNIQUE INDEX uq_pl_day_photos_calendar_id_photo_date_cover ON pl_day_photos (calendar_id, photo_date) WHERE cover_yn = 'Y';

CREATE TABLE pl_day_photo_logs (
    id character varying(26) NOT NULL,
    calendar_id character varying(26) NOT NULL,
    photo_date date NOT NULL,
    photo_id character varying(26) NOT NULL,
    action_code character varying(20) NOT NULL,
    actor_id character varying(26) NOT NULL,
    creator character varying(50),
    create_dt timestamp(6) without time zone NOT NULL,
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    CONSTRAINT pk_pl_day_photo_logs PRIMARY KEY (id),
    CONSTRAINT fk_pl_day_photo_logs_pl_calendars_calendar_id FOREIGN KEY (calendar_id) REFERENCES pl_calendars (id),
    CONSTRAINT fk_pl_day_photo_logs_pl_day_photo_actions_action_code FOREIGN KEY (action_code) REFERENCES pl_day_photo_actions (action_code)
);

CREATE INDEX idx_pl_day_photo_logs_calendar_id_photo_date ON pl_day_photo_logs (calendar_id, photo_date, create_dt);
