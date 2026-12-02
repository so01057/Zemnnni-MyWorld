/* ==========================================================================
   [myworld-auth] 전사 마스터 역할(Role) 정보 초기 마이그레이션 SQL (data.sql)
   ========================================================================== */

/* 1. 일반 회원 등급 (ROLE_USER) 영속 데이터 적재 */
INSERT INTO auth_roles (id, role_name, description, creator, create_dt, modifier, modify_dt)
VALUES (
    '01hqp15roleuser00000000000', 
    'ROLE_USER', 
    '일반 회원 등급', 
    'system-migration', 
    CURRENT_TIMESTAMP, 
    'system-migration', 
    CURRENT_TIMESTAMP
)
ON CONFLICT (role_name) DO NOTHING;

/* 2. 프리미엄 정기구독 회원 등급 (ROLE_PREMIUM) 영속 데이터 적재 */
INSERT INTO auth_roles (id, role_name, description, creator, create_dt, modifier, modify_dt)
VALUES (
    '01hqp15rolepremium00000000', 
    'ROLE_PREMIUM', 
    '프리미엄 정기구독 회원 등급', 
    'system-migration', 
    CURRENT_TIMESTAMP, 
    'system-migration', 
    CURRENT_TIMESTAMP
)
ON CONFLICT (role_name) DO NOTHING;

/* 3. 최고 시스템 운영 관리 등급 (ROLE_ADMIN) 영속 데이터 적재 */
INSERT INTO auth_roles (id, role_name, description, creator, create_dt, modifier, modify_dt)
VALUES (
    '01hqp15roleadmin0000000000',
    'ROLE_ADMIN',
    '최고 시스템 운영 관리 등급',
    'system-migration',
    CURRENT_TIMESTAMP,
    'system-migration',
    CURRENT_TIMESTAMP
)
ON CONFLICT (role_name) DO NOTHING;

/* ==========================================================================
   포털 서비스 디렉터리 초기 데이터
   ========================================================================== */
INSERT INTO portal_services (id, service_key, name, description, url, icon, category, sort_order, visible_yn, status, creator, create_dt, modifier, modify_dt) VALUES
('01j0portalinvest0000000000', 'invest',    'myworld Invest',     '토스·KIS 등 멀티 브로커 포트폴리오를 실시간으로 통합 관리', 'https://invest.zemnnni.com',    '📈', 'finance', 1, 'Y', 'ACTIVE', 'system', CURRENT_TIMESTAMP, 'system', CURRENT_TIMESTAMP),
('01j0portalpfolio0000000000', 'portfolio', 'myworld Portfolio',  '기술 스택·기간·역할을 체계적으로 정리하는 개인 포트폴리오', 'https://portfolio.zemnnni.com', '📁', 'career',  2, 'Y', 'ACTIVE', 'system', CURRENT_TIMESTAMP, 'system', CURRENT_TIMESTAMP),
('01j0portalauth000000000000', 'auth',      'myworld ID',         '통합 계정 로그인 및 OAuth 연동 관리',                     'https://auth.zemnnni.com',      '🔑', 'system',  3, 'Y', 'ACTIVE', 'system', CURRENT_TIMESTAMP, 'system', CURRENT_TIMESTAMP),
('01j0portaladmin00000000000', 'admin',     'myworld Admin',      '서비스 운영 및 계정 관리 콘솔',                           'https://admin.zemnnni.com',     '⚙️', 'system',  4, 'Y', 'ACTIVE', 'system', CURRENT_TIMESTAMP, 'system', CURRENT_TIMESTAMP)
ON CONFLICT (service_key) DO NOTHING;

/* AI 터미널 포털(dev.zemnnni.com)은 폐기했다(Claude 원격 기능으로 대체). 이미 들어간 행도 지운다 */
DELETE FROM portal_services WHERE service_key = 'dev';
