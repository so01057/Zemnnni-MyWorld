import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync } from 'node:fs';
import { ApiError } from '../../../myworld-ui-common/src/api/client.js';
import { checkForm, createFailure, initialScopes, isDeveloperPath, retryText, revokeFailure, scopeText, sendExample } from './apiKeys.js';

const SEND = { scope: 'notify:send', description: '지어낸 알림 보내기' };
const OTHER = { scope: 'fake:read', description: '지어낸 둘째 일' };
const form = (over) => ({ name: '지어낸 키', chosen: ['notify:send'], password: '지어낸 값', ...over });

test('/developer만 개발자 센터다', () => {
  assert.ok(isDeveloperPath('/developer') && isDeveloperPath('/developer/'));
  for (const path of ['/', '/developers', '/developer/x', '/Developer']) assert.equal(isDeveloperPath(path), false, path);
});

test('고를 일이 하나면 골라 두고 둘 이상이면 비워 둔다', () => {
  assert.deepEqual(initialScopes([SEND]), ['notify:send']);
  assert.deepEqual(initialScopes([SEND, OTHER]), []);
  assert.deepEqual(initialScopes([]), []);
});

test('목록의 일은 서버 설명으로, 모르는 값은 그대로 보인다', () => {
  assert.equal(scopeText([SEND], 'notify:send'), '지어낸 알림 보내기');
  assert.equal(scopeText([SEND], 'gone:scope'), 'gone:scope');
});

test('보내기 전에 빈칸, 40자 넘는 이름, 고르지 않은 일을 막는다', () => {
  assert.equal(checkForm(form()), null);
  assert.equal(checkForm(form({ name: '  ' })).field, 'name');
  assert.equal(checkForm(form({ name: '가'.repeat(41) })).field, 'name');
  assert.equal(checkForm(form({ name: ` ${'가'.repeat(40)} ` })), null);
  assert.equal(checkForm(form({ name: '😀'.repeat(40) })), null);
  assert.equal(checkForm(form({ chosen: [] })).field, 'scopes');
  assert.equal(checkForm(form({ password: '' })).field, 'password');
});

test('Retry-After는 분으로 올려 적고, 없거나 1분이 안 되면 잠시 뒤다', () => {
  assert.equal(retryText(840), '14분 뒤에 다시 해 주세요.');
  assert.equal(retryText(61), '2분 뒤에 다시 해 주세요.');
  assert.equal(retryText(60), '1분 뒤에 다시 해 주세요.');
  for (const none of [59, 0, null, undefined]) assert.equal(retryText(none), '잠시 뒤에 다시 해 주세요.');
});

test('429는 어디서 왔든 기다릴 시간을 알리고 비밀번호 탓을 하지 않는다', () => {
  for (const code of ['AUTH056', 'AUTH060', 'GATEWAY429']) {
    const failure = createFailure(new ApiError({ status: 429, code, detail: '비밀번호를 여러 번 틀려 잠시 막았어요.', retryAfter: 300 }));
    assert.deepEqual(failure, { field: null, message: '지금은 키를 만들 수 없어요. 5분 뒤에 다시 해 주세요.' });
  }
  assert.match(createFailure(new ApiError({ status: 429 })).message, /잠시 뒤에 다시 해 주세요\.$/);
});

test('틀린 비밀번호는 비밀번호 칸의 오류이고, 아는 거절은 서버 문구를 보인다', () => {
  assert.deepEqual(createFailure(new ApiError({ status: 400, code: 'AUTH058' })), { field: 'password', message: '비밀번호가 맞지 않아요.' });
  assert.deepEqual(createFailure(new ApiError({ status: 403, code: 'AUTH059', detail: '지어낸 안내' })), { field: null, message: '지어낸 안내' });
  assert.deepEqual(createFailure(new ApiError({ status: 409, code: 'AUTH053', detail: '지어낸 한도' })), { field: null, message: '지어낸 한도' });
  assert.deepEqual(createFailure(new ApiError({ status: 400, code: 'AUTH047', detail: '지어낸 글자' })), { field: 'name', message: '지어낸 글자' });
});

test('답이 없거나 5xx면 만들어졌는지 모르는 것이고, AUTH057은 만들지 않은 것이다', () => {
  for (const err of [new TypeError('Failed to fetch'), new DOMException('시간 초과', 'TimeoutError'), undefined, new ApiError({ status: 504 }), new ApiError({ status: 503, code: 'COMMON503' })]) {
    assert.deepEqual(createFailure(err), { lost: true });
  }
  assert.equal(createFailure(new ApiError({ status: 503, code: 'AUTH057' })).lost, undefined);
});

test('이미 없는 키를 끊는 것은 실패가 아니다', () => {
  assert.equal(revokeFailure(new ApiError({ status: 404, code: 'AUTH054' })), null);
  assert.match(revokeFailure(new TypeError('Failed to fetch')), /끊지 못했어요/);
  assert.match(revokeFailure(new ApiError({ status: 429, retryAfter: 120 })), /2분 뒤에/);
});

test('예시는 준 주소와 키로 만들고 본문은 JSON이다', () => {
  const text = sendExample('https://api.example.com', '<키>');
  assert.match(text, /^curl -X POST https:\/\/api\.example\.com\/api\/v1\/notify\/send \\\n/);
  assert.ok(text.includes('-H "X-Api-Key: <키>"'));
  assert.deepEqual(Object.keys(JSON.parse(/-d '(.*)'$/.exec(text)[1])), ['title', 'body']);
});

test('개발자 센터 코드는 저장소와 콘솔을 쓰지 않는다', () => {
  for (const file of readdirSync(new URL('.', import.meta.url)).filter((f) => /\.jsx?$/.test(f) && !f.endsWith('.test.js'))) {
    assert.doesNotMatch(readFileSync(new URL(file, import.meta.url), 'utf8'), /localStorage|sessionStorage|indexedDB|console\./, file);
  }
});
