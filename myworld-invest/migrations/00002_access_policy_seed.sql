-- +goose Up
-- Flyway V2__access_policy_seed.sql 과 같은 SQL 이다. 이미 Flyway 로 적용된 운영 DB 에서는 pgdb.AdoptFlyway 가 적용됨으로 기록해 다시 돌지 않는다.

/* ==========================================================================
   [myworld-invest] 접근 정책 시드 (Flyway V2, 예전 db/access-policy-seed.sql)
   운영 DB에 같은 경로·메서드 정책이 이미 있으면 넣지 않는다.
   ========================================================================== */

/* /health는 k8s liveness/readiness/startup probe가 인증 없이 호출하므로 PUBLIC 필수 */
INSERT INTO inv_access_policy (policy_id, path_pattern, http_method, access_level, description, use_yn, sort_order, creator, create_dt, modifier, modify_dt)
SELECT '01j0investpolicyhealth0000', '/health', 'GET', 'PUBLIC', 'k8s liveness/readiness/startup probe', 'Y', 0,
       'system-migration', CURRENT_TIMESTAMP, 'system-migration', CURRENT_TIMESTAMP
WHERE NOT EXISTS (
    SELECT 1 FROM inv_access_policy WHERE path_pattern = '/health' AND http_method IN ('GET', 'ANY')
);
