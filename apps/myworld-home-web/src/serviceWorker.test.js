import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';

/* 화면 앱 9개의 public/sw.js를 가짜 서비스 워커 환경에서 그대로 돌려 본다.
   sw.js는 번들되지 않는 파일이라 import할 수 없어서, 읽어서 node:vm으로 실행하고 fetch 이벤트를 넣는다. 주소와 값은 모두 지어낸 것이다 */
const APPS = ['admin-ui-web', 'auth-ui-web', 'blog-ui-web', 'home-web', 'invest-ui-web', 'notify-ui-web', 'plan-ui-web', 'portfolio-ui-web', 'yuunnmy-ui-web'];
const WEB = 'https://web.example.test';
const API = 'https://api.example.test';

const source = (app) => readFileSync(new URL(`../../myworld-${app}/public/sw.js`, import.meta.url), 'utf8');

const request = (url, { method = 'GET', headers = {}, credentials = 'same-origin' } = {}) =>
  ({ url, method, headers: new Headers(headers), credentials });

function load(app, { fetch = async () => new Response('net'), match = async () => undefined, cacheNames = [] } = {}) {
  const listeners = {};
  const puts = [];
  const deleted = [];
  const self = {
    location: { origin: WEB },
    addEventListener: (type, fn) => { listeners[type] = fn; },
    skipWaiting: async () => {},
    clients: { claim: async () => {} },
  };
  const caches = {
    match,
    keys: async () => cacheNames,
    delete: async (name) => { deleted.push(name); return true; },
    open: async (name) => ({ put: async (req) => { puts.push(`${name} ${req.url}`); } }),
  };
  vm.runInNewContext(source(app), { self, caches, fetch, Response, URL });

  /* 이벤트 하나를 넣고, 서비스 워커가 대신 받았는지(respondWith)와 돌려준 응답을 본다 */
  const dispatch = async (type, event = {}) => {
    const waits = [];
    let responded;
    listeners[type]({ ...event, respondWith: (p) => { responded = p; }, waitUntil: (p) => { waits.push(p); } });
    const response = responded === undefined ? undefined : await responded;
    await Promise.all(waits);
    return { relayed: responded !== undefined, response };
  };
  return { listeners, puts, deleted, send: (req) => dispatch('fetch', { request: req }), dispatch };
}

for (const app of APPS) {
  test(`${app}: GET이 아닌 요청과 다른 출처(API·스트림) 요청은 대신 받지 않는다`, async () => {
    let fetched = 0;
    const sw = load(app, { fetch: async () => { fetched += 1; return new Response('net'); } });
    const passed = [
      request(`${WEB}/form`, { method: 'POST' }),
      request(`${API}/api/v1/auth/login`, { method: 'POST' }),
      request(`${API}/api/v1/users/me/preferences`, { headers: { Authorization: 'Bearer made-up' } }),
      request(`${API}/api/v1/invest/dashboard/stream?access_token=made-up`, { headers: { Accept: 'text/event-stream' } }),
      request(`${API}/api/v1/blog/admin/posts?status=DRAFT`, { headers: { Authorization: 'Bearer made-up' } }),
      request(`${API}/api/v1/blog/admin/posts/01MADEUP`),
      request('chrome-extension://made-up/script.js'),
    ];
    for (const req of passed) {
      assert.equal((await sw.send(req)).relayed, false, `${req.method} ${req.url}`);
    }
    assert.equal(fetched, 0);
    assert.deepEqual(sw.puts, []);
  });

  test(`${app}: 같은 출처 GET은 네트워크 응답을 돌려준다`, async () => {
    const sw = load(app, { fetch: async () => new Response('net') });
    const { relayed, response } = await sw.send(request(`${WEB}/assets/index.js`));
    assert.equal(relayed, true);
    assert.equal(await response.text(), 'net');
  });

  test(`${app}: 실패했는데 캐시에도 없으면 예외 없이 네트워크 오류 응답을 준다`, async () => {
    const failures = {
      '연결 실패': { fetch: async () => { throw new TypeError('Failed to fetch'); } },
      '요청 중단': { fetch: async () => { throw new DOMException('The user aborted a request.', 'AbortError'); } },
      '캐시 읽기 실패': { fetch: async () => { throw new TypeError('Failed to fetch'); }, match: async () => { throw new Error('cache broken'); } },
      '캐시가 null': { fetch: async () => { throw new TypeError('Failed to fetch'); }, match: async () => null },
    };
    for (const [name, env] of Object.entries(failures)) {
      const { relayed, response } = await load(app, env).send(request(`${WEB}/`));
      assert.equal(relayed, true, name);
      assert.ok(response instanceof Response, name);
      assert.equal(response.type, 'error', name);
    }
  });

  test(`${app}: 실패하면 캐시에 있는 것을 돌려준다`, async () => {
    const sw = load(app, {
      fetch: async () => { throw new TypeError('Failed to fetch'); },
      match: async (req) => (req.url === `${WEB}/` ? new Response('cached shell') : undefined),
    });
    assert.equal(await (await sw.send(request(`${WEB}/`))).response.text(), 'cached shell');
  });

  test(`${app}: 새 서비스 워커가 바로 넘겨받고 다른 이름의 캐시를 지운다`, async () => {
    const name = /const CACHE = '([^']+)'/.exec(source(app))[1];
    const sw = load(app, { cacheNames: ['old-v0', name] });
    await sw.dispatch('install');
    await sw.dispatch('activate');
    assert.deepEqual(sw.deleted, ['old-v0']);
  });
}

