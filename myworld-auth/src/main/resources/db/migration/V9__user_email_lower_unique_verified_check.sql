/*
 * auth V9 (T-82b). 이메일은 앞뒤 공백을 떼고 소문자로 맞춘 값으로 저장하고, 대소문자만 다른 이메일의 계정이 둘 생기지 않게 한다.
 *  1. 앞뒤 공백과 대소문자만 다른 이메일의 계정이 이미 둘 이상 있으면 멈춘다. 몇 묶음인지만 알리고 이메일은 적지 않는다.
 *     마이그레이션은 한 트랜잭션이라 멈추면 아래 2~4도 적용되지 않는다. 운영 반영 전에 같은 수를 먼저 센다:
 *       SELECT count(*) FROM (SELECT 1 FROM auth_users WHERE email IS NOT NULL AND btrim(email) <> ''
 *                             GROUP BY lower(btrim(email)) HAVING count(*) > 1) d;
 *  2. 저장된 이메일을 앞뒤 공백을 떼고 소문자로 맞춘다. auth는 이 버전부터 맞춘 값으로 저장하고 저장된 값끼리 견준다.
 *     바뀌는 행 수: SELECT count(*) FROM auth_users WHERE email IS NOT NULL AND email <> lower(btrim(email));
 *  3. lower(email)에 유일 인덱스(값이 있는 행만). uq_auth_users_email(V3, 글자 그대로)은 그대로 둔다.
 *  4. email_verified_yn은 Y 또는 N만 받는다. 다른 Y/N 칸은 건드리지 않는다.
 *  되돌리기: auth를 이전 버전으로 내린 뒤
 *    DROP INDEX uq_auth_users_email_lower;
 *    ALTER TABLE auth_users DROP CONSTRAINT ck_auth_users_email_verified_yn;
 *    DELETE FROM flyway_schema_history WHERE version = '9';
 *  2에서 소문자로 맞춘 값은 원래 글자로 돌아가지 않는다(이전 버전의 auth는 소문자로 맞춰 견주므로 그대로 동작한다).
 *  인덱스와 제약을 남겨 둔 채 auth만 내려도 동작하지만, 그때 대소문자만 다른 이메일의 가입은 409가 아니라 500이 된다.
 */

/* 1. 중복 수를 센다. 0이 아니면 멈춘다 */
DO $$
DECLARE
    dup integer;
BEGIN
    SELECT count(*) INTO dup
    FROM (SELECT 1 FROM auth_users WHERE email IS NOT NULL AND btrim(email) <> ''
          GROUP BY lower(btrim(email)) HAVING count(*) > 1) d;
    IF dup > 0 THEN
        RAISE EXCEPTION 'V9: auth_users.email 에 앞뒤 공백·대소문자만 다른 중복이 % 묶음 있다. 계정을 정리한 뒤 다시 배포한다', dup;
    END IF;
END $$;

/* 2. 저장된 값을 맞춘다 */
UPDATE auth_users SET email = lower(btrim(email)) WHERE email IS NOT NULL AND email <> lower(btrim(email));

/* 3. 대소문자만 다른 이메일을 막는 유일 인덱스 */
CREATE UNIQUE INDEX uq_auth_users_email_lower ON auth_users (lower(email)) WHERE email IS NOT NULL AND email <> '';

/* 4. 확인 표식은 Y/N만 */
ALTER TABLE auth_users ADD CONSTRAINT ck_auth_users_email_verified_yn CHECK (email_verified_yn IN ('Y', 'N'));
