/*
 * 로그인 화면이 서버 응답을 문구로 바꾸는 규칙과 가입 뒤 자동 로그인(T-58f).
 * 값은 모두 지어낸 것이다.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { MSG, codeMessage, confirmFailure, failureMessage, loginFailureMessage, readJson, registerFailure, signUpThenLogin, socialRegisterFailure } from './authFlow.js';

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
  for (const [name, text] of Object.entries(MSG)) {
    /* 문장 끝은 한글 뒤의 마침표다. 글자 목록의 "_ . -"는 문장을 나누지 않는다 */
    for (const sentence of text.split(/(?<=[가-힣]\.)\s+/)) assert.match(sentence, /(어요|아요|해요|돼요|예요|에요|주세요)\.$/, `${name}: ${sentence}`);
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
  assert.equal(loginFailureMessage(400, { code: 'COMMON400', detail: '지어낸 서버 문구' }), MSG.loginRejected);
  assert.equal(loginFailureMessage(404, null), MSG.loginRejected);
  assert.equal(loginFailureMessage(503, { code: 'AUTH048', detail: '지어낸 서버 문구' }), MSG.busy);
});

test('로그인 실패: 쓸 수 없는 계정은 다시 하라고 하지 않는다. 서버는 AUTH002를 401로 준다', () => {
  assert.equal(loginFailureMessage(401, { code: 'AUTH002', detail: '지어낸 서버 문구' }), '쓸 수 없는 계정이에요. 관리자에게 문의해 주세요.');
  assert.equal(loginFailureMessage(403, { code: 'AUTH013' }), MSG.accountUnavailable);
  /* "잠시 뒤"는 5xx와 네트워크 오류의 글에만 있다 */
  for (const text of [MSG.accountUnavailable, MSG.loginWrong, MSG.loginRejected]) assert.doesNotMatch(text, /잠시 뒤/);
  for (const status of [500, 502, 503]) assert.match(loginFailureMessage(status, null), /잠시 뒤 다시 시도해 주세요\.$/);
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
  assert.deepEqual(registerFailure(503, { code: 'AUTH048' }), { field: '', message: MSG.busy });
  assert.deepEqual(socialRegisterFailure(503, { code: 'AUTH048' }), { field: '', message: MSG.busy });
});

test('모르는 코드와 모양이 다른 응답은 코드 문구가 없다', () => {
  for (const json of [null, undefined, {}, { code: 'AUTH010' }, { code: 'toString' }, { code: 46 }, 'AUTH046', []]) assert.equal(codeMessage(json), '');
});

test('소셜 확인·잇기·가입 실패: 아는 코드의 서버 문구는 그대로, 나머지는 기본 글이다', () => {
  for (const code of ['AUTH009', 'AUTH013', 'AUTH014', 'AUTH015', 'AUTH016', 'AUTH017', 'AUTH018', 'AUTH045']) {
    assert.equal(failureMessage({ code, detail: '지어낸 서버 안내' }, '지어낸 기본 글'), '지어낸 서버 안내', code);
    assert.equal(failureMessage({ code }, '지어낸 기본 글'), '지어낸 기본 글', code);
  }
  for (const json of [{ detail: 'Internal Server Error' }, { code: 'COMMON500', detail: 'made up english detail' }, { code: 'toString', detail: 'made up' }, { code: ['AUTH044'], detail: 'made up' }]) {
    assert.equal(failureMessage(json, '지어낸 기본 글'), '지어낸 기본 글');
  }
  assert.equal(failureMessage({ code: 'AUTH044', detail: '지어낸 서버 안내' }, '지어낸 기본 글'), '지어낸 서버 안내');
  assert.equal(failureMessage({ code: 'AUTH047', detail: '닉네임에 쓸 수 없는 문자가 있습니다.' }, '지어낸 기본 글'), '닉네임에 쓸 수 없는 문자가 있습니다.');
  assert.equal(failureMessage({ detail: '' }, '지어낸 기본 글'), '지어낸 기본 글');
  assert.equal(failureMessage(null, '지어낸 기본 글'), '지어낸 기본 글');
});

