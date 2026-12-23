const CACHE = 'blog-v2';

/* 로그인 없이 읽는 공개 글 API(GET). 화면과 출처가 다른 게이트웨이에 있어서 경로로 가린다. /admin/... 은 여기 없다 */
const PUBLIC_READ = /^\/api\/v1\/blog\/(?:posts(?:\/[^/]+(?:\/comments)?)?|categories|tags|series)$/;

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

/* 로그인한 사람의 요청인지. 게이트웨이는 Authorization 헤더와 access_token 쿼리로 토큰을 받는다 */
function carriesLogin(request, url) {
  return request.headers.has('Authorization') || url.searchParams.has('access_token');
}

function isPublicRead(request, url) {
  return /^https?:$/.test(url.protocol) && PUBLIC_READ.test(url.pathname) && request.credentials !== 'include';
}

/* 서비스 워커가 대신 받는 것은 같은 출처 GET과 공개 글 읽기뿐이다. 그 밖의 다른 출처(API 게이트웨이), GET이 아닌 요청,
   로그인한 사람의 요청은 브라우저에 그대로 맡긴다. 그래서 초안·관리 응답은 캐시에 들어가지도, 캐시에서 나오지도 않는다 */
function relays(request) {
  if (request.method !== 'GET') return false;
  const url = new URL(request.url);
  if (carriesLogin(request, url)) return false;
  return url.origin === self.location.origin || isPublicRead(request, url);
}

/* 캐시에 남겨도 되는 응답인지. 온전한 200이고 서버가 남기지 말라고 하지 않은 것만 남긴다 */
function keeps(res) {
  return res.status === 200 && !/no-store|private/i.test(res.headers.get('Cache-Control') || '');
}

function store(e, res) {
  try {
    if (!keeps(res)) return;
    const copy = res.clone();
    e.waitUntil(caches.open(CACHE).then(c => c.put(e.request, copy)).catch(() => {}));
  } catch (err) {
    /* 캐시에 못 남겨도 받은 응답은 그대로 돌려준다 */
  }
}

/* 네트워크 우선. 읽은 글은 캐시에 남겨 오프라인에서도 다시 열 수 있게 한다.
   실패하거나 중단되면 캐시를 찾고, 캐시에도 없으면 예외 대신 네트워크 오류 응답을 준다 */
function respond(e) {
  return fetch(e.request)
    .then(res => { store(e, res); return res; })
    .catch(() => caches.match(e.request))
    .then(res => res || Response.error())
    .catch(() => Response.error());
}

self.addEventListener('fetch', e => {
  if (!relays(e.request)) return;
  e.respondWith(respond(e));
});
