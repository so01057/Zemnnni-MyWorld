const CACHE = 'plan-v2';

/* 화면 껍데기(index.html)를 넣는 캐시 키는 이것 하나다. 화면 이동 주소(쿼리에 ?accessToken=... 이 올 수 있다)는 키로 쓰지 않는다 */
const SHELL = self.location.origin + '/index.html';

/* 정적 자산을 캐시에 남기는 개수. 넘으면 오래된 것부터 지운다.
   80: 가장 큰 빌드(blog, 파일 64개)가 통째로 들어가는 크기. 배포가 거듭돼 옛 해시 파일이 쌓이는 것을 막는다 */
const LIMITS = { static: 80 };

/* 파일 모양 경로(확장자로 끝남: /50x.html, /icon-192.svg). 이런 주소로 화면 이동을 해도 그 응답은 앱 껍데기가 아니다 */
const FILE_PATH = /\.[A-Za-z0-9]+$/;

/* 네트워크가 이 상태를 주면 지운 파일이므로 캐시에서도 지운다 */
const GONE = [403, 404, 410];

self.addEventListener('install', e => {
  e.waitUntil(self.skipWaiting());
});

self.addEventListener('activate', e => {
  e.waitUntil(
    caches.keys()
      .then(keys => Promise.all(keys.filter(k => k !== CACHE).map(k => caches.delete(k))))
      .then(() => self.clients.claim())
  );
});

/* 캐시 키가 어떤 종류인지. 개수 상한을 종류별로 센다 */
function kindOf(url) {
  return url.href === SHELL ? 'shell' : 'static';
}

/* 서비스 워커가 대신 받는 것은 같은 출처 GET뿐이다. 다른 출처(API 게이트웨이), GET이 아닌 요청,
   Authorization 헤더가 붙은 요청은 브라우저에 그대로 맡긴다(null, 스트림 포함). 로그인한 사람만 보는 응답은 캐시에 들어가지 않는다.
   돌려주는 key는 캐시 키다. 화면 이동은 늘 SHELL 하나이고, 쿼리가 붙은 정적 자산은 캐시에 넣지 않는다(key 없음).
   파일 모양 경로로 간 화면 이동은 정적 자산으로 다뤄 SHELL을 바꾸지 못한다. 오프라인에서 그 파일이 캐시에 없을 때만 SHELL을 읽는다(fallback) */
function target(request) {
  if (request.method !== 'GET' || request.headers.has('Authorization')) return null;
  const url = new URL(request.url);
  if (url.origin !== self.location.origin) return null;
  const key = url.search ? null : url.href;
  if (request.mode !== 'navigate') return { kind: 'static', key };
  if (url.pathname === '/index.html' || !FILE_PATH.test(url.pathname)) return { kind: 'shell', key: SHELL };
  return { kind: 'static', key, fallback: SHELL };
}

/* 캐시에 남겨도 되는 응답인지. 온전한 200이고 서버가 남기지 말라고 하지 않은 것만 남긴다 */
function keeps(res) {
  return res.status === 200 && !/no-store|private/i.test(res.headers.get('Cache-Control') || '');
}

/* 껍데기는 본문만 새 응답에 옮겨 담는다. 받은 응답을 그대로 넣으면 응답에 요청 주소(?accessToken=...)가 따라 들어간다.
   nginx가 index.html에 no-store를 붙여도 넣는다. 누구에게나 같은 공개 파일이고, 넣지 않으면 오프라인에서 화면이 열리지 않는다 */
function shellCopy(res) {
  const type = res.headers.get('Content-Type') || '';
  if (res.status !== 200 || !/^text\/html/i.test(type)) return null;
  return res.clone().blob().then(body => new Response(body, { headers: { 'Content-Type': type } }));
}

function trim(cache, kind) {
  const limit = LIMITS[kind];
  if (!limit) return undefined;
  return cache.keys().then(reqs => {
    const same = reqs.filter(r => kindOf(new URL(r.url)) === kind);
    return Promise.all(same.slice(0, Math.max(0, same.length - limit)).map(r => cache.delete(r)));
  });
}

/* 받은 응답을 캐시에 반영한다. 실패해도 받은 응답은 그대로 돌려줘야 하므로 예외를 밖으로 내지 않는다 */
function remember(t, res) {
  try {
    if (!t.key) return Promise.resolve();
    if (t.kind !== 'shell' && GONE.includes(res.status)) {
      return caches.open(CACHE).then(c => c.delete(t.key)).catch(() => {});
    }
    const copy = t.kind === 'shell' ? shellCopy(res) : keeps(res) ? res.clone() : null;
    if (!copy) return Promise.resolve();
    return Promise.resolve(copy)
      .then(body => caches.open(CACHE).then(c => c.put(t.key, body).then(() => trim(c, t.kind))))
      .catch(() => {});
  } catch (err) {
    return Promise.resolve();
  }
}

function cached(t) {
  const keys = [t.key, t.fallback].filter(Boolean);
  return caches.open(CACHE).then(c => keys.reduce((found, k) => found.then(hit => hit || c.match(k)), Promise.resolve(undefined)));
}

/* 네트워크 우선. 껍데기와 정적 자산은 캐시에 남겨 오프라인에서도 화면이 열리게 한다.
   캐시를 찾는 것은 네트워크가 실패하거나 중단됐을 때뿐이고, 캐시에도 없으면 예외 대신 네트워크 오류 응답을 준다.
   서버가 응답을 줬으면(5xx 포함) 껍데기든 자산이든 그 응답을 그대로 돌려준다 */
function respond(e, t) {
  return fetch(e.request)
    .then(res => {
      e.waitUntil(remember(t, res));
      return res;
    }, () => cached(t))
    .then(res => res || Response.error())
    .catch(() => Response.error());
}

self.addEventListener('fetch', e => {
  const t = target(e.request);
  if (!t) return;
  e.respondWith(respond(e, t));
});

/* 마감일 웹 푸시 수신 - 서버(NotificationService.notify)가 { title, body, url } JSON을 보낸다 */
self.addEventListener('push', e => {
  let data = {};
  try { data = e.data ? e.data.json() : {}; } catch (err) { data = {}; }
  const title = data.title || 'myworld Plan';
  const options = {
    body: data.body || '',
    icon: '/icon-192.svg',
    data: { url: data.url || '/' },
  };
  e.waitUntil(self.registration.showNotification(title, options));
});

/* 알림 클릭 시 이미 열린 탭이 있으면 포커스, 없으면 새 창으로 해당 일정 열기 */
self.addEventListener('notificationclick', e => {
  e.notification.close();
  const url = (e.notification.data && e.notification.data.url) || '/';
  e.waitUntil(
    self.clients.matchAll({ type: 'window' }).then(windowClients => {
      for (const client of windowClients) {
        if (client.url.includes(self.location.origin) && 'focus' in client) {
          return client.focus().then(() => client.navigate(url));
        }
      }
      if (self.clients.openWindow) return self.clients.openWindow(url);
    })
  );
});
