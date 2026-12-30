/**
 * @파일명 : arrivals
 * @설명 : 스트림으로 온 알림이 "새 알림"인지 가른다. 서버는 다시 붙을 때 이미 받은 알림을 한 번 더 보낼 수 있다
 *        (docs/reference/services/notify.md "이어 받기").
 */

/* 스트림으로 받은 알림 id를 이만큼 기억한다 */
export const SEEN_LIMIT = 500;

/*
 * 화면 읽기 프로그램에 말할 알림을 고른다. 로그인해 있는 동안 하나를 쓰고, 로그아웃하면 reset한다.
 * - mark(data): 처음 읽은 방 목록(GET /rooms의 data)의 방마다 마지막 알림 id를 기준으로 적는다. 두 번째부터는 아무것도 하지 않는다.
 *   다시 읽은 목록에는 끊긴 사이에 온 알림이 들어 있어, 그것까지 적으면 그 알림을 말하지 않게 된다.
 * - admit(item): 말할 알림이면 true. 이미 받은 id와, 그 방의 기준보다 크지 않은 id는 false. 기준에 없는 방은 말한다.
 *   seen은 한도에 차면 비우지만 기준은 남는다.
 */
export function createAnnounceGate(limit = SEEN_LIMIT) {
  const seen = new Set();
  let marks = null;
  return {
    mark(data) {
      if (marks || !data) return;
      marks = new Map(data.rooms.filter((r) => r.last?.id).map((r) => [r.service, r.last.id]));
    },
    admit(item) {
      if (seen.has(item.id)) return false;
      if (seen.size >= limit) seen.clear();
      seen.add(item.id);
      const known = marks?.get(item.service);
      return known === undefined || item.id > known;
    },
    reset() {
      seen.clear();
      marks = null;
    },
  };
}

/*
 * 방 화면의 "새 알림 n개"에 더할 수를 센다. 센 알림과 화면에서 내린 알림은 id로 기억해 다시 세지 않는다.
 * id 크기는 보지 않는다. 늦게 도착한 알림은 id가 작아도 새 알림이다.
 * - count(items): 처음 보는 안 읽은 알림 수. 센 것은 기억한다.
 * - drop(before, after): before에는 있고 after에는 없는(화면에서 내린) 알림을 기억한다.
 * - clear(): 맨 아래에서 새 쪽을 다시 읽었다.
 */
export function createNewTally() {
  const ids = new Set();
  return {
    count(items) {
      let added = 0;
      for (const item of items) {
        if (item.readYn === 'Y' || ids.has(item.id)) continue;
        ids.add(item.id);
        added += 1;
      }
      return added;
    },
    drop(before, after) {
      if (before === after) return;
      const kept = new Set(after.map((n) => n.id));
      before.forEach((n) => { if (!kept.has(n.id)) ids.add(n.id); });
    },
    clear() {
      ids.clear();
    },
  };
}
