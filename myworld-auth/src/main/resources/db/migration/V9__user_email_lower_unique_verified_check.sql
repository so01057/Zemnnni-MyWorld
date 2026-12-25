/*
 * auth V9 (T-82b). 앞뒤 공백과 대소문자만 다른 이메일의 계정이 둘 생기지 않게 한다. 이미 저장된 행의 값은 바꾸지 않는다.
 *  1. 앞뒤 공백과 대소문자만 다른 이메일의 계정이 이미 둘 이상 있으면 멈춘다. 몇 묶음인지만 알리고 이메일은 적지 않는다.
 *     마이그레이션은 한 트랜잭션이라 멈추면 아래 2~3도 적용되지 않는다. 운영 반영 전에 같은 수를 먼저 센다:
 *       SELECT count(*) FROM (SELECT 1 FROM auth_users WHERE btrim(email) <> ''
 *                             GROUP BY lower(btrim(email)) HAVING count(*) > 1) d;
 *  2. lower(btrim(email))에 유일 인덱스(값이 있는 행만). uq_auth_users_email(V3, 글자 그대로)은 그대로 둔다.
 *     auth는 이 버전부터 새 이메일을 앞뒤 공백 없이 소문자로 저장하고, 조회는 lower(btrim(email))를 그 값과 견준다.
 *  3. email_verified_yn은 Y 또는 N만 받는다. 다른 Y/N 칸은 건드리지 않는다.
 *  되돌리기: auth를 이전 버전으로 내린 뒤
 *    DROP INDEX uq_auth_users_email_lower;
 *    ALTER TABLE auth_users DROP CONSTRAINT ck_auth_users_email_verified_yn;
 *    DELETE FROM flyway_schema_history WHERE version = '9';
 *  행의 값을 바꾸지 않으므로 데이터는 되돌릴 것이 없다.
 *  인덱스와 제약을 남겨 둔 채 auth만 내려도 동작하지만, 그때 대소문자만 다른 이메일의 가입은 409가 아니라 500이 된다.
 */

/* 1. 중복 수를 센다. 0이 아니면 멈춘다 */
DO $$
DECLARE
    dup integer;
BEGIN
    SELECT count(*) INTO dup
    FROM (SELECT 1 FROM auth_users WHERE btrim(email) <> ''
          GROUP BY lower(btrim(email)) HAVING count(*) > 1) d;
    IF dup > 0 THEN
        RAISE EXCEPTION 'V9: auth_users.email 에 앞뒤 공백·대소문자만 다른 중복이 % 묶음 있다. 계정을 정리한 뒤 다시 배포한다', dup;
    END IF;
END $$;

/* 2. 앞뒤 공백과 대소문자만 다른 이메일을 막는 유일 인덱스 */
CREATE UNIQUE INDEX uq_auth_users_email_lower ON auth_users (lower(btrim(email))) WHERE btrim(email) <> '';

/* 3. 확인 표식은 Y/N만 */
ALTER TABLE auth_users ADD CONSTRAINT ck_auth_users_email_verified_yn CHECK (email_verified_yn IN ('Y', 'N'));
