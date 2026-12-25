/*
 * 로그인 화면이 서버 응답을 문구로 바꾸는 규칙과 가입 뒤 자동 로그인(T-58f).
 * 값은 모두 지어낸 것이다.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { MSG, codeMessage, failureMessage, loginFailureMessage, readJson, registerFailureMessage, signUpThenLogin } from './authFlow.js';

const AUTH = 'http://localhost:8080';
const app = readFileSync(new URL('./App.jsx', import.meta.url), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
const JOINER = { loginId: 'made-up-user', password: 'made-up-pass', nickname: '지어낸이' };

/* 주소별로 정해 둔 답을 주는 fetch. 부른 것을 calls에 남긴다. 답이 Error면 던진다(연결 실패) */
function fetchWith(answers) {
  const calls = [];
  const fetchImpl = async (url, options) => {
    calls.push({ url, options });
    const path = url.slice(AUTH.length);
    const answer = answers[path];
    if (answer instanceof Error) throw answer;
    return { ok: answer.status >= 200 && answer.status < 300, status: answer.status, json: async () => answer.body ?? {} };
  };
  return { calls, fetchImpl };
}

const pathsOf = (calls) => calls.map((c) => c.url.slice(AUTH.length));

/* ── 문구 ── */

test('화면이 쓰는 안내·오류 문구는 한 가지 말투("~어요/~주세요")다', () => {
  /* 서버 문구(AUTH018)와 같은 글이라 서버와 함께 바꿀 것만 빼고 */
  const { pendingExpired, ...own } = MSG;
  assert.match(pendingExpired, /^인증 세션이 만료/);
  for (const [name, text] of Object.entries(own)) {
    for (const sentence of text.split(/(?<=\.)\s+/)) assert.match(sentence, /(어요|아요|해요|돼요|주세요)\.$/, `${name}: ${sentence}`);
    assert.doesNotMatch(text, /습니다|십시오|\p{Extended_Pictographic}/u, name);
  }
});

test('화면 소스에는 "~습니다" 말투의 오류 문구가 남아 있지 않다', () => {
  const messages = [...app.matchAll(/(?:setError|announce|new LoginError|messageOf)\(([^;]*)\);/g)].map((m) => m[1]);
  assert.ok(messages.length >= 10);
  for (const args of messages) assert.doesNotMatch(args, /'[^']*[가-힣][^']*'/, `글자 값으로 쓴 문구: ${args}`);
});

test('로그인 실패: 401은 아이디가 있는지 알려 주지 않는 한 가지 글이다', () => {
  assert.equal(loginFailureMessage(401, { code: 'AUTH001', detail: '지어낸 서버 문구' }), MSG.loginWrong);
  assert.equal(loginFailureMessage(401, null), MSG.loginWrong);
  assert.doesNotMatch(MSG.loginWrong, /없는|존재|가입/);
});

test('로그인 실패: 그 밖의 응답은 서버 문구를 보이지 않고, 503 AUTH048만 잠시 뒤 안내다', () => {
  assert.equal(loginFailureMessage(500, { detail: 'java.lang.IllegalStateException: made up' }), MSG.loginFailed);
  assert.equal(loginFailureMessage(502, null), MSG.loginFailed);
  assert.equal(loginFailureMessage(403, { code: 'AUTH002', detail: '지어낸 서버 문구' }), MSG.loginFailed);
  assert.equal(loginFailureMessage(503, { code: 'AUTH048', detail: '지어낸 서버 문구' }), MSG.busy);
});

test('새 오류 코드: AUTH046·AUTH047은 칸을 알려 주는 서버 문구를, 없으면 화면 문구를 보인다', () => {
  assert.equal(codeMessage({ code: 'AUTH046', detail: '닉네임은(는) 50자 이하여야 합니다.' }), '닉네임은(는) 50자 이하여야 합니다.');
  assert.equal(codeMessage({ code: 'AUTH047', detail: '닉네임에 쓸 수 없는 문자가 있습니다.' }), '닉네임에 쓸 수 없는 문자가 있습니다.');
  assert.equal(codeMessage({ code: 'AUTH046' }), MSG.tooLong);
  assert.equal(codeMessage({ code: 'AUTH047', detail: '  ' }), MSG.badCharacter);
  assert.equal(codeMessage({ code: 'AUTH046', detail: { nested: true } }), MSG.tooLong);
});

test('새 오류 코드: AUTH048(503)은 잠시 뒤 다시 시도 안내다', () => {
  assert.equal(codeMessage({ code: 'AUTH048', detail: '지금은 요청을 처리할 수 없습니다. 잠시 후 다시 시도해 주세요.' }), MSG.busy);
  assert.equal(failureMessage({ code: 'AUTH048' }, '지어낸 기본 글'), MSG.busy);
  assert.equal(registerFailureMessage({ code: 'AUTH048' }), MSG.busy);
});

test('모르는 코드와 모양이 다른 응답은 코드 문구가 없다', () => {
  for (const json of [null, undefined, {}, { code: 'AUTH010' }, { code: 'toString' }, { code: 46 }, 'AUTH046', []]) assert.equal(codeMessage(json), '');
});

test('소셜 확인·가입 실패: 아는 코드, 서버 문구, 기본 글 순서다', () => {
  assert.equal(failureMessage({ code: 'AUTH044', detail: '지어낸 서버 안내' }, '지어낸 기본 글'), '지어낸 서버 안내');
  assert.equal(failureMessage({ code: 'AUTH047', detail: '닉네임에 쓸 수 없는 문자가 있습니다.' }, '지어낸 기본 글'), '닉네임에 쓸 수 없는 문자가 있습니다.');
  assert.equal(failureMessage({ detail: '' }, '지어낸 기본 글'), '지어낸 기본 글');
  assert.equal(failureMessage(null, '지어낸 기본 글'), '지어낸 기본 글');
});

