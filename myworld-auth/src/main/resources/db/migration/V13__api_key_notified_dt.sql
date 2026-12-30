/*
 * auth V13 (T-159g). 개인 API 키가 만들어졌다는 알림을 보낸 시각.
 *  - notified_dt: 아직 보내지 못했으면 NULL. auth의 5분 주기가 NULL인 키의 알림을 다시 보낸다.
 *  이미 있는 키는 보낸 것으로 친다(이 마이그레이션이 돈 시각을 적는다). 다른 칸과 다른 표는 바뀌지 않는다.
 *  되돌리기: auth를 이전 버전으로 내린 뒤
 *    ALTER TABLE auth_api_key DROP COLUMN notified_dt;
 *    DELETE FROM flyway_schema_history WHERE version = '13';
 *  (이전 버전의 auth는 이 칸을 읽지 않는다. 칸을 남겨 둔 채 auth만 내려도 동작하지만,
 *   그 사이 만든 키는 NULL이라 다시 올리면 그때 알림이 간다)
 */
ALTER TABLE auth_api_key ADD COLUMN notified_dt timestamp(6) without time zone;

UPDATE auth_api_key SET notified_dt = LOCALTIMESTAMP;
