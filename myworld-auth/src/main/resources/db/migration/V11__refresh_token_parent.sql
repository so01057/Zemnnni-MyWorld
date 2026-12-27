/*
 * auth V11 (T-134). 답을 받지 못한 갱신을 이어 가는 데 쓰는 칸.
 *  - parent_id: 이 토큰이 어느 토큰의 갱신에서 나왔는지. 로그인으로 처음 나온 토큰은 NULL이다.
 *  - resumed_dt: 유예가 지난 뒤 이어 간 토큰에 마지막으로 이어 간 시각을 쓴다.
 *  - discarded_dt: 이어 가면서 버린 토큰에 그 시각을 쓴다. 이 값이 있는 토큰이 다시 들어오면 그 사용자의 토큰을 모두 끊는다.
 *  계정 표에는 로그인 아이디 인덱스 lower(login_id)를 더한다(유일 인덱스가 아니다).
 *  이미 있는 행은 모두 NULL로 둔다(이미 갱신으로 바뀐 토큰은 이어 가지 않고 전과 같게 다룬다). 기존 행의 값은 바뀌지 않는다.
 *  되돌리기: auth를 이전 버전으로 내린 뒤
 *    DROP INDEX idx_auth_users_login_id_lower;
 *    DROP INDEX idx_refresh_token_parent;
 *    ALTER TABLE auth_refresh_token DROP COLUMN parent_id, DROP COLUMN resumed_dt, DROP COLUMN discarded_dt;
 *    DELETE FROM flyway_schema_history WHERE version = '11';
 *  (이전 버전의 auth는 이 칸들을 읽지 않으므로, 칸을 남겨 둔 채 auth만 내려도 동작한다)
 */
ALTER TABLE auth_refresh_token
    ADD COLUMN parent_id character varying(26),
    ADD COLUMN resumed_dt timestamp(6) without time zone,
    ADD COLUMN discarded_dt timestamp(6) without time zone;

CREATE INDEX idx_refresh_token_parent ON auth_refresh_token (parent_id);

CREATE INDEX idx_auth_users_login_id_lower ON auth_users (lower(login_id));
