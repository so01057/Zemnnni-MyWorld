import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';

/* 화면 앱 9개의 public/sw.js를 가짜 서비스 워커 환경에서 그대로 돌려 본다.
   sw.js는 번들되지 않는 파일이라 import할 수 없어서, 읽어서 node:vm으로 실행하고 fetch 이벤트를 넣는다. 주소와 값은 모두 지어낸 것이다 */
const APPS = ['admin-ui-web', 'auth-ui-web', 'blog-ui-web', 'home-web', 'invest-ui-web', 'notify-ui-web', 'plan-ui-web', 'portfolio-ui-web', 'yuunnmy-ui-web'];
const WEB = 'https://web.example.test';
const API = 'https://api.example.test';
const SHELL = `${WEB}/index.html`;
const TOKEN = 'made-up-token-value';

const source = (app) => readFileSync(new URL(`../../myworld-${app}/public/sw.js`, import.meta.url), 'utf8');
const cacheName = (app) => /const CACHE = '([^']+)'/.exec(source(app))[1];

const request = (url, { method = 'GET', headers = {}, credentials = 'same-origin', mode = 'cors' } = {}) =>
  ({ url, method, headers: new Headers(headers), credentials, mode });
const navigation = (url) => request(url, { mode: 'navigate' });

/* 진짜 브라우저처럼 응답에 요청 주소가 따라다니게 한다. 캐시에 든 응답의 주소에 토큰이 남는지 보려는 것이다 */
function served(url, body, init) {
  const stamp = (res) => {
    Object.defineProperty(res, 'url', { value: url });
    const clone = res.clone.bind(res);
    res.clone = () => stamp(clone());
    return res;
  };
  return stamp(new Response(body, init));
}

/* nginx 이미지와 같은 화면 서버: 어떤 경로든 index.html을 no-store로 준다 */
const shellServer = (body = 'shell') => async (req) =>
  served(req.url, body, { headers: { 'Content-Type': 'text/html', 'Cache-Control': 'no-cache, no-store, must-revalidate' } });
const offline = async () => { throw new TypeError('Failed to fetch'); };

/* Cache Storage 흉내. 넣은 순서를 지키고, 같은 키를 다시 넣으면 맨 뒤로 간다(브라우저와 같다) */
function fakeCaches(names, broken) {
  const stores = new Map(names.map((n) => [n, new Map()]));
  const keyOf = (k) => (typeof k === 'string' ? k : k.url);
  const deleted = [];
  return {
    stores,
    deleted,
    keys: async () => [...stores.keys()],
    delete: async (name) => { deleted.push(name); return stores.delete(name); },
    open: async (name) => {
      if (broken) throw new Error('cache broken');
      if (!stores.has(name)) stores.set(name, new Map());
      const store = stores.get(name);
      return {
        put: async (k, res) => { store.delete(keyOf(k)); store.set(keyOf(k), res); },
        match: async (k) => store.get(keyOf(k))?.clone(),
        delete: async (k) => store.delete(keyOf(k)),
        keys: async () => [...store.keys()].map((url) => ({ url })),
      };
    },
  };
}

function load(app, { fetch = async (req) => served(req.url, 'net'), cacheNames = [], broken = false } = {}) {
  const listeners = {};
  const env = { fetch };
  const caches = fakeCaches(cacheNames, broken);
  const self = {
    location: { origin: WEB },
    addEventListener: (type, fn) => { listeners[type] = fn; },
    skipWaiting: async () => {},
    clients: { claim: async () => {} },
  };
  vm.runInNewContext(source(app), { self, caches, fetch: (req) => env.fetch(req), Response, URL });

  /* 이벤트 하나를 넣고, 서비스 워커가 대신 받았는지(respondWith)와 돌려준 응답을 본다 */
  const dispatch = async (type, event = {}) => {
    const waits = [];
    let responded;
    listeners[type]({ ...event, respondWith: (p) => { responded = p; }, waitUntil: (p) => { waits.push(p); } });
    const response = responded === undefined ? undefined : await responded;
    await Promise.all(waits);
    return { relayed: responded !== undefined, response };
  };
  const keys = () => [...caches.stores].flatMap(([name, store]) => [...store.keys()].map((k) => `${name} ${k}`));
  /* 캐시에 든 것 전부를 글자로: 키, 응답 주소, 헤더, 본문 */
  const dump = async () => {
    const lines = [];
    for (const [name, store] of caches.stores) {
      for (const [key, res] of store) {
        lines.push([name, key, res.url, JSON.stringify([...res.headers]), await res.clone().text()].join(' | '));
      }
    }
    return lines.join('\n');
  };
  return { listeners, env, deleted: caches.deleted, keys, dump, send: (req) => dispatch('fetch', { request: req }), dispatch };
}

