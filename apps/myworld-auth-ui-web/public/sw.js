const CACHE = 'auth-admin-v1';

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

/* 서비스 워커가 대신 받는 것은 같은 출처 GET뿐이다. 다른 출처(API 게이트웨이)와 GET이 아닌 요청은 브라우저에 그대로 맡긴다(스트림 포함) */
function relays(request) {
  return request.method === 'GET' && new URL(request.url).origin === self.location.origin;
}

/* 네트워크 우선. 실패하거나 중단되면 캐시를 찾고, 캐시에도 없으면 예외 대신 네트워크 오류 응답을 준다 */
function respond(request) {
  return fetch(request)
    .catch(() => caches.match(request))
    .then(res => res || Response.error())
    .catch(() => Response.error());
}

self.addEventListener('fetch', e => {
  if (!relays(e.request)) return;
  e.respondWith(respond(e.request));
});