for (const [name, status, json, next, message] of [
  ['409 AUTH044', 409, { code: 'AUTH044', detail: '지어낸 서버 안내' }, 'login', '지어낸 서버 안내'],
  ['409 AUTH045', 409, { code: 'AUTH045', detail: '지어낸 서버 안내' }, 'login', '지어낸 서버 안내'],
  ['410 AUTH018', 410, { code: 'AUTH018', detail: '지어낸 서버 안내' }, 'login', '지어낸 서버 안내'],
  ['409 모르는 코드', 409, { code: 'MADE001', detail: 'made up english detail' }, 'login', MSG.linkFailed],
  ['410 본문 없음', 410, null, 'login', MSG.linkFailed],
  ['403 AUTH013', 403, { code: 'AUTH013', detail: '지어낸 서버 안내' }, 'login', '지어낸 서버 안내'],
  ['404 AUTH009', 404, { code: 'AUTH009', detail: '지어낸 서버 안내' }, 'login', '지어낸 서버 안내'],
  ['404 코드 없음', 404, null, 'stay', MSG.linkFailed],
  ['500 영어 detail', 500, { detail: 'Internal Server Error' }, 'stay', MSG.linkFailed],
  ['502 본문 없음', 502, null, 'stay', MSG.linkFailed],
  ['503 AUTH048', 503, { code: 'AUTH048' }, 'stay', MSG.busy],
  ['네트워크 오류', undefined, null, 'stay', MSG.network],
]) {
  test(`소셜 확인·잇기 확인 실패: ${name}이면 ${next === 'login' ? '로그인 화면으로 돌아간다' : '확인 화면에 남는다'}`, () => {
    assert.deepEqual(confirmFailure(status, json, MSG.linkFailed), { next, message });
  });
}

test('가입 실패: 이미 쓰는 아이디는 아이디 칸에, 닉네임 없음(AUTH016)은 닉네임 칸에 보인다', () => {
  assert.deepEqual(registerFailure(409, { code: 'AUTH010', detail: '이미 존재하는 로그인 ID입니다.' }), { field: 'loginId', message: '이미 쓰는 아이디예요. 다른 아이디를 넣어 주세요.' });
  assert.deepEqual(registerFailure(400, { code: 'AUTH016', detail: '닉네임을 입력해 주세요.' }), { field: 'nickname', message: '닉네임을 입력해 주세요.' });
  assert.deepEqual(registerFailure(400, { code: 'AUTH016' }), { field: 'nickname', message: MSG.nicknameRequired });
});

test('아이디 가입 실패: 아이디 때문에 온 AUTH047이 닉네임 칸에 붙지 않는다(AUTH046도 같다)', () => {
  for (const detail of ['아이디에 쓸 수 없는 문자가 있어요.', '닉네임에 쓸 수 없는 문자가 있어요.']) {
    assert.deepEqual(registerFailure(400, { code: 'AUTH047', detail }), { field: '', message: detail });
  }
  assert.deepEqual(registerFailure(400, { code: 'AUTH046', detail: '아이디은(는) 50자 이하로 입력해 주세요.' }), { field: '', message: '아이디은(는) 50자 이하로 입력해 주세요.' });
});

test('아이디 가입 실패: 아이디에만 쓰는 AUTH049는 아이디 칸에 화면 문구를 보인다', () => {
  assert.deepEqual(registerFailure(400, { code: 'AUTH049', detail: '지어낸 서버 안내' }), { field: 'loginId', message: MSG.loginIdTooShort });
});

