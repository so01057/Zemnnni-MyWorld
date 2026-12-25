import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

/* adminApi.js는 constants.js(import.meta.env, Vite 전용)를 불러 node에서 그대로 못 읽는다.
   그 import 한 줄만 지어낸 값으로 바꿔 모듈로 올린다 */
const source = readFileSync(new URL('./adminApi.js', import.meta.url), 'utf8');
const constantsImport = /^import \{ GATEWAY_URL \} from '\.\.\/constants\.js';$/m;
assert.match(source, constantsImport, 'adminApi.js의 constants import 꼴이 바뀌었다. 이 시험의 치환도 맞춘다');
const { createAdminApi } = await import(
  `data:text/javascript,${encodeURIComponent(source.replace(constantsImport, "const GATEWAY_URL = 'http://gateway.test';"))}`
);

function fakeApi(respond = () => null) {
  const calls = [];
  const record = (method) => async (path, ...rest) => {
    calls.push({ method, path, rest });
    return respond(method, path);
  };
  return { calls, get: record('GET'), post: record('POST'), put: record('PUT'), patch: record('PATCH'), delete: record('DELETE') };
}

test('listServices는 관리자 전용 경로 /api/v1/portal/services/all 을 쿼리 없이 읽는다', async () => {
  const hidden = { id: 'svc-hidden', serviceKey: 'hidden', visibleYn: 'N' };
  const api = fakeApi((method, path) => (method === 'GET' && path === '/api/v1/portal/services/all' ? [hidden] : []));
  const list = await createAdminApi(api).listServices();
  assert.deepEqual(api.calls, [{ method: 'GET', path: '/api/v1/portal/services/all', rest: [] }]);
  assert.deepEqual(list, [hidden]);
});

test('listServices가 실패하면(관리자가 아님 등) 오류를 삼키지 않고 그대로 던진다', async () => {
  const denied = Object.assign(new Error('관리자만 할 수 있습니다'), { status: 403, code: 'AUTH007' });
  const api = fakeApi(() => { throw denied; });
  await assert.rejects(createAdminApi(api).listServices(), (err) => err === denied);
});

test('서비스 등록·수정·삭제 경로는 그대로다', async () => {
  const api = fakeApi();
  const adminApi = createAdminApi(api);
  const body = { serviceKey: 'made-up', name: '지어낸 서비스' };
  await adminApi.createService(body);
  await adminApi.updateService('svc-1', body);
  await adminApi.deleteService('svc-1');
  assert.deepEqual(api.calls, [
    { method: 'POST', path: '/api/v1/portal/services', rest: [body] },
    { method: 'PUT', path: '/api/v1/portal/services/svc-1', rest: [body] },
    { method: 'DELETE', path: '/api/v1/portal/services/svc-1', rest: [] },
  ]);
});
