/*
 * auth V3 (DM-1 2단계). API는 바뀌지 않는다.
 *  1. 이메일 중복 방지. 소셜 가입은 findByEmail로 기존 계정을 찾는데, 같은 이메일이 둘이면 조회가 실패한다
 *  2. 회원·역할에 매달린 행에 외래 키. 그 전에 지워진 회원에 남은 행(PR #9 이전 하드 삭제의 잔재)을 정리한다
 *     auth_user_app_icons는 회원 삭제 뒤에도 ORPHANED로 남아 정리 배치를 기다리고,
 *     auth_toss_verifications는 회원 삭제가 지우지 않는 인증 이력이라 외래 키를 걸지 않는다
 *  3. Hibernate가 자동으로 이름 붙인 유니크 제약을 규칙대로 이름 변경
 */

/* 1. 이메일. 빈 문자열은 값이 없는 것으로 보고 NULL로. 중복이 있으면 어떤 값인지 알리고 멈춘다 */
UPDATE auth_users SET email = NULL WHERE btrim(email) = '';

DO $$
DECLARE
    dup text;
BEGIN
    SELECT string_agg(email, ', ') INTO dup
    FROM (SELECT email FROM auth_users WHERE email IS NOT NULL GROUP BY email HAVING count(*) > 1) d;
    IF dup IS NOT NULL THEN
        RAISE EXCEPTION 'V3: auth_users.email 에 중복이 있다(%). 계정을 정리한 뒤 다시 배포한다', dup;
    END IF;
END $$;

ALTER TABLE auth_users ADD CONSTRAINT uq_auth_users_email UNIQUE (email);

/* 2. 고아 행 정리 후 외래 키. 회원 삭제는 자식 행을 먼저 지우므로 ON DELETE는 기본(NO ACTION)으로 둔다 */
DELETE FROM auth_user_oauth c WHERE NOT EXISTS (SELECT 1 FROM auth_users u WHERE u.id = c.user_id);
DELETE FROM auth_refresh_token c WHERE NOT EXISTS (SELECT 1 FROM auth_users u WHERE u.id = c.user_id);
DELETE FROM auth_user_preferences c WHERE NOT EXISTS (SELECT 1 FROM auth_users u WHERE u.id = c.user_id);
DELETE FROM auth_user_roles c
WHERE NOT EXISTS (SELECT 1 FROM auth_users u WHERE u.id = c.user_id)
   OR NOT EXISTS (SELECT 1 FROM auth_roles r WHERE r.id = c.role_id);

ALTER TABLE auth_user_oauth
    ADD CONSTRAINT fk_auth_user_oauth_user_id FOREIGN KEY (user_id) REFERENCES auth_users (id);
ALTER TABLE auth_refresh_token
    ADD CONSTRAINT fk_auth_refresh_token_user_id FOREIGN KEY (user_id) REFERENCES auth_users (id);
ALTER TABLE auth_user_preferences
    ADD CONSTRAINT fk_auth_user_preferences_user_id FOREIGN KEY (user_id) REFERENCES auth_users (id);
ALTER TABLE auth_user_roles
    ADD CONSTRAINT fk_auth_user_roles_user_id FOREIGN KEY (user_id) REFERENCES auth_users (id);
ALTER TABLE auth_user_roles
    ADD CONSTRAINT fk_auth_user_roles_role_id FOREIGN KEY (role_id) REFERENCES auth_roles (id);

/* 3. 제약 이름. 자동 이름은 환경마다 다를 수 있어 (테이블, 컬럼 하나) 유니크 제약을 찾아 바꾼다 */
DO $$
DECLARE
    target record;
    c text;
BEGIN
    FOR target IN
        SELECT * FROM (VALUES
            ('auth_app_default_icons', 'app_key', 'uq_auth_app_default_icons_app_key'),
            ('portal_services', 'service_key', 'uq_portal_services_service_key'),
            ('auth_roles', 'role_name', 'uq_auth_roles_role_name'),
            ('auth_user_preferences', 'user_id', 'uq_auth_user_preferences_user_id'),
            ('auth_users', 'login_id', 'uq_auth_users_login_id'),
            ('auth_refresh_token', 'token_hash', 'uq_auth_refresh_token_token_hash')
        ) AS t(tbl, col, new_name)
    LOOP
        SELECT con.conname INTO c
        FROM pg_constraint con
        JOIN pg_attribute att ON att.attrelid = con.conrelid AND att.attnum = con.conkey[1]
        WHERE con.conrelid = target.tbl::regclass AND con.contype = 'u'
          AND array_length(con.conkey, 1) = 1 AND att.attname = target.col;
        IF c IS NOT NULL AND c <> target.new_name THEN
            EXECUTE format('ALTER TABLE %I RENAME CONSTRAINT %I TO %I', target.tbl, c, target.new_name);
        END IF;
    END LOOP;
END $$;