test('가입 실패: 값 검사 코드만 가려 알리고, 이미 쓰는 아이디인지는 알려 주지 않는다', () => {
  assert.equal(registerFailureMessage({ code: 'AUTH010', detail: '이미 존재하는 로그인 ID입니다.' }), MSG.registerFailed);
  assert.equal(registerFailureMessage({ detail: 'org.postgresql.util.PSQLException: made up' }), MSG.registerFailed);
  assert.equal(registerFailureMessage(null), MSG.registerFailed);
  assert.equal(registerFailureMessage({ code: 'AUTH046', detail: '아이디은(는) 50자 이하여야 합니다.' }), '아이디은(는) 50자 이하여야 합니다.');
  assert.doesNotMatch(MSG.registerFailed, /이미|존재|쓰고 있는/);
});

test('본문이 JSON이 아니어도 예외 없이 null이다', async () => {
  assert.equal(await readJson({ json: async () => { throw new SyntaxError('Unexpected token <'); } }), null);
  assert.deepEqual(await readJson({ json: async () => ({ code: 'AUTH048' }) }), { code: 'AUTH048' });
});

/* ── 가입 뒤 자동 로그인 ── */

test('가입 200, 로그인 200: 들어간다', async () => {
  const { calls, fetchImpl } = fetchWith({ '/api/v1/users': { status: 200 }, '/api/v1/auth/login': { status: 200 } });
  assert.deepEqual(await signUpThenLogin({ authUrl: AUTH, ...JOINER, fetchImpl }), { status: 'in' });
  assert.deepEqual(pathsOf(calls), ['/api/v1/users', '/api/v1/auth/login']);
  assert.deepEqual(JSON.parse(calls[0].options.body), JOINER);
  assert.deepEqual(JSON.parse(calls[1].options.body), { loginId: JOINER.loginId, password: JOINER.password });
  for (const call of calls) {
    assert.equal(call.options.method, 'POST');
    assert.equal(call.options.credentials, 'include');
    assert.equal(call.options.headers['Content-Type'], 'application/json');
  }
});

for (const [name, login] of [
  ['로그인 401', { status: 401, body: { code: 'AUTH001' } }],
  ['로그인 500', { status: 500, body: { detail: '지어낸 서버 오류' } }],
  ['로그인 네트워크 오류', new TypeError('Failed to fetch')],
]) {
  test(`가입 200 뒤 ${name}: 가입된 것으로 끝나고 가입 요청을 다시 보내지 않는다`, async () => {
    const { calls, fetchImpl } = fetchWith({ '/api/v1/users': { status: 200 }, '/api/v1/auth/login': login });
    assert.deepEqual(await signUpThenLogin({ authUrl: AUTH, ...JOINER, fetchImpl }), { status: 'registered' });
    assert.deepEqual(pathsOf(calls), ['/api/v1/users', '/api/v1/auth/login']);
    assert.equal(pathsOf(calls).filter((path) => path === '/api/v1/users').length, 1);
  });
}

test('가입 실패: 로그인을 시도하지 않고 문구를 돌려준다', async () => {
  const taken = fetchWith({ '/api/v1/users': { status: 409, body: { code: 'AUTH010', detail: '이미 존재하는 로그인 ID입니다.' } } });
  assert.deepEqual(await signUpThenLogin({ authUrl: AUTH, ...JOINER, fetchImpl: taken.fetchImpl }), { status: 'failed', message: MSG.registerFailed });
  assert.deepEqual(pathsOf(taken.calls), ['/api/v1/users']);
  const busy = fetchWith({ '/api/v1/users': { status: 503, body: { code: 'AUTH048' } } });
  assert.deepEqual(await signUpThenLogin({ authUrl: AUTH, ...JOINER, fetchImpl: busy.fetchImpl }), { status: 'failed', message: MSG.busy });
});

test('가입 요청이 연결되지 않으면 예외를 그대로 던진다(화면이 네트워크 안내로 바꾼다)', async () => {
  const { calls, fetchImpl } = fetchWith({ '/api/v1/users': new TypeError('Failed to fetch') });
  await assert.rejects(signUpThenLogin({ authUrl: AUTH, ...JOINER, fetchImpl }), TypeError);
  assert.deepEqual(pathsOf(calls), ['/api/v1/users']);
});

test('화면: 가입만 된 경우 로그인 화면으로 보내고 아이디는 채우고 비밀번호는 비운다', () => {
  const start = app.indexOf('const handleRegister = ');
  const body = app.slice(start, app.indexOf('\n  };', start));
  assert.doesNotMatch(body, /fetch\(/, '가입 화면은 signUpThenLogin으로만 요청한다');
  assert.equal([...body.matchAll(/signUpThenLogin\(/g)].length, 1);
  const branch = body.slice(body.indexOf("result.status === 'registered'"), body.indexOf('} else setError(result.message);'));
  for (const step of ['setInputLoginId(loginId);', "setInputPassword('');", "topLine.set(MSG.signedUp, 'info');", "setView('login');"]) {
    assert.ok(branch.includes(step), `${step}가 없다`);
  }
  assert.equal(MSG.signedUp, '가입됐어요. 로그인해 주세요.');
  /* 안내는 카드 위쪽 정보 줄에 보이고, 포커스는 비어 있는 비밀번호 칸에서 시작한다 */
  assert.match(app, /const topLine = useNoticeLine\(\{ tone: 'info' \}\);/);
  assert.match(app, /<LiveNotice line=\{topLine\.line\} \/>/);
  assert.match(app, /type="password" autoFocus=\{signedUp\}/);
});
