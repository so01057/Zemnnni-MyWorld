/**
 * @작성자 : zemnnni
 * @파일명 : calendarView
 * @작성일 : 2026-12-26
 * @설명 : 일정 캘린더의 보기(월간·주간)를 주소(?view=)와 이 브라우저에 남기는 규칙. 주소가 먼저, 없으면 기억한 값, 그것도 없으면 월간이다.
 */
export const CALENDAR_VIEWS = [{ value: 'month', label: '월간' }, { value: 'week', label: '주간' }];
export const VIEW_STORAGE_KEY = 'planCalendarView';

const known = (value) => (CALENDAR_VIEWS.some((v) => v.value === value) ? value : null);

export function resolveView(search, storage) {
  const fromUrl = known(new URLSearchParams(search).get('view'));
  if (fromUrl) return fromUrl;
  try {
    return known(storage?.getItem(VIEW_STORAGE_KEY)) ?? 'month';
  } catch {
    return 'month';
  }
}

export function rememberView(storage, view) {
  try {
    storage?.setItem(VIEW_STORAGE_KEY, view);
  } catch (e) {
    console.warn('[calendarView] 고른 보기를 이 브라우저에 남기지 못했다', e?.name);
  }
}

const toSearch = (params) => (params.size > 0 ? `?${params}` : '');

export function searchWithView(search, view) {
  const params = new URLSearchParams(search);
  params.set('view', view);
  return toSearch(params);
}

/* 한 번 쓴 딥링크 값(eventId, joinCode)만 지우고 보기는 남긴다 */
export function searchWithout(search, name) {
  const params = new URLSearchParams(search);
  params.delete(name);
  return toSearch(params);
}

/*
 * 보기를 바꾼다. 지금 주소에 앞 보기를 먼저 적어 두고 새 주소를 쌓아야, 뒤로 갔을 때 주소만 보고 앞 보기로 돌아간다
 * (적지 않으면 기억한 값, 곧 방금 고른 보기가 다시 나온다).
 */
export function pushView({ history, location, storage }, from, to) {
  history.replaceState(history.state, '', location.pathname + searchWithView(location.search, from));
  history.pushState({}, '', location.pathname + searchWithView(location.search, to));
  rememberView(storage, to);
}
