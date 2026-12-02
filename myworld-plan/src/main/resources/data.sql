/* ==========================================================================
   [myworld-plan] 접근 정책 초기 마이그레이션 SQL (data.sql)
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
