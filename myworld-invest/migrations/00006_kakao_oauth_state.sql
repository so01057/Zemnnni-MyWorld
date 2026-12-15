-- +goose Up
/*
 * 카카오 OAuth 1회용 state 저장소. Java KakaoConnectService 가 쓰던 테이블인데 Flyway V1~V5 어디에도
 * 생성 SQL 이 없었다. 컬럼은 그 서비스가 쓰는 state, user_id, expires_at, create_dt 그대로다.
 *   - state: UUID 를 하이픈 없이 쓴 32자 hex. 콜백에서 한 번 지우면서 user_id 를 돌려받는다.
 *   - expires_at, create_dt: 다른 inv_ 테이블처럼 timestamp(6) without time zone, UTC 벽시계.
 * 운영 DB 에 손으로 만든 같은 테이블이 이미 있을 수 있으므로 IF NOT EXISTS 로 만들고 기존 행은 건드리지 않는다.
 */
CREATE TABLE IF NOT EXISTS inv_kakao_oauth_state (
    state character varying(64) NOT NULL,
    user_id character varying(26) NOT NULL,
    expires_at timestamp(6) without time zone NOT NULL,
    create_dt timestamp(6) without time zone NOT NULL,
    CONSTRAINT inv_kakao_oauth_state_pkey PRIMARY KEY (state)
);
