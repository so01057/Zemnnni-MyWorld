-- +goose Up
-- Flyway V1__baseline.sql 과 같은 SQL 이다. 이미 Flyway 로 적용된 운영 DB 에서는 pgdb.AdoptFlyway 가 적용됨으로 기록해 다시 돌지 않는다.

/*
 * portfolio 스키마 기준선 (B-8). 2026-12-02 엔티티로 Hibernate가 만든 스키마를 pg_dump --schema-only로 뽑았다.
 * 이미 테이블이 있는 운영 DB에는 실행되지 않는다(baseline-on-migrate로 V1이 적용된 것으로 기록).
 * 빈 DB(로컬, CI, 새 환경)에서만 이 파일로 스키마를 만든다. 이 파일은 고치지 않는다. 변경은 새 V 파일로.
 */

CREATE TABLE pf_access_policy (
    policy_id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    access_level character varying(30) NOT NULL,
    description character varying(500),
    http_method character varying(10) NOT NULL,
    path_pattern character varying(500) NOT NULL,
    required_grade character varying(20),
    sort_order integer NOT NULL,
    use_yn character varying(1) NOT NULL,
    CONSTRAINT pf_access_policy_access_level_check CHECK (((access_level)::text = ANY ((ARRAY['PUBLIC'::character varying, 'AUTHENTICATED'::character varying, 'SERVICE_MEMBER'::character varying, 'SERVICE_GRADE'::character varying, 'ADMIN'::character varying])::text[])))
);

CREATE TABLE pf_code (
    id character varying(26) NOT NULL,
    code character varying(50) NOT NULL,
    code_name character varying(100) NOT NULL,
    etc_yn character varying(1) NOT NULL,
    ext_json text,
    group_code character varying(50) NOT NULL,
    sort_order integer NOT NULL,
    use_yn character varying(1) NOT NULL
);

CREATE TABLE pf_code_group (
    id character varying(26) NOT NULL,
    group_code character varying(50) NOT NULL,
    group_name character varying(100) NOT NULL,
    use_yn character varying(1) NOT NULL
);

CREATE TABLE pf_grade_master (
    grade_code character varying(20) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    grade_name character varying(50) NOT NULL,
    priority integer NOT NULL,
    use_yn character varying(1) NOT NULL
);

CREATE TABLE pf_portfolio_link (
    id character varying(26) NOT NULL,
    link_label character varying(100) NOT NULL,
    link_type character varying(50) NOT NULL,
    link_url character varying(500) NOT NULL,
    portfolio_id character varying(26) NOT NULL,
    sort_order integer NOT NULL
);

CREATE TABLE pf_portfolios (
    id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    description character varying(1000),
    end_dt character varying(10),
    portfolio_name character varying(100) NOT NULL,
    project_role character varying(500),
    start_dt character varying(10),
    subtitle character varying(200),
    tech_stack character varying(500),
    use_yn character varying(1) NOT NULL,
    user_id character varying(26) NOT NULL
);

CREATE TABLE pf_service_member (
    user_id character varying(26) NOT NULL,
    creator character varying(50),
    grade character varying(20) NOT NULL,
    join_dt timestamp(6) without time zone NOT NULL,
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    status character varying(1) NOT NULL
);

CREATE TABLE pf_sync_history (
    id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone,
    message text,
    site_code character varying(30) NOT NULL,
    site_name character varying(50) NOT NULL,
    status character varying(20) NOT NULL,
    user_id character varying(26) NOT NULL
);

CREATE TABLE pf_tech_stacks (
    id character varying(26) NOT NULL,
    category character varying(50),
    code character varying(50) NOT NULL,
    name character varying(100) NOT NULL,
    use_yn character varying(1) NOT NULL
);

CREATE TABLE pf_user_profile (
    user_id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone,
    modify_dt timestamp(6) without time zone,
    summary text
);

ALTER TABLE ONLY pf_access_policy
    ADD CONSTRAINT pf_access_policy_pkey PRIMARY KEY (policy_id);

ALTER TABLE ONLY pf_code_group
    ADD CONSTRAINT pf_code_group_pkey PRIMARY KEY (id);

ALTER TABLE ONLY pf_code
    ADD CONSTRAINT pf_code_pkey PRIMARY KEY (id);

ALTER TABLE ONLY pf_grade_master
    ADD CONSTRAINT pf_grade_master_pkey PRIMARY KEY (grade_code);

ALTER TABLE ONLY pf_portfolio_link
    ADD CONSTRAINT pf_portfolio_link_pkey PRIMARY KEY (id);

ALTER TABLE ONLY pf_portfolios
    ADD CONSTRAINT pf_portfolios_pkey PRIMARY KEY (id);

ALTER TABLE ONLY pf_service_member
    ADD CONSTRAINT pf_service_member_pkey PRIMARY KEY (user_id);

ALTER TABLE ONLY pf_sync_history
    ADD CONSTRAINT pf_sync_history_pkey PRIMARY KEY (id);

ALTER TABLE ONLY pf_tech_stacks
    ADD CONSTRAINT pf_tech_stacks_pkey PRIMARY KEY (id);

ALTER TABLE ONLY pf_user_profile
    ADD CONSTRAINT pf_user_profile_pkey PRIMARY KEY (user_id);

ALTER TABLE ONLY pf_code_group
    ADD CONSTRAINT uk_hpd6jtbwqlbnwdvkujjltd6x5 UNIQUE (group_code);

ALTER TABLE ONLY pf_tech_stacks
    ADD CONSTRAINT uk_o1355tg13tasupy3rag8j0cvn UNIQUE (code);

ALTER TABLE ONLY pf_code
    ADD CONSTRAINT uq_pf_code_group_code_code UNIQUE (group_code, code);

