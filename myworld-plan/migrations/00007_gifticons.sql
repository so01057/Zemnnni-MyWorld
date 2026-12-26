-- +goose Up

/*
 * plan 기프티콘 보관함. 캘린더 멤버가 그림을 올려 함께 보고, 쓴 것은 사용 완료로 표시한다.
 *  pl_gifticons: 기프티콘 한 장. 원본과 썸네일은 오브젝트 스토리지 plan/gifticons/<calendarId>/<id>/ 아래에 있다
 *  사용 완료는 used_yn = 'Y' 이고, 그때만 used_by(표시한 사람)와 used_dt(표시한 시각)가 있다
 * 캘린더가 지워지면 calendar.Purge 가 행을, 서비스가 스토리지의 파일을 지운다.
 */

CREATE TABLE pl_gifticons (
    id character varying(26) NOT NULL,
    calendar_id character varying(26) NOT NULL,
    uploader_id character varying(26) NOT NULL,
    title character varying(100),
    expire_date date,
    content_type character varying(50) NOT NULL,
    byte_size bigint NOT NULL,
    width integer NOT NULL,
    height integer NOT NULL,
    image_version integer NOT NULL,
    used_yn character varying(1) DEFAULT 'N' NOT NULL,
    used_by character varying(26),
    used_dt timestamp(6) without time zone,
    creator character varying(50),
    create_dt timestamp(6) without time zone NOT NULL,
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    CONSTRAINT pk_pl_gifticons PRIMARY KEY (id),
    CONSTRAINT fk_pl_gifticons_pl_calendars_calendar_id FOREIGN KEY (calendar_id) REFERENCES pl_calendars (id),
    CONSTRAINT ck_pl_gifticons_used_yn CHECK (used_yn IN ('Y', 'N')),
    CONSTRAINT ck_pl_gifticons_used_by_used_dt CHECK (
        (used_yn = 'Y' AND used_by IS NOT NULL AND used_dt IS NOT NULL)
        OR (used_yn = 'N' AND used_by IS NULL AND used_dt IS NULL)
    )
);

/* 안 쓴 것은 만료일 순, 쓴 것은 쓴 시각 순으로 읽는다 */
CREATE INDEX idx_pl_gifticons_calendar_id_used_yn_expire_date ON pl_gifticons (calendar_id, used_yn, expire_date, id);
CREATE INDEX idx_pl_gifticons_calendar_id_used_yn_used_dt ON pl_gifticons (calendar_id, used_yn, used_dt, id);

-- +goose Down

/* 기프티콘 행을 모두 지운다. 스토리지의 plan/gifticons/ 파일은 남으므로 되돌린 뒤 따로 지운다. */
DROP TABLE pl_gifticons;
