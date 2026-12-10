-- +goose Up
-- Flyway V1__baseline.sql 과 같은 SQL 이다. 이미 Flyway 로 적용된 운영 DB 에서는 pgdb.AdoptFlyway 가 적용됨으로 기록해 다시 돌지 않는다.

/*
 * invest 스키마 기준선 (B-8). 2026-12-02 엔티티로 Hibernate가 만든 스키마를 pg_dump --schema-only로 뽑았다.
 * 이미 테이블이 있는 운영 DB에는 실행되지 않는다(baseline-on-migrate로 V1이 적용된 것으로 기록).
 * 빈 DB(로컬, CI, 새 환경)에서만 이 파일로 스키마를 만든다. 이 파일은 고치지 않는다. 변경은 새 V 파일로.
 */

CREATE TABLE inv_access_policy (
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
    CONSTRAINT inv_access_policy_access_level_check CHECK (((access_level)::text = ANY ((ARRAY['PUBLIC'::character varying, 'AUTHENTICATED'::character varying, 'SERVICE_MEMBER'::character varying, 'SERVICE_GRADE'::character varying, 'ADMIN'::character varying])::text[])))
);

CREATE TABLE inv_broker_api_config (
    config_id character varying(26) NOT NULL,
    api_type character varying(50) NOT NULL,
    broker_code character varying(20) NOT NULL,
    create_dt timestamp(6) without time zone NOT NULL,
    description character varying(200),
    http_method character varying(10) NOT NULL,
    modify_dt timestamp(6) without time zone,
    path character varying(500) NOT NULL,
    use_yn character varying(1) NOT NULL
);

CREATE TABLE inv_grade_master (
    grade_code character varying(20) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    grade_name character varying(50) NOT NULL,
    priority integer NOT NULL,
    use_yn character varying(1) NOT NULL
);

CREATE TABLE inv_notification_setting (
    id character varying(26) NOT NULL,
    active_yn character varying(1) NOT NULL,
    create_dt timestamp(6) without time zone NOT NULL,
    email_address character varying(255),
    email_yn character varying(1) NOT NULL,
    kakao_yn character varying(1) NOT NULL,
    label character varying(50),
    modify_dt timestamp(6) without time zone,
    notify_time character varying(5) NOT NULL,
    user_id character varying(26) NOT NULL
);

CREATE TABLE inv_service_member (
    user_id character varying(26) NOT NULL,
    creator character varying(50),
    grade character varying(20) NOT NULL,
    join_dt timestamp(6) without time zone NOT NULL,
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    status character varying(1) NOT NULL
);

CREATE TABLE inv_stock_master (
    stock_code character varying(20) NOT NULL,
    country character varying(5),
    market character varying(20),
    name_en character varying(150),
    name_kr character varying(100),
    stock_type character varying(10),
    sync_dt timestamp(6) without time zone,
    use_yn character varying(1) NOT NULL
);

CREATE TABLE inv_user_broker_key (
    id character varying(26) NOT NULL,
    account_no character varying(50),
    app_key character varying(1000) NOT NULL,
    app_secret character varying(1000) NOT NULL,
    broker_code character varying(20) NOT NULL,
    create_dt timestamp(6) without time zone NOT NULL,
    modify_dt timestamp(6) without time zone,
    nickname character varying(100),
    use_yn character varying(1) NOT NULL,
    user_id character varying(26) NOT NULL
);

CREATE TABLE inv_user_kakao_auth (
    id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone NOT NULL,
    kakao_access_token character varying(2000),
    kakao_refresh_token character varying(2000),
    kakao_token_expires_at timestamp(6) without time zone,
    modify_dt timestamp(6) without time zone,
    user_id character varying(26) NOT NULL
);

CREATE TABLE inv_watch_stock (
    id character varying(26) NOT NULL,
    country character varying(2),
    create_dt timestamp(6) without time zone NOT NULL,
    include_yn character varying(1) NOT NULL,
    setting_id character varying(26) NOT NULL,
    sort_order integer,
    stock_code character varying(20) NOT NULL,
    stock_name character varying(100)
);

ALTER TABLE ONLY inv_access_policy
    ADD CONSTRAINT inv_access_policy_pkey PRIMARY KEY (policy_id);

ALTER TABLE ONLY inv_broker_api_config
    ADD CONSTRAINT inv_broker_api_config_pkey PRIMARY KEY (config_id);

ALTER TABLE ONLY inv_grade_master
    ADD CONSTRAINT inv_grade_master_pkey PRIMARY KEY (grade_code);

ALTER TABLE ONLY inv_notification_setting
    ADD CONSTRAINT inv_notification_setting_pkey PRIMARY KEY (id);

ALTER TABLE ONLY inv_service_member
    ADD CONSTRAINT inv_service_member_pkey PRIMARY KEY (user_id);

ALTER TABLE ONLY inv_stock_master
    ADD CONSTRAINT inv_stock_master_pkey PRIMARY KEY (stock_code);

ALTER TABLE ONLY inv_user_broker_key
    ADD CONSTRAINT inv_user_broker_key_pkey PRIMARY KEY (id);

ALTER TABLE ONLY inv_user_kakao_auth
    ADD CONSTRAINT inv_user_kakao_auth_pkey PRIMARY KEY (id);

ALTER TABLE ONLY inv_watch_stock
    ADD CONSTRAINT inv_watch_stock_pkey PRIMARY KEY (id);

ALTER TABLE ONLY inv_user_kakao_auth
    ADD CONSTRAINT uk_992k3799b3cosy0l9gvp6q3b8 UNIQUE (user_id);

ALTER TABLE ONLY inv_broker_api_config
    ADD CONSTRAINT uq_inv_broker_api_config_broker_type UNIQUE (broker_code, api_type);

