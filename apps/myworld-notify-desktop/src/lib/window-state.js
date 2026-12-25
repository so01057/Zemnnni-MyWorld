/**
 * @파일명 : window-state
 * @설명 : 기억해 둔 창 크기·위치를 지금 모니터에 맞게 고른다.
 */
export const DEFAULT_SIZE = { width: 480, height: 760 };
export const MIN_SIZE = { width: 360, height: 480 };

/* 제목 줄이 이만큼은 어느 모니터 안에 있어야 그 위치를 쓴다. 뗀 모니터에 있던 창이 화면 밖에 뜨지 않게 한다 */
const VISIBLE_WIDTH = 120;
const VISIBLE_HEIGHT = 40;

const isInt = (n) => Number.isInteger(n);

function titleBarVisible(rect, area) {
  if (!area || !isInt(area.x) || !isInt(area.y) || !isInt(area.width) || !isInt(area.height)) return false;
  const overlapX = Math.min(rect.x + rect.width, area.x + area.width) - Math.max(rect.x, area.x);
  const overlapY = Math.min(rect.y + VISIBLE_HEIGHT, area.y + area.height) - Math.max(rect.y, area.y);
  return overlapX >= VISIBLE_WIDTH && overlapY >= VISIBLE_HEIGHT;
}

/*
 * saved: 파일에서 읽은 값(없거나 깨졌을 수 있다). workAreas: 모니터마다 { x, y, width, height }.
 * → { width, height, x?, y?, maximized }. 위치를 쓸 수 없으면 x, y 를 빼서 가운데에 뜨게 한다.
 */
export function normalizeWindowState(saved, workAreas = []) {
  const s = saved && typeof saved === 'object' ? saved : {};
  const width = isInt(s.width) && s.width >= MIN_SIZE.width ? s.width : DEFAULT_SIZE.width;
  const height = isInt(s.height) && s.height >= MIN_SIZE.height ? s.height : DEFAULT_SIZE.height;
  const state = { width, height, maximized: s.maximized === true };
  if (isInt(s.x) && isInt(s.y) && workAreas.some((area) => titleBarVisible({ x: s.x, y: s.y, width }, area))) {
    state.x = s.x;
    state.y = s.y;
  }
  return state;
}