for (const app of APPS) {
  const name = cacheName(app);

  test(`${app}: GET이 아닌 요청, 다른 출처(API·스트림) 요청, Authorization이 붙은 요청은 대신 받지 않는다`, async () => {
    let fetched = 0;
    const sw = load(app, { fetch: async () => { fetched += 1; return new Response('net'); } });
    const passed = [
      request(`${WEB}/form`, { method: 'POST' }),
      request(`${WEB}/assets/index.js`, { headers: { Authorization: `Bearer ${TOKEN}` } }),
      request(`${API}/api/v1/auth/login`, { method: 'POST' }),
      request(`${API}/api/v1/users/me/preferences`, { headers: { Authorization: `Bearer ${TOKEN}` } }),
      request(`${API}/api/v1/invest/dashboard/stream?access_token=${TOKEN}`, { headers: { Accept: 'text/event-stream' } }),
      request(`${API}/api/v1/blog/admin/posts?status=DRAFT`, { headers: { Authorization: `Bearer ${TOKEN}` } }),
      request(`${API}/api/v1/blog/admin/posts/01MADEUP`),
      request('chrome-extension://made-up/script.js'),
    ];
    for (const req of passed) {
      assert.equal((await sw.send(req)).relayed, false, `${req.method} ${req.url}`);
    }
    assert.equal(fetched, 0);
    assert.deepEqual(sw.keys(), []);
  });

  test(`${app}: 같은 출처 GET은 네트워크 응답을 돌려준다`, async () => {
    const sw = load(app);
    const { relayed, response } = await sw.send(request(`${WEB}/assets/index.js`));
    assert.equal(relayed, true);
    assert.equal(await response.text(), 'net');
  });

  test(`${app}: 실패했는데 캐시에도 없으면 예외 없이 네트워크 오류 응답을 준다`, async () => {
    const failures = {
      '연결 실패': { fetch: offline },
      '요청 중단': { fetch: async () => { throw new DOMException('The user aborted a request.', 'AbortError'); } },
      '캐시 읽기 실패': { fetch: offline, broken: true },
    };
    for (const [label, env] of Object.entries(failures)) {
      for (const req of [navigation(`${WEB}/`), request(`${WEB}/assets/index.js`), request(`${WEB}/manifest.json?v=1`)]) {
        const { relayed, response } = await load(app, env).send(req);
        assert.equal(relayed, true, label);
        assert.ok(response instanceof Response, label);
        assert.equal(response.type, 'error', label);
      }
    }
  });

  test(`${app}: 껍데기는 no-store로 와도 고정 키 하나로만 캐시에 들어가고, 주소의 토큰은 어디에도 남지 않는다`, async () => {
    const sw = load(app, { fetch: shellServer() });
    const visits = [
      `${WEB}/`,
      `${WEB}/posts/made-up-slug`,
      `${WEB}/manage?accessToken=${TOKEN}`,
      `${WEB}/manage?accessToken=${TOKEN}&eventId=made-up#top`,
      `${WEB}/?access_token=${TOKEN}`,
    ];
    for (const url of visits) {
      const { response } = await sw.send(navigation(url));
      assert.equal(await response.text(), 'shell', url);
    }
    assert.deepEqual(sw.keys(), [`${name} ${SHELL}`]);
    const dump = await sw.dump();
    assert.doesNotMatch(dump, /accessToken|access_token|made-up-token-value|manage/);
    assert.match(dump, /\| shell$/);
  });

  test(`${app}: 오프라인이면 어떤 화면 이동에도 캐시의 껍데기를 주고, 네트워크가 되면 껍데기를 새것으로 바꾼다`, async () => {
    const sw = load(app, { fetch: shellServer('shell one') });
    await sw.send(navigation(`${WEB}/`));
    sw.env.fetch = offline;
    for (const url of [`${WEB}/`, `${WEB}/posts/never-opened`, `${WEB}/manage?accessToken=${TOKEN}`]) {
      const { response } = await sw.send(navigation(url));
      assert.equal(await response.text(), 'shell one', url);
      assert.equal(response.url, '', url);
    }
    sw.env.fetch = shellServer('shell two');
    assert.equal(await (await sw.send(navigation(`${WEB}/posts/x`))).response.text(), 'shell two');
    sw.env.fetch = offline;
    assert.equal(await (await sw.send(navigation(`${WEB}/`))).response.text(), 'shell two');
    assert.deepEqual(sw.keys(), [`${name} ${SHELL}`]);
  });

  test(`${app}: 서버가 5xx를 주면 껍데기든 자산이든 캐시가 있어도 그 응답을 그대로 돌려준다`, async () => {
    const sw = load(app, { fetch: shellServer() });
    await sw.send(navigation(`${WEB}/`));
    sw.env.fetch = async (req) => served(req.url, 'net');
    await sw.send(request(`${WEB}/assets/index-abc.js`));
    const before = await sw.dump();

    for (const status of [500, 502, 503, 504]) {
      const down = new Response('bad gateway', { status, headers: { 'Content-Type': 'text/html' } });
      sw.env.fetch = async () => down;
      for (const req of [navigation(`${WEB}/`), navigation(`${WEB}/plan`), navigation(`${WEB}/50x.html`), request(`${WEB}/assets/index-abc.js`)]) {
        assert.equal((await sw.send(req)).response, down, `${status} ${req.url}`);
      }
    }
    assert.equal(await sw.dump(), before);

    sw.env.fetch = offline;
    assert.equal(await (await sw.send(navigation(`${WEB}/plan`))).response.text(), 'shell');
    assert.equal(await (await sw.send(request(`${WEB}/assets/index-abc.js`))).response.text(), 'net');
  });

  test(`${app}: 파일 모양 경로(/50x.html 등)로 화면 이동을 해도 껍데기 키는 바뀌지 않는다`, async () => {
    const sw = load(app, { fetch: shellServer('real shell') });
    await sw.send(navigation(`${WEB}/`));
    sw.env.fetch = async (req) => served(req.url, 'nginx error page', { headers: { 'Content-Type': 'text/html' } });
    const files = [
      `${WEB}/50x.html`,
      `${WEB}/50x.html?accessToken=${TOKEN}`,
      `${WEB}/other.html`,
      `${WEB}/deep/path/page.htm`,
      `${WEB}/icon-192.svg`,
      `${WEB}/manifest.json`,
      `${WEB}/sw.js`,
      `${WEB}/assets/index-abc.js`,
    ];
    for (const url of files) {
      assert.equal(await (await sw.send(navigation(url))).response.text(), 'nginx error page', url);
    }
    const dump = await sw.dump();
    assert.match(dump, new RegExp(`^${name} \\| ${SHELL} \\| .*\\| real shell$`, 'm'));
    assert.equal(dump.split('\n').filter((line) => line.includes(` | ${SHELL} | `)).length, 1);
    assert.doesNotMatch(dump, /accessToken|made-up-token-value/);

    sw.env.fetch = offline;
    assert.equal(await (await sw.send(navigation(`${WEB}/`))).response.text(), 'real shell');
    assert.equal(await (await sw.send(navigation(`${WEB}/50x.html`))).response.text(), 'nginx error page');
    assert.equal(await (await sw.send(navigation(`${WEB}/never-loaded.html`))).response.text(), 'real shell');
  });

  test(`${app}: /index.html과 점이 든 화면 주소로 들어와도 껍데기는 고정 키 하나에 들어간다`, async () => {
    const sw = load(app, { fetch: shellServer('shell one') });
    await sw.send(navigation(`${WEB}/index.html`));
    assert.deepEqual(sw.keys(), [`${name} ${SHELL}`]);
    sw.env.fetch = shellServer('shell two');
    await sw.send(navigation(`${WEB}/posts/made-up-1.22-notes`));
    sw.env.fetch = offline;
    assert.equal(await (await sw.send(navigation(`${WEB}/index.html`))).response.text(), 'shell two');
    assert.deepEqual(sw.keys(), [`${name} ${SHELL}`]);
  });

  test(`${app}: html이 아니거나 200이 아닌 화면 이동 응답은 껍데기로 넣지 않는다`, async () => {
    const responses = [
      new Response('<svg/>', { headers: { 'Content-Type': 'image/svg+xml' } }),
      new Response('missing', { status: 404, headers: { 'Content-Type': 'text/html' } }),
      new Response('no type'),
    ];
    for (const res of responses) {
      const sw = load(app, { fetch: async () => res });
      assert.equal((await sw.send(navigation(`${WEB}/some/page`))).response, res);
      assert.deepEqual(sw.keys(), []);
    }
  });

  test(`${app}: 정적 자산은 쿼리 없는 200만 캐시에 넣고, 오프라인이면 캐시에서 준다`, async () => {
    const sw = load(app);
    await sw.send(request(`${WEB}/assets/index-abc.js`));
    await sw.send(request(`${WEB}/icon-192.svg?junk=1`));
    await sw.send(request(`${WEB}/manifest.json?accessToken=${TOKEN}`));
    sw.env.fetch = shellServer();
    await sw.send(request(`${WEB}/no-such-file`));
    sw.env.fetch = async () => new Response('part', { status: 206 });
    await sw.send(request(`${WEB}/video.mp4`));
    sw.env.fetch = async () => new Response('mine', { headers: { 'Cache-Control': 'private, max-age=60' } });
    await sw.send(request(`${WEB}/mine.json`));
    assert.deepEqual(sw.keys(), [`${name} ${WEB}/assets/index-abc.js`]);

    sw.env.fetch = offline;
    assert.equal(await (await sw.send(request(`${WEB}/assets/index-abc.js`))).response.text(), 'net');
    assert.equal((await sw.send(request(`${WEB}/icon-192.svg?junk=1`))).response.type, 'error');
    assert.equal((await sw.send(request(`${WEB}/assets/never-loaded.js`))).response.type, 'error');
  });

  test(`${app}: 정적 자산은 80개까지만 남기고 오래된 것부터 지운다. 껍데기는 세지 않는다`, async () => {
    const sw = load(app);
    sw.env.fetch = shellServer();
    await sw.send(navigation(`${WEB}/`));
    sw.env.fetch = async (req) => served(req.url, 'net');
    for (let i = 0; i < 85; i += 1) await sw.send(request(`${WEB}/assets/chunk-${i}.js`));
    await sw.send(request(`${WEB}/assets/chunk-5.js`));
    const keys = sw.keys();
    assert.equal(keys.length, 81);
    assert.ok(keys.includes(`${name} ${SHELL}`));
    assert.ok(!keys.includes(`${name} ${WEB}/assets/chunk-4.js`));
    assert.ok(keys.includes(`${name} ${WEB}/assets/chunk-5.js`));
    assert.ok(keys.includes(`${name} ${WEB}/assets/chunk-84.js`));
  });

  test(`${app}: 네트워크가 404·403·410을 주면 그 캐시 항목을 지운다`, async () => {
    for (const status of [404, 403, 410]) {
      const sw = load(app);
      await sw.send(request(`${WEB}/assets/old.js`));
      await sw.send(request(`${WEB}/assets/kept.js`));
      sw.env.fetch = async () => new Response('gone', { status });
      assert.equal((await sw.send(request(`${WEB}/assets/old.js`))).response.status, status);
      assert.deepEqual(sw.keys(), [`${name} ${WEB}/assets/kept.js`]);
    }
  });

  test(`${app}: 캐시에 쓰다 실패해도 받은 응답을 돌려준다`, async () => {
    const res = new Response('net', { headers: { 'Content-Type': 'text/html' } });
    res.clone = () => { throw new TypeError('body used'); };
    for (const req of [navigation(`${WEB}/`), request(`${WEB}/assets/index.js`)]) {
      const sw = load(app, { fetch: async () => res });
      assert.equal((await sw.send(req)).response, res);
      assert.deepEqual(sw.keys(), []);
    }
    const broken = load(app, { broken: true });
    assert.equal(await (await broken.send(request(`${WEB}/assets/index.js`))).response.text(), 'net');
  });

  test(`${app}: 새 서비스 워커가 바로 넘겨받고 다른 이름의 캐시를 지운다`, async () => {
    const sw = load(app, { cacheNames: ['old-v0', name.replace(/\d+$/, '1'), name] });
    await sw.dispatch('install');
    await sw.dispatch('activate');
    assert.deepEqual(sw.deleted, ['old-v0', name.replace(/\d+$/, '1')]);
  });
}

