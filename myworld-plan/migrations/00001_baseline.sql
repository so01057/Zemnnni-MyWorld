-- +goose Up
-- Flyway V1__baseline.sql 과 같은 SQL 이다. 이미 Flyway 로 적용된 운영 DB 에서는 pgdb.AdoptFlyway 가 적용됨으로 기록해 다시 돌지 않는다.

/*
 * plan 스키마 기준선 (B-8). 2026-12-02 엔티티로 Hibernate가 만든 스키마를 pg_dump --schema-only로 뽑았다.
 * 이미 테이블이 있는 운영 DB에는 실행되지 않는다(baseline-on-migrate로 V1이 적용된 것으로 기록).
 * 빈 DB(로컬, CI, 새 환경)에서만 이 파일로 스키마를 만든다. 이 파일은 고치지 않는다. 변경은 V2부터 새 파일로.
 */

CREATE TABLE pl_access_policy (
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
    CONSTRAINT pl_access_policy_access_level_check CHECK (((access_level)::text = ANY ((ARRAY['PUBLIC'::character varying, 'AUTHENTICATED'::character varying, 'SERVICE_MEMBER'::character varying, 'SERVICE_GRADE'::character varying, 'ADMIN'::character varying])::text[])))
);

CREATE TABLE pl_calendar_members (
    id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    calendar_id character varying(26) NOT NULL,
    color character varying(20),
    member_role character varying(20) NOT NULL,
    nickname character varying(50),
    user_id character varying(26) NOT NULL
);

CREATE TABLE pl_calendars (
    id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    calendar_name character varying(100) NOT NULL,
    color character varying(20) NOT NULL,
    invite_code character varying(12) NOT NULL,
    owner_id character varying(26) NOT NULL,
    use_yn character varying(1) NOT NULL
);

CREATE TABLE pl_event_assignees (
    id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    event_id character varying(26) NOT NULL,
    user_id character varying(26) NOT NULL
);

CREATE TABLE pl_event_comments (
    id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    content character varying(1000) NOT NULL,
    event_id character varying(26) NOT NULL
);

CREATE TABLE pl_event_notification_logs (
    id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    event_id character varying(26) NOT NULL,
    notified_date date NOT NULL,
    user_id character varying(50) NOT NULL
);

CREATE TABLE pl_event_todos (
    id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    content character varying(500) NOT NULL,
    done_yn character varying(1) NOT NULL,
    due_date date,
    event_id character varying(26) NOT NULL,
    sort_order integer NOT NULL
);

CREATE TABLE pl_events (
    id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    adjust_direction character varying(10),
    all_day_yn character varying(1) NOT NULL,
    avoid_holiday_yn character varying(1),
    avoid_weekend_yn character varying(1),
    calendar_id character varying(26) NOT NULL,
    color character varying(20),
    end_dt timestamp(6) without time zone NOT NULL,
    memo character varying(2000),
    original_locdate date,
    recurrence_group_id character varying(26),
    recurrence_rule_id character varying(26),
    start_dt timestamp(6) without time zone NOT NULL,
    status character varying(20) DEFAULT 'TODO'::character varying NOT NULL,
    title character varying(200) NOT NULL
);

CREATE TABLE pl_grade_master (
    grade_code character varying(20) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    grade_name character varying(50) NOT NULL,
    priority integer NOT NULL,
    use_yn character varying(1) NOT NULL
);

CREATE TABLE pl_holidays (
    id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    date_name character varying(200) NOT NULL,
    is_holiday character varying(1) NOT NULL,
    locdate date NOT NULL,
    source_type character varying(20) NOT NULL,
    use_yn character varying(1) NOT NULL
);

CREATE TABLE pl_notifications (
    id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    body character varying(500) NOT NULL,
    event_id character varying(60),
    read_yn character varying(1) NOT NULL,
    title character varying(200) NOT NULL,
    user_id character varying(50) NOT NULL
);

CREATE TABLE pl_period_markers (
    id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    date date NOT NULL,
    type character varying(10) NOT NULL,
    use_yn character varying(1) NOT NULL,
    user_id character varying(50) NOT NULL
);

CREATE TABLE pl_period_shares (
    id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    invite_code character varying(20),
    label character varying(50),
    owner_id character varying(26) NOT NULL,
    use_yn character varying(1) NOT NULL,
    viewer_id character varying(26)
);

CREATE TABLE pl_push_subscriptions (
    id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    auth_key character varying(200) NOT NULL,
    endpoint character varying(1000) NOT NULL,
    p256dh_key character varying(500) NOT NULL,
    user_id character varying(50) NOT NULL
);

CREATE TABLE pl_recurrence_exclusions (
    id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    excluded_date date NOT NULL,
    rule_id character varying(26) NOT NULL
);

CREATE TABLE pl_recurrence_rule_assignees (
    id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    rule_id character varying(26) NOT NULL,
    user_id character varying(26) NOT NULL
);

CREATE TABLE pl_recurrence_rules (
    id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    adjust_direction character varying(10),
    all_day_yn character varying(1) NOT NULL,
    anchor_date date NOT NULL,
    anchor_start_dt timestamp(6) without time zone NOT NULL,
    avoid_holiday_yn character varying(1),
    avoid_weekend_yn character varying(1),
    calendar_id character varying(26) NOT NULL,
    color character varying(20),
    day_of_week integer,
    duration_minutes integer NOT NULL,
    memo character varying(2000),
    monthly_mode character varying(20),
    recurrence_type character varying(10) NOT NULL,
    title character varying(200) NOT NULL,
    until_date date,
    week_of_month integer,
    weekdays character varying(20)
);