test('소셜 가입 실패: 닉네임 없음·길이·문자는 모두 닉네임 칸에, 나머지는 폼의 오류 줄에 보인다', () => {
  for (const code of ['AUTH016', 'AUTH046', 'AUTH047']) {
    assert.deepEqual(socialRegisterFailure(400, { code, detail: '지어낸 서버 안내' }), { field: 'nickname', message: '지어낸 서버 안내' }, code);
  }
  assert.deepEqual(socialRegisterFailure(400, { code: 'AUTH016' }), { field: 'nickname', message: MSG.nicknameRequired });
  assert.deepEqual(socialRegisterFailure(409, { code: 'AUTH044', detail: '지어낸 서버 안내' }), { field: '', message: '지어낸 서버 안내' });
});

test('가입 실패: 입력을 확인하라는 글은 4xx에만, 5xx는 잠시 뒤 안내이고 영어 detail은 보이지 않는다', () => {
  for (const failure of [registerFailure, socialRegisterFailure]) {
    for (const status of [500, 502, 503]) {
      for (const json of [null, { detail: 'Internal Server Error' }, { code: 'COMMON500', detail: 'made up english detail' }]) {
        assert.deepEqual(failure(status, json), { field: '', message: '가입하지 못했어요. 잠시 뒤 다시 시도해 주세요.' });
      }
    }
    assert.deepEqual(failure(400, { detail: 'org.postgresql.util.PSQLException: made up' }), { field: '', message: MSG.registerFailed });
    assert.deepEqual(failure(409, null), { field: '', message: MSG.registerFailed });
  }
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
  assert.deepEqual(await signUpThenLogin({ authUrl: AUTH, ...JOINER, fetchImpl: taken.fetchImpl }), { status: 'failed', field: 'loginId', message: MSG.loginIdTaken });
  assert.deepEqual(pathsOf(taken.calls), ['/api/v1/users']);
  const busy = fetchWith({ '/api/v1/users': { status: 503, body: { code: 'AUTH048' } } });
  assert.deepEqual(await signUpThenLogin({ authUrl: AUTH, ...JOINER, fetchImpl: busy.fetchImpl }), { status: 'failed', field: '', message: MSG.busy });
});

test('가입 요청이 연결되지 않으면 예외를 그대로 던진다(화면이 가입의 잠시 뒤 안내로 바꾼다)', async () => {
  const { calls, fetchImpl } = fetchWith({ '/api/v1/users': new TypeError('Failed to fetch') });
  await assert.rejects(signUpThenLogin({ authUrl: AUTH, ...JOINER, fetchImpl }), TypeError);
  assert.deepEqual(pathsOf(calls), ['/api/v1/users']);
  assert.equal([...app.matchAll(/setError\(messageOf\(err, MSG\.request, MSG\.registerUnavailable\)\);/g)].length, 2, '아이디 가입과 소셜 가입');
});

test('화면: 가입만 된 경우 로그인 화면으로 보내고 아이디는 채우고 비밀번호는 비운다', () => {
  const start = app.indexOf('const handleRegister = ');
  const body = app.slice(start, app.indexOf('\n  };', start));
  assert.doesNotMatch(body, /fetch\(/, '가입 화면은 signUpThenLogin으로만 요청한다');
  assert.equal([...body.matchAll(/signUpThenLogin\(/g)].length, 1);
  const branch = body.slice(body.indexOf("result.status === 'registered'"), body.indexOf('} else showFailure(result);'));
  for (const step of ['setInputLoginId(loginId);', "setInputPassword('');", "topLine.set(MSG.signedUp, 'info');", "setView('login');"]) {
    assert.ok(branch.includes(step), `${step}가 없다`);
  }
  assert.equal(MSG.signedUp, '가입됐어요. 로그인해 주세요.');
  /* 안내는 카드 위쪽 정보 줄에 보이고, 포커스는 비어 있는 비밀번호 칸에서 시작한다 */
  assert.match(app, /const topLine = useNoticeLine\(\{ tone: 'info' \}\);/);
  assert.match(app, /<LiveNotice line=\{topLine\.line\} \/>/);
  assert.match(app, /type="password" autoFocus=\{signedUp\}/);
});