for (const app of APPS.filter((a) => a !== 'blog-ui-web')) {
  test(`${app}: 다른 출처의 공개 글 읽기도 대신 받지 않는다(blog만 받는다)`, async () => {
    const sw = load(app);
    assert.equal((await sw.send(request(`${API}/api/v1/blog/posts/made-up-slug`))).relayed, false);
    assert.deepEqual(sw.keys(), []);
  });
}

const post = (slug) => `${API}/api/v1/blog/posts/${slug}`;

test('blog: 공개 글 읽기를 대신 받아 캐시에 남기고, 키에는 아는 쿼리만 이름순으로 쓴다', async () => {
  const sw = load('blog-ui-web');
  const reads = {
    [`${API}/api/v1/blog/posts?page=0&size=10`]: `${API}/api/v1/blog/posts?page=0&size=10`,
    [`${API}/api/v1/blog/posts?size=10&page=0`]: `${API}/api/v1/blog/posts?page=0&size=10`,
    [`${API}/api/v1/blog/posts?tag=${encodeURIComponent('가 나')}&page=1&size=10`]: `${API}/api/v1/blog/posts?page=1&size=10&tag=${encodeURIComponent('가 나')}`,
    [`${API}/api/v1/blog/posts`]: `${API}/api/v1/blog/posts`,
    [post('made-up-slug')]: post('made-up-slug'),
    [`${post('made-up-slug')}/comments`]: `${post('made-up-slug')}/comments`,
    [`${API}/api/v1/blog/categories`]: `${API}/api/v1/blog/categories`,
    [`${API}/api/v1/blog/tags`]: `${API}/api/v1/blog/tags`,
    [`${API}/api/v1/blog/series`]: `${API}/api/v1/blog/series`,
  };
  for (const url of Object.keys(reads)) {
    assert.equal((await sw.send(request(url))).relayed, true, url);
  }
  assert.deepEqual(sw.keys().sort(), [...new Set(Object.values(reads))].map((k) => `blog-v2 ${k}`).sort());
});

