const CACHE = 'plan-v1';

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
