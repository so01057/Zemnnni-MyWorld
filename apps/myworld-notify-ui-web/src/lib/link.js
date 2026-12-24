/**
 * @파일명 : link
 * @설명 : 알림을 눌렀을 때 갈 주소. 주소는 화면이 service로 정한 화면 주소(env) + 서버가 준 path다.
 *        path는 서버(notifyevent.Parse)가 이미 검사했지만 화면에서도 다시 본다(docs/reference/notification-events.md "path").
 *        DB에 직접 들어간 값이 있어도 myworld 밖으로 나가는 링크를 만들지 않는다.
 */
const MAX_PATH = 500;
/* 제어 문자(C0·DEL·C1), 줄 구분 문자, 방향 바꿈 문자(U+202A~U+202E, U+2066~U+2069) */
const FORBIDDEN = /[\u0000-\u001f\u007f-\u009f\u2028\u2029\u202a-\u202e\u2066-\u2069]/;

/* 써도 되는 path면 그대로, 아니면 빈 문자열 */
export function safePath(path) {
  if (typeof path !== 'string' || path === '') return '';
  if (!path.startsWith('/') || path.startsWith('//')) return '';
  if (path.includes('\\') || FORBIDDEN.test(path)) return '';
  if ([...path].length > MAX_PATH) return '';
  return path;
}

/* 화면 주소는 env에서 온 http(s) 주소만 받는다. origin만 쓴다 */
function originOf(base) {
  if (typeof base !== 'string' || base === '') return '';
  try {
    const url = new URL(base);
    return url.protocol === 'https:' || url.protocol === 'http:' ? url.origin : '';
  } catch {
    return '';
  }
}

/*
 * 알림 하나의 링크 주소. 누를 수 없는 알림이면 빈 문자열:
 * path가 비었거나 검사에 걸렸을 때, 그 service의 화면 주소가 없을 때, 합친 주소의 origin이 화면 주소와 다를 때.
 */
export function notificationHref(serviceUrls, service, path) {
  const safe = safePath(path);
  if (!safe) return '';
  const origin = originOf(Object.hasOwn(serviceUrls ?? {}, service) ? serviceUrls[service] : '');
  if (!origin) return '';
  try {
    const url = new URL(safe, origin);
    return url.origin === origin ? url.href : '';
  } catch {
    return '';
  }
}