test('blog: 로그인한 사람의 요청, 관리 경로, 모르는 쿼리가 붙은 요청은 대신 받지 않고 캐시에서도 주지 않는다', async () => {
  const sw = load('blog-ui-web');
  await sw.send(request(post('made-up-slug')));
  await sw.send(request(`${API}/api/v1/blog/posts?page=0&size=10`));
  const before = sw.keys();
  let fetched = 0;
  sw.env.fetch = async () => { fetched += 1; return new Response('net'); };
  const passed = [
    request(post('made-up-slug'), { headers: { Authorization: `Bearer ${TOKEN}` } }),
    request(`${post('made-up-slug')}?access_token=${TOKEN}`),
    request(`${post('made-up-slug')}?accessToken=${TOKEN}`),
    request(`${post('made-up-slug')}?junk=1`),
    request(`${post('made-up-slug')}/comments?page=0`),
    request(post('made-up-slug'), { credentials: 'include' }),
    request(`${API}/api/v1/blog/posts?page=0&size=10&junk=1`),
    request(`${API}/api/v1/blog/posts?page=0&page=1`),
    request(`${API}/api/v1/blog/posts?accessToken=${TOKEN}`),
    request(`${API}/api/v1/blog/categories?junk=1`),
    request(`${API}/api/v1/blog/admin/posts`),
    request(`${API}/api/v1/blog/admin/posts/01MADEUP`),
    request(`${API}/api/v1/blog/admin/post-statuses`),
    request(`${API}/api/v1/blog/admin/categories`),
    request(`${API}/api/v1/blog/admin/series`),
    request(`${API}/api/v1/blog/admin/settings`),
    request(`${API}/api/v1/blog/posts/admin/posts/01MADEUP`),
    request(`${API}/api/v1/blog/llms.txt`),
    request(`${API}/api/v1/users/me/preferences`),
    request(`${post('made-up-slug')}/comments`, { method: 'POST' }),
  ];
  for (const req of passed) {
    assert.equal((await sw.send(req)).relayed, false, `${req.method} ${req.url}`);
  }
  assert.equal(fetched, 0);
  assert.deepEqual(sw.keys(), before);
  assert.doesNotMatch(await sw.dump(), /accessToken|access_token|made-up-token-value|admin/);
});

