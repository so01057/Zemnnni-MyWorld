/**
 * @작성자 : zemnnni
 * @파일명 : eventFocus
 * @작성일 : 2026-12-16
 * @설명 : 달력(월간·주간)의 일정 막대로 연 수정 창을 닫은 뒤 포커스를 둘 자리. 저장·삭제로 막대가 다시 그려져 연 막대가 사라졌을 때의
 *        대체 대상을 고른다. querySelector와 몇 가지 속성만 쓰므로 node:test로 확인한다.
 */
/* 속성 선택자 값 안의 따옴표·역슬래시를 막는다(CSS.escape가 없는 환경도 같게) */
function quoteAttr(value) {
  return `"${String(value).replace(/["\\]/g, '\\$&')}"`;
}

/* 그 날짜를 대신하는 자리: 월 칸, 주간 시간표의 날짜 머리, 휴대폰 주간 목록의 날짜 제목 가운데 지금 그려진 것 */
export function dayAnchor(root, dayKey) {
  for (const name of ['calendar-cell', 'week-head-day', 'week-list-day']) {
    const found = root.querySelector(`.${name}[data-day=${quoteAttr(dayKey)}]`);
    if (found) return found;
  }
  return null;
}

/*
 * 연 막대가 사라졌을 때 갈 자리. 같은 일정 id의 새 막대(그 날짜 칸 안의 것을 먼저, 없으면 다른 날의 것),
 * 없으면 그 날짜 칸(칸이 포커스를 받지 못하면 칸 안의 첫 포커스 대상, focusableSelector는 ui-common FOCUSABLE). 모두 없으면 null.
 */
export function eventReturnTarget(root, eventId, dayKey, focusableSelector) {
  if (!root) return null;
  const cell = dayKey ? dayAnchor(root, dayKey) : null;
  if (eventId != null) {
    const bar = `[data-event-id=${quoteAttr(eventId)}]`;
    const found = cell?.querySelector(bar) ?? root.querySelector(bar);
    if (found) return found;
  }
  if (!cell) return null;
  if (cell.tabIndex >= 0) return cell;
  return cell.querySelector(focusableSelector) ?? null;
}

/* 포커스가 갈 곳을 잃었는지(body에 있거나, 가진 요소가 화면에서 사라짐) */
export function focusLost(active, body) {
  return !active || active === body || !active.isConnected;
}
