-- +goose Up
-- Flyway V4__indexes_watch_stock_fk_constraint_names.sql 과 같은 SQL 이다. 이미 Flyway 로 적용된 운영 DB 에서는 pgdb.AdoptFlyway 가 적용됨으로 기록해 다시 돌지 않는다.

/*
 * invest V4 (DM-1 2단계). API는 바뀌지 않는다.
 *  1. 화면 조회와 알림 스케줄러가 거르는 컬럼에 인덱스
 *  2. 관심 종목 → 알림 설정 외래 키. 설정 삭제는 관심 종목을 먼저 지우므로 ON DELETE는 기본값.
 *     그 전에 지워진 설정에 남은 관심 종목을 정리한다
 *     등급(grade, required_grade)은 관리자가 등급을 지울 수 있어 외래 키를 걸지 않는다(걸면 삭제가 500으로 바뀐다)
 *  3. Hibernate가 자동으로 이름 붙인 유니크 제약을 규칙대로 이름 변경
 */

/* 1. 인덱스 */
CREATE INDEX idx_inv_notification_setting_user_id ON inv_notification_setting (user_id);
CREATE INDEX idx_inv_notification_setting_notify_time ON inv_notification_setting (notify_time);
CREATE INDEX idx_inv_watch_stock_setting_id ON inv_watch_stock (setting_id);
CREATE INDEX idx_inv_user_broker_key_user_id ON inv_user_broker_key (user_id);

/* 2. 고아 관심 종목 정리 후 외래 키 */
DELETE FROM inv_watch_stock w WHERE NOT EXISTS (SELECT 1 FROM inv_notification_setting s WHERE s.id = w.setting_id);

ALTER TABLE inv_watch_stock
    ADD CONSTRAINT fk_inv_watch_stock_setting_id FOREIGN KEY (setting_id) REFERENCES inv_notification_setting (id);

/* 3. 제약 이름. 자동 이름은 환경마다 다를 수 있어 (테이블, 컬럼 하나)로 찾아 바꾼다 */
-- +goose StatementBegin
DO $$
DECLARE
    c text;
BEGIN
    SELECT con.conname INTO c
    FROM pg_constraint con
    JOIN pg_attribute att ON att.attrelid = con.conrelid AND att.attnum = con.conkey[1]
    WHERE con.conrelid = 'inv_user_kakao_auth'::regclass AND con.contype = 'u'
      AND array_length(con.conkey, 1) = 1 AND att.attname = 'user_id';
    IF c IS NOT NULL AND c <> 'uq_inv_user_kakao_auth_user_id' THEN
        EXECUTE format('ALTER TABLE inv_user_kakao_auth RENAME CONSTRAINT %I TO uq_inv_user_kakao_auth_user_id', c);
    END IF;
END $$;
-- +goose StatementEnd
