/*
 * auth V4 (DM-1). 회원 탈퇴를 soft delete로 바꾼다.
 *  - withdrawn_dt: 탈퇴 시각
 *  - withdrawal_sent_yn: 탈퇴 이벤트를 Redis Stream에 보냈는지. auth_users가 보낼 목록(outbox) 역할을 한다
 *  기존 회원은 탈퇴 전이라 N이어도 보낼 대상이 아니다(status = 'DELETED'인 행만 보낸다)
 */
ALTER TABLE auth_users ADD COLUMN withdrawn_dt timestamp(6) without time zone;
ALTER TABLE auth_users ADD COLUMN withdrawal_sent_yn varchar(1) NOT NULL DEFAULT 'N';
