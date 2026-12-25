/*
 * auth V8 (T-75). 리프레시 토큰이 갱신(rotate)으로 바뀐 시각을 남기는 칸.
 *  - rotated_dt: 갱신으로 새 토큰에 자리를 내준 토큰에만 그 시각을 쓴다. 로그아웃이나 전체 끊기로 끊긴 토큰은 NULL이다.
 *    여러 탭이 동시에 갱신할 때의 유예(30초)는 이 값이 있는 토큰에만 준다.
 *  이미 있는 행은 모두 NULL로 둔다(유예 없음). 칸 하나를 더할 뿐이라 기존 행의 다른 값은 바뀌지 않는다.
 *  되돌리기: auth를 이전 버전으로 내린 뒤
 *    ALTER TABLE auth_refresh_token DROP COLUMN rotated_dt;
 *    DELETE FROM flyway_schema_history WHERE version = '8';
 *  (이전 버전의 auth는 이 칸을 읽지 않으므로, 칸을 남겨 둔 채 auth만 내려도 동작한다)
 */
ALTER TABLE auth_refresh_token ADD COLUMN rotated_dt timestamp(6) without time zone;
