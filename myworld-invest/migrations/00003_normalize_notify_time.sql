-- +goose Up
-- Flyway V3__normalize_notify_time.sql 과 같은 SQL 이다. 이미 Flyway 로 적용된 운영 DB 에서는 pgdb.AdoptFlyway 가 적용됨으로 기록해 다시 돌지 않는다.

/*
 * invest V3 (DM-1). 알림 시각을 스케줄러가 찾는 HH:mm으로 맞춘다.
 * PR #10 이전에는 형식 검증이 없어 "9:00", " 7:05 " 같은 값이 저장될 수 있었고, 그 알림은 발송되지 않았다.
 * 한 자리 시와 공백만 고친다. 범위를 벗어난 값(예: 25:00)은 그대로 두고 알림을 끈다(사용자가 다시 정하게).
 */
UPDATE inv_notification_setting
SET notify_time = lpad(split_part(btrim(notify_time), ':', 1), 2, '0') || ':' || split_part(btrim(notify_time), ':', 2)
WHERE btrim(notify_time) ~ '^[0-9]{1,2}:[0-9]{2}$'
  AND notify_time <> lpad(split_part(btrim(notify_time), ':', 1), 2, '0') || ':' || split_part(btrim(notify_time), ':', 2);

UPDATE inv_notification_setting
SET active_yn = 'N'
WHERE notify_time IS NULL
   OR notify_time !~ '^([01][0-9]|2[0-3]):[0-5][0-9]$';
