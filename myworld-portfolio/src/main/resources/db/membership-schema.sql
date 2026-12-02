-- ============================================================
-- [myworld-portfolio] 서비스 멤버십 & 접근 정책 테이블
-- ============================================================

/* 포트폴리오 서비스 정회원 테이블 */
CREATE TABLE IF NOT EXISTS pf_service_member (
    user_id    VARCHAR(26)  NOT NULL,
    status     VARCHAR(1)   NOT NULL DEFAULT 'Y',
    join_dt    TIMESTAMP    NOT NULL DEFAULT now(),
    modify_dt  TIMESTAMP,
    PRIMARY KEY (user_id)
);

/* 접근 정책 테이블 (관리자 메뉴에서 설정) */
CREATE TABLE IF NOT EXISTS pf_access_policy (
    policy_id     VARCHAR(26)   NOT NULL,
    path_pattern  VARCHAR(500)  NOT NULL,
    http_method   VARCHAR(10)   NOT NULL DEFAULT 'ANY',
    access_level  VARCHAR(30)   NOT NULL,
    description   VARCHAR(500),
    use_yn        VARCHAR(1)    NOT NULL DEFAULT 'Y',
    sort_order    INT           NOT NULL DEFAULT 0,
    create_dt     TIMESTAMP     NOT NULL DEFAULT now(),
    modify_dt     TIMESTAMP,
    PRIMARY KEY (policy_id)
);

/* 초기 접근 정책 시드 데이터.
   서비스가 먼저 떠서 JPA가 테이블을 만든 경우 create_dt에 기본값이 없으므로 값을 명시한다. */
INSERT INTO pf_access_policy (policy_id, path_pattern, http_method, access_level, description, use_yn, sort_order, create_dt)
SELECT v.*, CURRENT_TIMESTAMP FROM (VALUES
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
