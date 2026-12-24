/*
 * 홈 포털 서비스 목록에 일정·블로그·알림을 더한다 (T-57p). V2의 네 줄과 같은 방식의 시드다.
 * ON CONFLICT DO NOTHING이라 관리자 화면에서 먼저 등록한 줄이 있으면 그 값을 지키고, 이미 있는 줄은 건드리지 않는다.
 * category는 홈 화면(apps/myworld-home-web의 CATEGORY_LABEL)이 이름표를 가진 값만 쓴다.
 */
INSERT INTO portal_services (id, service_key, name, description, url, icon, category, sort_order, visible_yn, status, creator, create_dt, modifier, modify_dt) VALUES
('01j0portalplan000000000000', 'plan',   'myworld Plan', '일정과 할 일을 달력으로 함께 관리',       'https://plan.zemnnni.com',   '📅', 'life',   5, 'Y', 'ACTIVE', 'system', CURRENT_TIMESTAMP, 'system', CURRENT_TIMESTAMP),
('01j0portalblog000000000000', 'blog',   'myworld Blog', '만들면서 배운 것을 기록하는 개발 블로그', 'https://blog.zemnnni.com',   '✍️', 'career', 6, 'Y', 'ACTIVE', 'system', CURRENT_TIMESTAMP, 'system', CURRENT_TIMESTAMP),
('01j0portalnotify0000000000', 'notify', 'myworld 알림', '서비스에서 온 알림을 한곳에서 확인',      'https://notify.zemnnni.com', '🔔', 'system', 7, 'Y', 'ACTIVE', 'system', CURRENT_TIMESTAMP, 'system', CURRENT_TIMESTAMP)
ON CONFLICT (service_key) DO NOTHING;