test('blog: 200이 아니거나 서버가 남기지 말라고 한 공개 글 응답은 캐시에 남기지 않고 그대로 돌려준다', async () => {
  const responses = [
    new Response('broken', { status: 500 }),
    new Response('part', { status: 206 }),
    new Response('mine', { headers: { 'Cache-Control': 'private, max-age=60' } }),
    new Response('secret', { headers: { 'Cache-Control': 'no-store' } }),
  ];
  for (const res of responses) {
    const sw = load('blog-ui-web', { fetch: async () => res });
    const { response } = await sw.send(request(post('made-up-slug')));
    assert.equal(response, res);
    assert.deepEqual(sw.keys(), []);
  }
});

test('blog: nginx 이미지처럼 껍데기가 no-store여도 읽었던 글을 오프라인에서 다시 연다', async () => {
  const web = shellServer();
  const sw = load('blog-ui-web', {
    fetch: async (req) => (req.url.startsWith(WEB) ? web(req) : served(req.url, `body of ${req.url}`)),
  });
  await sw.send(navigation(`${WEB}/posts/made-up-slug`));
  await sw.send(request(post('made-up-slug')));
  await sw.send(request(`${post('made-up-slug')}/comments`));

  sw.env.fetch = offline;
  assert.equal(await (await sw.send(navigation(`${WEB}/posts/made-up-slug`))).response.text(), 'shell');
  assert.equal(await (await sw.send(request(post('made-up-slug')))).response.text(), `body of ${post('made-up-slug')}`);
  assert.equal((await sw.send(request(post('never-read')))).response.type, 'error');
});

