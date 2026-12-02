/* ==========================================================================
   [myworld-invest] 접근 정책 시드 (access-policy-seed.sql)
   inv_access_policy 테이블은 JPA(ddl-auto)가 만든다. 서비스가 한 번 뜬 뒤 실행한다.
   몇 번을 실행해도 같은 결과가 되도록 경로와 메서드가 이미 있으면 넣지 않는다.
   ========================================================================== */

/* /health는 k8s liveness/readiness/startup probe가 인증 없이 호출하므로 PUBLIC 필수 */
INSERT INTO inv_access_policy (policy_id, path_pattern, http_method, access_level, description, use_yn, sort_order, creator, create_dt, modifier, modify_dt)
SELECT '01j0investpolicyhealth0000', '/health', 'GET', 'PUBLIC', 'k8s liveness/readiness/startup probe', 'Y', 0,
       'system-migration', CURRENT_TIMESTAMP, 'system-migration', CURRENT_TIMESTAMP
WHERE NOT EXISTS (
    SELECT 1 FROM inv_access_policy WHERE path_pattern = '/health' AND http_method IN ('GET', 'ANY')
);
