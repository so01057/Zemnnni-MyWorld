-- +goose Up
-- Flyway V3__access_policy_seed.sql 과 같은 SQL 이다. 이미 Flyway 로 적용된 운영 DB 에서는 pgdb.AdoptFlyway 가 적용됨으로 기록해 다시 돌지 않는다.

/* ==========================================================================
   [myworld-portfolio] 접근 정책 초기 데이터 (Flyway V3, 예전 db/membership-schema.sql의 INSERT)
   테이블은 V1(빈 DB) 또는 기존 운영 DB에 이미 있다. 같은 policy_id가 있으면 건너뛴다.
   ========================================================================== */
INSERT INTO pf_access_policy (policy_id, path_pattern, http_method, access_level, description, use_yn, sort_order,
                              creator, create_dt, modifier, modify_dt)
SELECT v.*, 'system-migration', CURRENT_TIMESTAMP, 'system-migration', CURRENT_TIMESTAMP FROM (VALUES
    /* 공개 엔드포인트 */
    ('01JXMEMBPOLICY001111111111', '/health',                'GET', 'PUBLIC',         '헬스체크 - 공개',             'Y', 10),
    ('01JXMEMBPOLICY002222222222', '/api/v1/tech-stacks/**', 'GET', 'PUBLIC',         '기술 스택 조회 - 공개',        'Y', 20),
    ('01JXMEMBPOLICY003333333333', '/api/v1/codes/**',       'GET', 'PUBLIC',         '코드 조회 - 공개',             'Y', 30),

    /* 관리자 전용 */
    ('01JXMEMBPOLICY004444444444', '/api/v1/admin/**',       'ANY', 'ADMIN',          '어드민 API - 관리자 전용',     'Y', 50),

    /* 통합회원 전용 (로그인만 되면 사용 가능) */
    ('01JXMEMBPOLICY007777777777', '/api/v1/membership/**',  'ANY', 'AUTHENTICATED',  '서비스 가입/탈퇴 - 통합회원', 'Y', 90),

    /* 서비스 정회원 전용 */
    ('01JXMEMBPOLICY005555555555', '/api/v1/portfolios/**',  'ANY', 'SERVICE_MEMBER', '포트폴리오 CRUD - 정회원',     'Y', 100),
    ('01JXMEMBPOLICY006666666666', '/api/v1/job-sync/**',    'ANY', 'SERVICE_MEMBER', '구인구직 동기화 - 정회원',     'Y', 110)
) AS v (policy_id, path_pattern, http_method, access_level, description, use_yn, sort_order)
ON CONFLICT (policy_id) DO NOTHING;
