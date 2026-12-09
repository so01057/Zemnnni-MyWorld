-- +goose Up
-- Flyway V6__drop_jobsync_tables.sql 과 같은 SQL 이다. 이미 Flyway 로 적용된 운영 DB 에서는 pgdb.AdoptFlyway 가 적용됨으로 기록해 다시 돌지 않는다.

/*
 * portfolio V6. 없어진 jobsync 기능이 쓰던 테이블 두 개를 지운다.
 * 이 테이블을 읽거나 쓰는 코드와 외래 키는 없고, 운영 DB 에서도 비어 있었다(2026-12-08 확인).
 * 이미 지워진 DB 에서도 다시 돌 수 있게 IF EXISTS 로 쓴다.
 */
DROP TABLE IF EXISTS pf_sync_history;
DROP TABLE IF EXISTS pf_user_profile;
