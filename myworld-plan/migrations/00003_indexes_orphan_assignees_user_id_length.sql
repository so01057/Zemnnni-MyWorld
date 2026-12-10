-- +goose Up
-- Flyway V3__indexes_orphan_assignees_user_id_length.sql 과 같은 SQL 이다. 이미 Flyway 로 적용된 운영 DB 에서는 pgdb.AdoptFlyway 가 적용됨으로 기록해 다시 돌지 않는다.

/*
 * plan V3 (DM-1 2단계). 데이터 의미와 API는 바뀌지 않는다.
 *  1. 화면 조회와 10분 주기 알림 스케줄러가 거르는 컬럼에 인덱스
 *  2. 캘린더 멤버가 아니게 된 사람과 지워진 일정·규칙에 남은 담당자 행 정리 (PR #8 이전에 쌓인 것)
 *  3. user_id 길이를 다른 테이블과 같은 26자(ULID)로
 *  4. Hibernate가 자동으로 이름 붙인 초대 코드 유니크 제약을 규칙대로 이름 변경
 */

/* 1. 인덱스. 기존 UNIQUE의 선두 컬럼으로 이미 덮이는 것(calendar_members.calendar_id, event_assignees.event_id 등)은 빼고 */
CREATE INDEX idx_pl_events_calendar_id_start_dt ON pl_events (calendar_id, start_dt);
CREATE INDEX idx_pl_events_start_dt ON pl_events (start_dt);
CREATE INDEX idx_pl_events_original_locdate ON pl_events (original_locdate);
CREATE INDEX idx_pl_events_recurrence_group_id ON pl_events (recurrence_group_id);
CREATE INDEX idx_pl_event_comments_event_id_create_dt ON pl_event_comments (event_id, create_dt);
CREATE INDEX idx_pl_event_todos_event_id_sort_order ON pl_event_todos (event_id, sort_order);
CREATE INDEX idx_pl_event_todos_due_date ON pl_event_todos (due_date);
CREATE INDEX idx_pl_calendar_members_user_id ON pl_calendar_members (user_id);
CREATE INDEX idx_pl_recurrence_rules_calendar_id ON pl_recurrence_rules (calendar_id);
CREATE INDEX idx_pl_notifications_user_id_create_dt ON pl_notifications (user_id, create_dt);
CREATE INDEX idx_pl_period_markers_user_id_date ON pl_period_markers (user_id, date);
CREATE INDEX idx_pl_period_shares_owner_id ON pl_period_shares (owner_id);
CREATE INDEX idx_pl_period_shares_viewer_id ON pl_period_shares (viewer_id);
CREATE INDEX idx_pl_period_shares_invite_code ON pl_period_shares (invite_code);
CREATE INDEX idx_pl_push_subscriptions_user_id ON pl_push_subscriptions (user_id);

/* 2. 고아 담당자 정리 */
DELETE FROM pl_event_assignees a
WHERE NOT EXISTS (
    SELECT 1 FROM pl_events e
    JOIN pl_calendar_members m ON m.calendar_id = e.calendar_id AND m.user_id = a.user_id
    WHERE e.id = a.event_id
);

DELETE FROM pl_recurrence_rule_assignees a
WHERE NOT EXISTS (
    SELECT 1 FROM pl_recurrence_rules r
    JOIN pl_calendar_members m ON m.calendar_id = r.calendar_id AND m.user_id = a.user_id
    WHERE r.id = a.rule_id
);

/* 3. user_id 26자. 26자를 넘는 값이 있으면 어느 테이블인지 알리고 멈춘다(트랜잭션이라 위 변경도 함께 취소된다) */
-- +goose StatementBegin
DO $$
DECLARE
    t text;
    n bigint;
BEGIN
    FOREACH t IN ARRAY ARRAY['pl_event_notification_logs', 'pl_todo_notification_logs', 'pl_notifications',
                             'pl_period_markers', 'pl_push_subscriptions', 'pl_user_settings'] LOOP
        EXECUTE format('SELECT count(*) FROM %I WHERE length(user_id) > 26', t) INTO n;
        IF n > 0 THEN
            RAISE EXCEPTION 'V3: %.user_id 에 26자를 넘는 값이 %건 있다. 정리한 뒤 다시 배포한다', t, n;
        END IF;
    END LOOP;
END $$;
-- +goose StatementEnd

ALTER TABLE pl_event_notification_logs ALTER COLUMN user_id TYPE varchar(26);
ALTER TABLE pl_todo_notification_logs ALTER COLUMN user_id TYPE varchar(26);
ALTER TABLE pl_notifications ALTER COLUMN user_id TYPE varchar(26);
ALTER TABLE pl_period_markers ALTER COLUMN user_id TYPE varchar(26);
ALTER TABLE pl_push_subscriptions ALTER COLUMN user_id TYPE varchar(26);
ALTER TABLE pl_user_settings ALTER COLUMN user_id TYPE varchar(26);

/* 4. 제약 이름. 자동 이름은 환경마다 다를 수 있어 invite_code 하나만 가진 유니크 제약을 찾아 바꾼다 */
-- +goose StatementBegin
DO $$
DECLARE
    c text;
BEGIN
    SELECT con.conname INTO c
    FROM pg_constraint con
    JOIN pg_attribute att ON att.attrelid = con.conrelid AND att.attnum = con.conkey[1]
    WHERE con.conrelid = 'pl_calendars'::regclass AND con.contype = 'u'
      AND array_length(con.conkey, 1) = 1 AND att.attname = 'invite_code';
    IF c IS NOT NULL AND c <> 'uq_pl_calendars_invite_code' THEN
        EXECUTE format('ALTER TABLE pl_calendars RENAME CONSTRAINT %I TO uq_pl_calendars_invite_code', c);
    END IF;
END $$;
-- +goose StatementEnd