test('blog: 글 51개를 읽으면 글과 댓글을 50개씩만 남기고 가장 오래된 것을 지운다', async () => {
  const sw = load('blog-ui-web');
  for (let i = 0; i < 51; i += 1) {
    await sw.send(request(post(`made-up-${i}`)));
    await sw.send(request(`${post(`made-up-${i}`)}/comments`));
    await sw.send(request(`${API}/api/v1/blog/posts?page=${i}&size=10`));
  }
  const keys = sw.keys();
  assert.equal(keys.length, 150);
  for (const gone of [post('made-up-0'), `${post('made-up-0')}/comments`, `${API}/api/v1/blog/posts?page=0&size=10`]) {
    assert.ok(!keys.includes(`blog-v2 ${gone}`), gone);
  }
  assert.ok(keys.includes(`blog-v2 ${post('made-up-1')}`));
  assert.ok(keys.includes(`blog-v2 ${post('made-up-50')}/comments`));
});

test('blog: 숨기거나 지운 글을 온라인에서 다시 열면(404·403·410) 글과 댓글이 캐시에서 사라진다', async () => {
  for (const status of [404, 403, 410]) {
    const sw = load('blog-ui-web');
    await sw.send(request(post('hidden-later')));
    await sw.send(request(`${post('hidden-later')}/comments`));
    await sw.send(request(post('still-public')));
    sw.env.fetch = async () => new Response('gone', { status });
    assert.equal((await sw.send(request(post('hidden-later')))).response.status, status);
    assert.deepEqual(sw.keys(), [`blog-v2 ${post('still-public')}`]);
    sw.env.fetch = offline;
    assert.equal((await sw.send(request(post('hidden-later')))).response.type, 'error');
  }
});

test('blog: 캐시 이름이 blog-v2라서 옛 캐시(blog-v1)가 지워진다', async () => {
  const sw = load('blog-ui-web', { cacheNames: ['blog-v1', 'blog-v2'] });
  await sw.dispatch('activate');
  assert.deepEqual(sw.deleted, ['blog-v1']);
});

test('plan: 웹 푸시와 알림 클릭 핸들러가 그대로 있다', () => {
  const { listeners } = load('plan-ui-web');
  assert.equal(typeof listeners.push, 'function');
  assert.equal(typeof listeners.notificationclick, 'function');
});
