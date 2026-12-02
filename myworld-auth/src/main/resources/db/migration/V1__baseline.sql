/*
 * auth 스키마 기준선 (B-8). 2026-12-02 엔티티로 Hibernate가 만든 스키마를 pg_dump --schema-only로 뽑았다.
 * 이미 테이블이 있는 운영 DB에는 실행되지 않는다(baseline-on-migrate로 V1이 적용된 것으로 기록).
 * 빈 DB(로컬, CI, 새 환경)에서만 이 파일로 스키마를 만든다. 이 파일은 고치지 않는다. 변경은 V2부터 새 파일로.
 */

CREATE TABLE auth_app_default_icons (
    id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    app_key character varying(30) NOT NULL,
    storage_prefix character varying(255) NOT NULL
);

CREATE TABLE auth_refresh_token (
    id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    absolute_expires_dt timestamp(6) without time zone,
    expires_dt timestamp(6) without time zone NOT NULL,
    replaced_by_id character varying(26),
    revoked_yn character varying(1) NOT NULL,
    token_hash character varying(64) NOT NULL,
    user_id character varying(26) NOT NULL
);

CREATE TABLE auth_roles (
    id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    description character varying(100),
    role_name character varying(50) NOT NULL
);

CREATE TABLE auth_system_setting (
    setting_key character varying(100) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    description character varying(500),
    setting_value character varying(500) NOT NULL
);

CREATE TABLE auth_toss_verifications (
    id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    callback_url character varying(500),
    status character varying(20),
    user_id character varying(26),
    verification_id character varying(100),
    verified_birthday character varying(10),
    verified_name character varying(50),
    verified_phone character varying(20)
);

CREATE TABLE auth_user_app_icons (
    id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    app_key character varying(30) NOT NULL,
    orphaned_dt timestamp(6) without time zone,
    status character varying(20) NOT NULL,
    storage_prefix character varying(255) NOT NULL,
    user_id character varying(26) NOT NULL
);

CREATE TABLE auth_user_oauth (
    id character varying(26) NOT NULL,
    created_at timestamp(6) without time zone,
    email character varying(200),
    profile_img character varying(500),
    provider character varying(20) NOT NULL,
    provider_uid character varying(200) NOT NULL,
    user_id character varying(26) NOT NULL
);

CREATE TABLE auth_user_preferences (
    id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    accent_color character varying(7),
    dark_mode_yn character varying(1) NOT NULL,
    language character varying(10) NOT NULL,
    user_id character varying(26) NOT NULL
);

CREATE TABLE auth_user_roles (
    id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    role_id character varying(26) NOT NULL,
    user_id character varying(26) NOT NULL
);

CREATE TABLE auth_users (
    id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    auth_provider character varying(20) NOT NULL,
    email character varying(100),
    identity_verified character varying(1) NOT NULL,
    login_id character varying(50),
    nickname character varying(50) NOT NULL,
    oauth2_id character varying(200),
    password character varying(100),
    status character varying(20) NOT NULL,
    use_yn character varying(1) NOT NULL,
    CONSTRAINT auth_users_auth_provider_check CHECK (((auth_provider)::text = ANY ((ARRAY['LOCAL'::character varying, 'GOOGLE'::character varying, 'KAKAO'::character varying])::text[])))
);

CREATE TABLE portal_services (
    id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    category character varying(50),
    description character varying(500),
    icon character varying(100),
    name character varying(100) NOT NULL,
    service_key character varying(50) NOT NULL,
    sort_order integer,
    status character varying(20) NOT NULL,
    url character varying(500) NOT NULL,
    visible_yn character varying(1) NOT NULL
);

ALTER TABLE ONLY auth_app_default_icons
    ADD CONSTRAINT auth_app_default_icons_pkey PRIMARY KEY (id);

ALTER TABLE ONLY auth_refresh_token
    ADD CONSTRAINT auth_refresh_token_pkey PRIMARY KEY (id);

ALTER TABLE ONLY auth_roles
    ADD CONSTRAINT auth_roles_pkey PRIMARY KEY (id);

ALTER TABLE ONLY auth_system_setting
    ADD CONSTRAINT auth_system_setting_pkey PRIMARY KEY (setting_key);

ALTER TABLE ONLY auth_toss_verifications
    ADD CONSTRAINT auth_toss_verifications_pkey PRIMARY KEY (id);

ALTER TABLE ONLY auth_user_app_icons
    ADD CONSTRAINT auth_user_app_icons_pkey PRIMARY KEY (id);

ALTER TABLE ONLY auth_user_oauth
    ADD CONSTRAINT auth_user_oauth_pkey PRIMARY KEY (id);

ALTER TABLE ONLY auth_user_preferences
    ADD CONSTRAINT auth_user_preferences_pkey PRIMARY KEY (id);

ALTER TABLE ONLY auth_user_roles
    ADD CONSTRAINT auth_user_roles_pkey PRIMARY KEY (id);

ALTER TABLE ONLY auth_users
    ADD CONSTRAINT auth_users_pkey PRIMARY KEY (id);

ALTER TABLE ONLY auth_refresh_token
    ADD CONSTRAINT idx_refresh_token_hash UNIQUE (token_hash);

ALTER TABLE ONLY portal_services
    ADD CONSTRAINT portal_services_pkey PRIMARY KEY (id);

ALTER TABLE ONLY auth_app_default_icons
    ADD CONSTRAINT uk1gbcy0fquehlgviat8mvlmqn1 UNIQUE (app_key);

ALTER TABLE ONLY portal_services
    ADD CONSTRAINT uk_1ro7j0ke7twpuhw9psvwpbsnh UNIQUE (service_key);

ALTER TABLE ONLY auth_roles
    ADD CONSTRAINT uk_37946nphvatiu5dysytsi8kv UNIQUE (role_name);

ALTER TABLE ONLY auth_user_preferences
    ADD CONSTRAINT uk_d3n24qk8oxcp6jcnxn1j64jrg UNIQUE (user_id);

ALTER TABLE ONLY auth_users
    ADD CONSTRAINT uk_rfesfrgfd4uqwnuvce321bbel UNIQUE (login_id);

ALTER TABLE ONLY auth_user_roles
    ADD CONSTRAINT uq_auth_user_roles_user_id_role_id UNIQUE (user_id, role_id);

ALTER TABLE ONLY auth_user_oauth
    ADD CONSTRAINT uq_user_oauth_provider_uid UNIQUE (provider, provider_uid);

CREATE INDEX idx_refresh_token_user ON auth_refresh_token USING btree (user_id);

CREATE INDEX idx_user_app_icon_lookup ON auth_user_app_icons USING btree (user_id, app_key, status);