CREATE TABLE pl_service_member (
    user_id character varying(26) NOT NULL,
    creator character varying(50),
    grade character varying(20) NOT NULL,
    join_dt timestamp(6) without time zone NOT NULL,
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    status character varying(1) NOT NULL
);

CREATE TABLE pl_todo_notification_logs (
    id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    notified_date date NOT NULL,
    todo_id character varying(26) NOT NULL,
    user_id character varying(50) NOT NULL
);

CREATE TABLE pl_user_settings (
    id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    default_cycle_length integer,
    due_date_notification_yn character varying(1),
    history_cycle_count integer,
    notification_time time(6) without time zone,
    show_anniversaries_yn character varying(1) NOT NULL,
    show_holidays_yn character varying(1) NOT NULL,
    show_period_yn character varying(1) NOT NULL,
    user_id character varying(50) NOT NULL
);

ALTER TABLE ONLY pl_access_policy
    ADD CONSTRAINT pl_access_policy_pkey PRIMARY KEY (policy_id);

ALTER TABLE ONLY pl_calendar_members
    ADD CONSTRAINT pl_calendar_members_pkey PRIMARY KEY (id);

ALTER TABLE ONLY pl_calendars
    ADD CONSTRAINT pl_calendars_pkey PRIMARY KEY (id);

ALTER TABLE ONLY pl_event_assignees
    ADD CONSTRAINT pl_event_assignees_pkey PRIMARY KEY (id);

ALTER TABLE ONLY pl_event_comments
    ADD CONSTRAINT pl_event_comments_pkey PRIMARY KEY (id);

ALTER TABLE ONLY pl_event_notification_logs
    ADD CONSTRAINT pl_event_notification_logs_pkey PRIMARY KEY (id);

ALTER TABLE ONLY pl_event_todos
    ADD CONSTRAINT pl_event_todos_pkey PRIMARY KEY (id);

ALTER TABLE ONLY pl_events
    ADD CONSTRAINT pl_events_pkey PRIMARY KEY (id);

ALTER TABLE ONLY pl_grade_master
    ADD CONSTRAINT pl_grade_master_pkey PRIMARY KEY (grade_code);

ALTER TABLE ONLY pl_holidays
    ADD CONSTRAINT pl_holidays_pkey PRIMARY KEY (id);

ALTER TABLE ONLY pl_notifications
    ADD CONSTRAINT pl_notifications_pkey PRIMARY KEY (id);

ALTER TABLE ONLY pl_period_markers
    ADD CONSTRAINT pl_period_markers_pkey PRIMARY KEY (id);

ALTER TABLE ONLY pl_period_shares
    ADD CONSTRAINT pl_period_shares_pkey PRIMARY KEY (id);

ALTER TABLE ONLY pl_push_subscriptions
    ADD CONSTRAINT pl_push_subscriptions_pkey PRIMARY KEY (id);

ALTER TABLE ONLY pl_recurrence_exclusions
    ADD CONSTRAINT pl_recurrence_exclusions_pkey PRIMARY KEY (id);

ALTER TABLE ONLY pl_recurrence_rule_assignees
    ADD CONSTRAINT pl_recurrence_rule_assignees_pkey PRIMARY KEY (id);

ALTER TABLE ONLY pl_recurrence_rules
    ADD CONSTRAINT pl_recurrence_rules_pkey PRIMARY KEY (id);

ALTER TABLE ONLY pl_service_member
    ADD CONSTRAINT pl_service_member_pkey PRIMARY KEY (user_id);

ALTER TABLE ONLY pl_todo_notification_logs
    ADD CONSTRAINT pl_todo_notification_logs_pkey PRIMARY KEY (id);

ALTER TABLE ONLY pl_user_settings
    ADD CONSTRAINT pl_user_settings_pkey PRIMARY KEY (id);

ALTER TABLE ONLY pl_calendars
    ADD CONSTRAINT uk_6eqol6wnwqimjcxsawwf5ylv2 UNIQUE (invite_code);

ALTER TABLE ONLY pl_calendar_members
    ADD CONSTRAINT uq_pl_calendar_members_calendar_user UNIQUE (calendar_id, user_id);

ALTER TABLE ONLY pl_event_assignees
    ADD CONSTRAINT uq_pl_event_assignees_event_user UNIQUE (event_id, user_id);

ALTER TABLE ONLY pl_event_notification_logs
    ADD CONSTRAINT uq_pl_event_notification_logs_event_user_date UNIQUE (event_id, user_id, notified_date);

ALTER TABLE ONLY pl_events
    ADD CONSTRAINT uq_pl_events_rule_original_locdate UNIQUE (recurrence_rule_id, original_locdate);

ALTER TABLE ONLY pl_holidays
    ADD CONSTRAINT uq_pl_holidays_locdate_source_name UNIQUE (locdate, source_type, date_name);

ALTER TABLE ONLY pl_push_subscriptions
    ADD CONSTRAINT uq_pl_push_subscriptions_endpoint UNIQUE (endpoint);

ALTER TABLE ONLY pl_recurrence_exclusions
    ADD CONSTRAINT uq_pl_recurrence_exclusions_rule_date UNIQUE (rule_id, excluded_date);

ALTER TABLE ONLY pl_recurrence_rule_assignees
    ADD CONSTRAINT uq_pl_recurrence_rule_assignees_rule_user UNIQUE (rule_id, user_id);

ALTER TABLE ONLY pl_todo_notification_logs
    ADD CONSTRAINT uq_pl_todo_notification_logs_todo_user_date UNIQUE (todo_id, user_id, notified_date);

ALTER TABLE ONLY pl_user_settings
    ADD CONSTRAINT uq_pl_user_settings_user_id UNIQUE (user_id);

