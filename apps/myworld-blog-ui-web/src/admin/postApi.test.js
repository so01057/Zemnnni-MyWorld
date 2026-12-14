import { test } from 'node:test';
import assert from 'node:assert/strict';
import { assetPath, postAdminApi } from './postApi.js';

/* 부른 메서드, 경로, 본문과 옵션을 적어 두는 가짜 클라이언트 */
function fakeClient() {
  const calls = [];
  const record = (method) => (path, a, b) => {
    calls.push({ method, path, arg: a, options: b });
    return Promise.resolve({ ok: true });
  };
  return { calls, get: record('GET'), post: record('POST'), put: record('PUT') };
}

test('목록은 상태 필터와 쪽을 쿼리로 보내고, 빈 상태는 빼도록 undefined 로 둔다', async () => {
  const c = fakeClient();
  const api = postAdminApi(c);
  await api.list({ status: 'DRAFT', page: 2 });
  await api.list();
  assert.deepEqual(c.calls[0], { method: 'GET', path: '/api/v1/blog/admin/posts', arg: { query: { status: 'DRAFT', page: 2, size: 20 } }, options: undefined });
  assert.equal(c.calls[1].arg.query.status, undefined);
  assert.equal(c.calls[1].arg.query.page, 0);
});

test('글 하나, 만들기, 고치기는 관리자 글 경로를 쓴다', async () => {
  const c = fakeClient();
  const api = postAdminApi(c);
  const input = { slug: 'a', title: 't' };
  await api.get('01J/x');
  await api.create(input);
  await api.update('01J', input);
  assert.deepEqual(c.calls.map((x) => `${x.method} ${x.path}`), [
    'GET /api/v1/blog/admin/posts/01J%2Fx',
    'POST /api/v1/blog/admin/posts',
    'PUT /api/v1/blog/admin/posts/01J',
  ]);
  assert.equal(c.calls[1].arg, input);
  assert.equal(c.calls[2].arg, input);
});

test('상태 바꾸기는 발행일을 줄 때만 publishDate 를 보낸다(비우면 서버가 처음 발행일을 지킨다)', async () => {
  const c = fakeClient();
  const api = postAdminApi(c);
  await api.setStatus('01J', 'PUBLISHED', '');
  await api.setStatus('01J', 'PUBLISHED', '2026-12-01');
  assert.equal(c.calls[0].path, '/api/v1/blog/admin/posts/01J/status');
  assert.deepEqual(c.calls[0].arg, { status: 'PUBLISHED' });
  assert.deepEqual(c.calls[1].arg, { status: 'PUBLISHED', publishDate: '2026-12-01' });
});

test('상태, 카테고리, 시리즈 코드표를 부른다', async () => {
  const c = fakeClient();
  const api = postAdminApi(c);
  await api.statuses();
  await api.categories();
  await api.series();
  assert.deepEqual(c.calls.map((x) => x.path), [
    '/api/v1/blog/admin/post-statuses',
    '/api/v1/blog/admin/categories',
    '/api/v1/blog/admin/series',
  ]);
});

test('미리보기 이미지 경로는 공개 글의 assetBase 규칙과 같다', () => {
  assert.equal(assetPath('go-first'), '/api/v1/blog/assets/go-first/');
});
