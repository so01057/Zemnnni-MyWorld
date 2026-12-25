/*
 * auth V10 (T-77c). 홈 화면 일정 카드의 소개를 "함께 쓰는 달력과 사진"으로 바꾼다. 할 일 기능이 없어졌다(T-77a, T-77b).
 *  - V6이 넣은 옛 문구 그대로일 때만 바꾼다. 관리자 화면에서 고친 값은 덮어쓰지 않는다.
 *  - description 한 칸만 바꾼다.
 *  되돌리기:
 *    UPDATE portal_services SET description = '일정과 할 일을 달력으로 함께 관리'
 *     WHERE service_key = 'plan' AND description = '함께 쓰는 달력과 사진';
 *    DELETE FROM flyway_schema_history WHERE version = '10';
 */
UPDATE portal_services
   SET description = '함께 쓰는 달력과 사진'
 WHERE service_key = 'plan'
   AND description = '일정과 할 일을 달력으로 함께 관리';
