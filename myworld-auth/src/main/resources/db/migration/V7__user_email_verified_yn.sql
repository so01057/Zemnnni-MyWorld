/*
 * auth V7 (T-66b). 통합계정의 이메일이 "소셜 쪽이 확인했다고 알려 준 이메일"로 저장된 것인지 남기는 표식.
 *  - email_verified_yn: 소셜 가입 때 확인된 이메일을 저장하면서 Y로 쓴다. 이미 이어진 소셜 계정으로 로그인할 때
 *    소셜 쪽이 확인한 이메일이 저장된 이메일과 같으면 Y로 올린다. 그 밖은 N
 *  이미 있는 행은 확인 여부를 알 수 없어 모두 N으로 둔다(기본값). 이메일이 있다는 것만으로 Y로 바꾸지 않는다.
 *  같은 이메일의 다른 소셜 계정을 잇는 판단은 이 값이 Y인 계정만 대상으로 한다.
 *  칸 하나를 더할 뿐이라 기존 행의 다른 값은 바뀌지 않는다.
 *  되돌리기: auth를 이전 버전으로 내린 뒤
 *    ALTER TABLE auth_users DROP COLUMN email_verified_yn;
 *    DELETE FROM flyway_schema_history WHERE version = '7';
 *  (이전 버전의 auth는 이 칸을 읽지 않으므로, 칸을 남겨 둔 채 auth만 내려도 동작한다)
 */
ALTER TABLE auth_users ADD COLUMN email_verified_yn varchar(1) NOT NULL DEFAULT 'N';
