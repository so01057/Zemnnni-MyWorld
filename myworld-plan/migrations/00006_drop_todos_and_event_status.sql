-- +goose Up

/*
 * plan 할 일, 마감 임박 알림, 일정 진행 상태를 없앤다. 주인 결정(2026-12-25): 기능을 없애고 데이터도 지운다.
 *  1. pl_todo_notification_logs, pl_event_todos: 테이블과 그 안의 행을 지운다
 *  2. pl_user_settings.due_date_notification_yn: 마감 임박 알림을 켜고 끄던 칸
 *  3. pl_events.status: 일정의 진행 상태(TODO, IN_PROGRESS, DONE) 칸
 *  4. pl_notifications: 알림함에 남은 "마감 임박" 알림 줄. 제목은 서버가 정한 고정 글자라 제목으로 고른다
 * 다른 테이블과 칸은 건드리지 않는다. 일정, 반복 규칙, 댓글, 사진, "내일 일정" 알림과 그 기록은 그대로다.
 * 이 Up 은 되돌릴 수 없다. 아래 Down 은 테이블과 칸의 모양만 되살리고 지운 데이터는 되살리지 못한다.
 * 데이터가 필요하면 반영 전에 떠 둔 DB 덤프에서 복구한다.
 */

DROP TABLE pl_todo_notification_logs;
DROP TABLE pl_event_todos;
ALTER TABLE pl_user_settings DROP COLUMN due_date_notification_yn;
ALTER TABLE pl_events DROP COLUMN status;
DELETE FROM pl_notifications WHERE title = '마감 임박';

-- +goose Down

/*
 * 00005 까지 적용된 모양(baseline + 00003 의 인덱스와 user_id 26자)으로 테이블과 칸을 되살린다.
 * 데이터는 돌아오지 않는다: 할 일과 발송 기록은 빈 테이블이 되고, 일정 상태는 모두 기본값 'TODO',
 * 마감 임박 알림 설정은 비어(NULL, 켜짐으로 읽던 값) 있고, 지운 "마감 임박" 알림 줄도 없다.
 */

ALTER TABLE pl_events ADD COLUMN status character varying(20) DEFAULT 'TODO'::character varying NOT NULL;
ALTER TABLE pl_user_settings ADD COLUMN due_date_notification_yn character varying(1);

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
    sort_order integer NOT NULL,
    CONSTRAINT pl_event_todos_pkey PRIMARY KEY (id)
);

CREATE INDEX idx_pl_event_todos_event_id_sort_order ON pl_event_todos (event_id, sort_order);
CREATE INDEX idx_pl_event_todos_due_date ON pl_event_todos (due_date);

CREATE TABLE pl_todo_notification_logs (
    id character varying(26) NOT NULL,
    create_dt timestamp(6) without time zone,
    creator character varying(50),
    modifier character varying(50),
    modify_dt timestamp(6) without time zone,
    notified_date date NOT NULL,
    todo_id character varying(26) NOT NULL,
    user_id character varying(26) NOT NULL,
    CONSTRAINT pl_todo_notification_logs_pkey PRIMARY KEY (id),
    CONSTRAINT uq_pl_todo_notification_logs_todo_user_date UNIQUE (todo_id, user_id, notified_date)
);