for (const app of APPS.filter((a) => a !== 'blog-ui-web')) {
  test(`${app}: 응답을 캐시에 남기지 않는다`, async () => {
    const sw = load(app);
    await sw.send(request(`${WEB}/`));
    await sw.send(request(`${WEB}/assets/index.js`));
    assert.deepEqual(sw.puts, []);
  });
}

test('blog: 공개 글 읽기와 같은 출처 정적 자산만 캐시에 남긴다', async () => {
  const sw = load('blog-ui-web');
  const kept = [
    `${WEB}/`,
    `${WEB}/assets/index.js`,
    `${API}/api/v1/blog/posts?page=0&size=10`,
    `${API}/api/v1/blog/posts/made-up-slug`,
    `${API}/api/v1/blog/posts/made-up-slug/comments`,
    `${API}/api/v1/blog/categories`,
    `${API}/api/v1/blog/tags`,
    `${API}/api/v1/blog/series`,
  ];
  for (const url of kept) {
    assert.equal((await sw.send(request(url))).relayed, true, url);
  }
  assert.deepEqual(sw.puts, kept.map((url) => `blog-v2 ${url}`));
});

test('blog: 로그인한 사람의 요청과 관리 경로는 대신 받지 않고 캐시에도 남기지 않는다', async () => {
  let fetched = 0;
  const sw = load('blog-ui-web', {
    fetch: async () => { fetched += 1; return new Response('net'); },
    match: async () => new Response('someone else'),
  });
  const passed = [
    request(`${API}/api/v1/blog/posts/made-up-slug`, { headers: { Authorization: 'Bearer made-up' } }),
    request(`${API}/api/v1/blog/posts/made-up-slug?access_token=made-up`),
    request(`${API}/api/v1/blog/posts/made-up-slug`, { credentials: 'include' }),
    request(`${WEB}/assets/index.js`, { headers: { Authorization: 'Bearer made-up' } }),
    request(`${API}/api/v1/blog/admin/posts`),
    request(`${API}/api/v1/blog/admin/posts/01MADEUP`),
    request(`${API}/api/v1/blog/admin/post-statuses`),
    request(`${API}/api/v1/blog/admin/categories`),
    request(`${API}/api/v1/blog/admin/series`),
    request(`${API}/api/v1/blog/admin/settings`),
    request(`${API}/api/v1/blog/posts/admin/posts/01MADEUP`),
    request(`${API}/api/v1/blog/llms.txt`),
    request(`${API}/api/v1/users/me/preferences`),
    request(`${API}/api/v1/blog/posts/made-up-slug/comments`, { method: 'POST' }),
  ];
  for (const req of passed) {
    assert.equal((await sw.send(req)).relayed, false, `${req.method} ${req.url}`);
  }
  assert.equal(fetched, 0);
  assert.deepEqual(sw.puts, []);
});

test('blog: 200이 아니거나 서버가 남기지 말라고 한 응답은 캐시에 남기지 않고 그대로 돌려준다', async () => {
  const responses = [
    new Response('missing', { status: 404 }),
    new Response('broken', { status: 500 }),
    new Response('part', { status: 206 }),
    new Response('mine', { headers: { 'Cache-Control': 'private, max-age=60' } }),
    new Response('secret', { headers: { 'Cache-Control': 'no-store' } }),
  ];
  for (const res of responses) {
    const sw = load('blog-ui-web', { fetch: async () => res });
    const { response } = await sw.send(request(`${API}/api/v1/blog/posts/made-up-slug`));
    assert.equal(response, res);
    assert.deepEqual(sw.puts, []);
  }
});

test('blog: 오프라인이면 읽었던 공개 글을 캐시에서 다시 연다', async () => {
  const url = `${API}/api/v1/blog/posts/made-up-slug`;
  const sw = load('blog-ui-web', {
    fetch: async () => { throw new TypeError('Failed to fetch'); },
    match: async (req) => (req.url === url ? new Response('cached post') : undefined),
  });
  assert.equal(await (await sw.send(request(url))).response.text(), 'cached post');
  assert.equal((await sw.send(request(`${API}/api/v1/blog/posts/never-read`))).response.type, 'error');
});

test('blog: 캐시에 쓰다 실패해도 받은 응답을 돌려준다', async () => {
  const res = new Response('net');
  res.clone = () => { throw new TypeError('body used'); };
  const sw = load('blog-ui-web', { fetch: async () => res });
  const { response } = await sw.send(request(`${WEB}/`));
  assert.equal(response, res);
  assert.deepEqual(sw.puts, []);
});

test('blog: 캐시 이름을 올려 옛 캐시(blog-v1)가 지워진다', async () => {
  const sw = load('blog-ui-web', { cacheNames: ['blog-v1', 'blog-v2'] });
  await sw.dispatch('activate');
  assert.deepEqual(sw.deleted, ['blog-v1']);
});

test('plan: 웹 푸시와 알림 클릭 핸들러가 그대로 있다', () => {
  const { listeners } = load('plan-ui-web');
  assert.equal(typeof listeners.push, 'function');
  assert.equal(typeof listeners.notificationclick, 'function');
});
