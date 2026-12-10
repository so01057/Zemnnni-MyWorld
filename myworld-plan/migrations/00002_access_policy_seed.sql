-- +goose Up
-- Flyway V2__access_policy_seed.sql 과 같은 SQL 이다. 이미 Flyway 로 적용된 운영 DB 에서는 pgdb.AdoptFlyway 가 적용됨으로 기록해 다시 돌지 않는다.

/* ==========================================================================
   [myworld-plan] 접근 정책 초기 데이터 (Flyway V2, 예전 data.sql). 운영 DB에 이미 있으면 ON CONFLICT로 건너뛴다
   ========================================================================== */

/* /health는 k8s liveness/readiness/startup probe가 인증 없이 호출하므로 PUBLIC 필수 */
INSERT INTO pl_access_policy (policy_id, path_pattern, http_method, access_level, description, use_yn, sort_order, creator, create_dt, modifier, modify_dt)
VALUES (
    '01j0planpolicyhealth000000',
    '/health',
    'GET',
    'PUBLIC',
    'k8s liveness/readiness/startup probe',
    'Y',
    0,
    'system-migration',
    CURRENT_TIMESTAMP,
    'system-migration',
    CURRENT_TIMESTAMP
)
ON CONFLICT (policy_id) DO NOTHING;
