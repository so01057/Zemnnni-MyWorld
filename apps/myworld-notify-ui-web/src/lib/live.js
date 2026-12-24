/**
 * @파일명 : live
 * @설명 : 실시간 연결로 받은 이벤트를 화면 상태에 반영하는 순수 함수. 이벤트 모양은 docs/reference/services/notify.md "실시간 연결(SSE)".
 *        같은 알림이 두 번 올 수 있어(다시 붙을 때 서버가 다시 보낸다) 모든 함수는 두 번 불러도 결과가 같다.
 */
import { roomLabel } from './rooms.js';

const isText = (value) => typeof value === 'string' && value.length > 0;
const isCount = (value) => Number.isInteger(value) && value >= 0;

/*
 * 스트림 이벤트 하나({ event, data }) → 화면이 쓰는 메시지. 모르는 이벤트와 모양이 틀린 것은 null(버린다).
 * { type: 'notification', item } | { type: 'unread', unread: { unreadCount, rooms: [{ service, unreadCount }] } } | { type: 'reset' }
 */
export function parseStreamEvent({ event, data }) {
  if (event === 'reset') return { type: 'reset' };
  let body;
  try {
    body = JSON.parse(data);
  } catch {
    return null;
  }
  if (!body || typeof body !== 'object') return null;
  if (event === 'notification') {
    if (!isText(body.id) || !isText(body.service)) return null;
    return {
      type: 'notification',
      item: {
        id: body.id,
        service: body.service,
        title: typeof body.title === 'string' ? body.title : '',
        body: typeof body.body === 'string' ? body.body : '',
        path: typeof body.path === 'string' ? body.path : '',
        level: typeof body.level === 'string' ? body.level : 'info',
        occurredAt: typeof body.occurredAt === 'string' ? body.occurredAt : '',
        /* 방금 온 알림은 안 읽은 것이다. 읽음은 화면이 POST read로 바꾼다 */
        readYn: 'N',
        readAt: null,
      },
    };
  }
  if (event === 'unread') {
    if (!isCount(body.unreadCount) || !Array.isArray(body.rooms)) return null;
    const rooms = body.rooms.filter((r) => r && isText(r.service) && isCount(r.unreadCount))
      .map((r) => ({ service: r.service, unreadCount: r.unreadCount }));
    return { type: 'unread', unread: { unreadCount: body.unreadCount, rooms } };
  }
  return null;
}

const newestFirst = (a, b) => {
  const x = a.last?.id ?? '';
  const y = b.last?.id ?? '';
  return x < y ? 1 : x > y ? -1 : 0;
};

/*
 * 새 알림을 방 목록(GET /rooms의 data)에 반영한다: 그 방의 마지막 알림을 바꾸고, 방이 없으면 만들고, 마지막 알림이 새로운 방부터 다시 줄 세운다.
 * 안 읽은 수는 건드리지 않는다(바로 뒤따라오는 unread 이벤트가 정한다). 목록을 아직 못 읽었으면(null) 그대로 둔다.
 */
export function applyNotification(data, item) {
  if (!data) return data;
  const last = { id: item.id, title: item.title, occurredAt: item.occurredAt };
  const known = data.rooms.find((r) => r.service === item.service);
  if (known && (known.last?.id ?? '') >= item.id) return data;
  const rooms = known
    ? data.rooms.map((r) => (r === known ? { ...r, last } : r))
    : [...data.rooms, { service: item.service, unreadCount: 0, last }];
  return { ...data, rooms: [...rooms].sort(newestFirst) };
}

/*
 * 안 읽은 수를 방 목록에 반영한다. { data, stale }.
 * 이벤트의 rooms는 알림이 있는 방 전부다. 이벤트에 없는 방은 알림이 모두 지워진 것이라 목록에서 뺀다.
 * 목록에 없는 방이 이벤트에 있으면 마지막 알림을 모르므로 stale: true(부른 쪽이 GET /rooms로 다시 읽는다).
 */
export function applyUnread(data, unread) {
  if (!data) return { data, stale: false };
  const counts = new Map(unread.rooms.map((r) => [r.service, r.unreadCount]));
  const rooms = data.rooms.filter((r) => counts.has(r.service)).map((r) => (
    r.unreadCount === counts.get(r.service) ? r : { ...r, unreadCount: counts.get(r.service) }
  ));
  const stale = unread.rooms.some((r) => !data.rooms.some((known) => known.service === r.service));
  return { data: { ...data, unreadCount: unread.unreadCount, rooms }, stale };
}

/* 새 알림을 모아 한 번에 알리는 시간. 첫 알림이 온 뒤 이만큼 기다렸다가 그사이 온 것을 한 문장으로 알린다 */
export const ANNOUNCE_WINDOW_MS = 2000;

/*
 * 화면 읽기 프로그램에 알릴 한 문장. 하나면 방 이름과 제목, 여럿이면 개수와 방별 개수만 알린다(제목을 줄줄이 읽지 않는다).
 * items: [{ id, service, title }]. 같은 id는 한 번만 센다.
 */
export function batchAnnouncement(items) {
  const unique = [...new Map((items ?? []).map((n) => [n.id, n])).values()];
  if (unique.length === 0) return '';
  if (unique.length === 1) return `${roomLabel(unique[0].service)} 새 알림: ${unique[0].title}`;
  const perRoom = new Map();
  unique.forEach((n) => perRoom.set(n.service, (perRoom.get(n.service) ?? 0) + 1));
  const detail = [...perRoom].map(([service, count]) => `${roomLabel(service)} ${count}개`).join(', ');
  return `새 알림 ${unique.length}개가 왔어요. ${detail}`;
}

/* 이전 알림을 더 읽은 뒤 알릴 말. added는 새로 보이게 된 개수, hasNext는 더 옛 알림이 남았는지 */
export function olderAnnouncement(added, hasNext) {
  const head = added > 0 ? `이전 알림 ${added}개를 불러왔어요.` : '더 불러온 알림이 없어요.';
  return hasNext ? head : `${head} 가장 오래된 알림까지 봤어요.`;
}
