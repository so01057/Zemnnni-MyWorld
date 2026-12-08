/*
 * portfolio V6. 없어진 jobsync 기능이 쓰던 테이블 두 개를 지운다.
 * 이 테이블을 읽거나 쓰는 코드와 외래 키는 없고, 운영 DB 에서도 비어 있었다(2026-12-08 확인).
 * 이미 지워진 DB 에서도 다시 돌 수 있게 IF EXISTS 로 쓴다.
 */
DROP TABLE IF EXISTS pf_sync_history;
DROP TABLE IF EXISTS pf_user_profile;
