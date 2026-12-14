import { test } from 'node:test';
import assert from 'node:assert/strict';
import { ApiError, createApiClient, errorMessage, toFieldErrors } from './client.js';

function problemResponse(status, body) {
  return {
    ok: false,
    status,
    headers: { get: (name) => (name === 'Content-Type' ? 'application/problem+json' : null) },
    json: async () => body,
  };
}

async function failWith(response) {
  const original = globalThis.fetch;
  globalThis.fetch = async () => response;
  try {
    await createApiClient().get('/x');
    assert.fail('던져야 한다');
  } catch (err) {
    return err;
  } finally {
    globalThis.fetch = original;
  }
}

test('Go 서비스의 errors 맵을 fields로 넘긴다', async () => {
  const err = await failWith(problemResponse(400, {
    code: 'COMMON400', detail: '요청 값이 올바르지 않습니다.', traceId: 't1',
    errors: { requiredGrade: '등급 마스터에 없는 등급입니다.' },
  }));
  assert.ok(err instanceof ApiError);
  assert.deepEqual(err.fields, { requiredGrade: '등급 마스터에 없는 등급입니다.' });
  assert.equal(err.status, 400);
  assert.equal(err.code, 'COMMON400');
  assert.equal(err.detail, '요청 값이 올바르지 않습니다.');
  assert.equal(err.traceId, 't1');
  assert.equal(err.message, '요청 값이 올바르지 않습니다.');
});

test('Spring의 errors 배열과 fields 이름도 같은 모양으로 맞춘다', async () => {
  const spring = await failWith(problemResponse(400, {
    code: 'COMMON400', detail: 'd', errors: [{ field: 'title', message: '필수입니다.' }, { field: 'title', message: '두 번째' }],
  }));
  assert.deepEqual(spring.fields, { title: '필수입니다.' });
  const named = await failWith(problemResponse(400, { code: 'X', detail: 'd', fields: { name: '깁니다.' } }));
  assert.deepEqual(named.fields, { name: '깁니다.' });
});

test('필드 오류가 없거나 본문이 깨졌으면 fields는 빈 객체이고 나머지는 그대로다', async () => {
  const none = await failWith(problemResponse(404, { code: 'COMMON404', detail: '없음' }));
  assert.deepEqual(none.fields, {});
  const broken = await failWith({ ...problemResponse(500, null), json: async () => { throw new Error('bad'); } });
  assert.deepEqual(broken.fields, {});
  assert.equal(broken.code, null);
  assert.equal(broken.message, '요청이 실패했습니다. (500)');
  assert.deepEqual(new ApiError({ status: 409 }).fields, {});
  assert.equal(errorMessage(none), '없음');
});

test('toFieldErrors는 문자열이 아닌 값과 이름 없는 항목을 버린다', () => {
  assert.deepEqual(toFieldErrors({ a: 'x', b: 1, c: null }), { a: 'x' });
  assert.deepEqual(toFieldErrors([{ message: 'no field' }, null, { field: 'f' }]), { f: '' });
  assert.deepEqual(toFieldErrors('oops'), {});
  assert.deepEqual(toFieldErrors(undefined), {});
});
