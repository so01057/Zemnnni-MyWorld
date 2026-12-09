-- +goose Up
-- Flyway V2__reconcile_membership_tables.sql 과 같은 SQL 이다. 이미 Flyway 로 적용된 운영 DB 에서는 pgdb.AdoptFlyway 가 적용됨으로 기록해 다시 돌지 않는다.

/*
 * portfolio V2 (B-8). 예전 db/membership-schema.sql로 먼저 만들어진 DB를 엔티티에 맞춘다. 빈 DB(V1)에서는 아무것도 바꾸지 않는다. 시드(V3)가 creator를 쓰므로 그보다 먼저 돈다.
 * 그 SQL에는 pf_service_member.grade·creator·modifier, pf_access_policy.required_grade·creator·modifier가 없었다.
 * Hibernate update는 행이 있는 테이블에 NOT NULL 컬럼(grade)을 추가하지 못하므로 운영에 빠져 있을 수 있다.
 * 기존 회원의 등급은 엔티티 기본값과 같은 MEMBER로 채운다.
 */
ALTER TABLE pf_service_member ADD COLUMN IF NOT EXISTS grade varchar(20);
ALTER TABLE pf_service_member ADD COLUMN IF NOT EXISTS creator varchar(50);
ALTER TABLE pf_service_member ADD COLUMN IF NOT EXISTS modifier varchar(50);
UPDATE pf_service_member SET grade = 'MEMBER' WHERE grade IS NULL;
ALTER TABLE pf_service_member ALTER COLUMN grade SET NOT NULL;

ALTER TABLE pf_access_policy ADD COLUMN IF NOT EXISTS required_grade varchar(20);
ALTER TABLE pf_access_policy ADD COLUMN IF NOT EXISTS creator varchar(50);
ALTER TABLE pf_access_policy ADD COLUMN IF NOT EXISTS modifier varchar(50);
