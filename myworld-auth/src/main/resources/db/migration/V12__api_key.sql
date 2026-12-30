/*
 * auth V12 (T-159a). 계정의 개인 API 키.
 *  - key_hash: 키 원문의 SHA-256 hex. 원문은 어디에도 저장하지 않는다.
 *  - key_prefix: 목록에서 알아보게 남기는 원문의 앞 8자
 *  - scopes: 이 키로 할 수 있는 일. 쉼표로 잇는다(아는 값은 auth의 ApiKeyScope)
 *  - last_used_dt: 게이트웨이가 Redis에 적은 시각을 auth가 옮긴 것. 쓴 적이 없으면 NULL
 *  - revoked_dt: 끊은 시각. 살아 있는 키는 NULL
 *  새 표 하나를 더할 뿐이라 이미 있는 표와 행은 바뀌지 않는다.
 *  되돌리기: auth를 이전 버전으로 내린 뒤
 *    DROP TABLE auth_api_key;
 *    DELETE FROM flyway_schema_history WHERE version = '12';
 *  (이전 버전의 auth는 이 표를 읽지 않는다. 표를 남겨 둔 채 auth만 내려도 동작하지만,
 *   그 사이 탈퇴한 사용자의 키 행은 지워지지 않고 남는다)
 */
CREATE TABLE auth_api_key (
    id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    user_id character varying(26) NOT NULL,
    name character varying(40) NOT NULL,
    key_hash character varying(64) NOT NULL,
    key_prefix character varying(8) NOT NULL,
    scopes character varying(200) NOT NULL,
    last_used_dt timestamp(6) without time zone,
    revoked_dt timestamp(6) without time zone,
    CONSTRAINT pk_auth_api_key PRIMARY KEY (id),
    CONSTRAINT uq_auth_api_key_key_hash UNIQUE (key_hash),
    CONSTRAINT fk_auth_api_key_user_id FOREIGN KEY (user_id) REFERENCES auth_users (id)
);

CREATE INDEX idx_auth_api_key_user_id ON auth_api_key (user_id);
