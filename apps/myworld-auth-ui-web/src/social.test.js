import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { SOCIAL_PROVIDERS, enabledProviders, fetchEnabledProviders, noticeForProviders, oauthErrorMessage, oauthNotice, searchWithoutError } from './social.js';

const AUTH = 'http://localhost:8080';
const app = readFileSync(new URL('./App.jsx', import.meta.url), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
const css = readFileSync(new URL('./index.css', import.meta.url), 'utf8');

/* 서버 응답 흉내. 부른 주소와 옵션을 calls에 남긴다 */
const answering = (body, { ok = true } = {}) => {
  const calls = [];
  const fetchImpl = async (url, options) => {
    calls.push({ url, options });
    return { ok, json: async () => body };
  };
  return { calls, fetchImpl };
};

test('목록 []: 켜진 제공자가 없으면 빈 목록', async () => {
  const { calls, fetchImpl } = answering({ success: true, data: [] });
  assert.deepEqual(await fetchEnabledProviders(AUTH, fetchImpl), []);
  assert.equal(calls.length, 1);
  assert.equal(calls[0].url, 'http://localhost:8080/oauth2/providers');
});

test('목록 한 개: 켜진 제공자만 돌려준다', async () => {
  assert.deepEqual(await fetchEnabledProviders(AUTH, answering({ success: true, data: ['kakao'] }).fetchImpl), ['kakao']);
  assert.deepEqual(await fetchEnabledProviders(AUTH, answering({ success: true, data: ['google'] }).fetchImpl), ['google']);
});

test('목록 두 개: google, kakao 순서로 돌려준다(응답 순서와 상관없이)', async () => {
  assert.deepEqual(await fetchEnabledProviders(AUTH, answering({ success: true, data: ['google', 'kakao'] }).fetchImpl), ['google', 'kakao']);
  assert.deepEqual(await fetchEnabledProviders(AUTH, answering({ success: true, data: ['kakao', 'google'] }).fetchImpl), ['google', 'kakao']);
});

test('실패: 연결 실패, 오류 응답, JSON이 아닌 본문은 모두 빈 목록이고 예외를 던지지 않는다', async () => {
  const refused = async () => { throw new TypeError('Failed to fetch'); };
  assert.deepEqual(await fetchEnabledProviders(AUTH, refused), []);
  assert.deepEqual(await fetchEnabledProviders(AUTH, answering({ success: true, data: ['google'] }, { ok: false }).fetchImpl), []);
  const notJson = async () => ({ ok: true, json: async () => { throw new SyntaxError('Unexpected token <'); } });
  assert.deepEqual(await fetchEnabledProviders(AUTH, notJson), []);
});

test('목록 요청은 시간 제한을 걸고 쿠키를 싣지 않는다', async () => {
  const { calls, fetchImpl } = answering({ success: true, data: [] });
  await fetchEnabledProviders(AUTH, fetchImpl);
  assert.ok(calls[0].options.signal instanceof AbortSignal);
  assert.equal(calls[0].options.credentials, undefined);
});

test('응답 모양이 다르거나 버튼이 없는 이름이면 그리지 않는다', () => {
  assert.deepEqual(enabledProviders(null), []);
  assert.deepEqual(enabledProviders({}), []);
  assert.deepEqual(enabledProviders({ data: 'google' }), []);
  assert.deepEqual(enabledProviders({ data: { google: true } }), []);
  assert.deepEqual(enabledProviders({ data: ['naver', 'GOOGLE', 'toString', 7, null] }), []);
  assert.deepEqual(enabledProviders({ data: ['naver', 'kakao', 'kakao'] }), ['kakao']);
});

test('안내 코드 셋은 각자의 문구로 바뀐다', () => {
  assert.equal(oauthErrorMessage('?error=oauth_provider_unavailable'), '지금은 이 방법으로 로그인할 수 없어요.');
  assert.equal(oauthErrorMessage('?error=oauth_cancelled'), '로그인을 취소했어요.');
  assert.equal(oauthErrorMessage('?redirect_uri=http%3A%2F%2Flocalhost%3A5178&error=oauth_failed'), '소셜 로그인에 실패했어요. 다시 시도해 주세요.');
});

test('소셜 버튼이 하나도 없으면 경고 안내를 "지금은 소셜 로그인을 쓸 수 없어요."로 바꾼다', () => {
  const notice = '지금은 소셜 로그인을 쓸 수 없어요.';
  for (const code of ['oauth_provider_unavailable', 'oauth_failed']) {
    const line = { ...oauthNotice(`?error=${code}`), seq: 0, focusSeq: 0 };
    assert.deepEqual(noticeForProviders(line, []), { ...line, message: notice }, code);
    assert.equal(noticeForProviders(line, ['kakao']), line, code);
    assert.equal(noticeForProviders(line, null), line, code);
  }
  /* 스스로 취소한 안내와 빈 줄은 그대로다 */
  const cancelled = oauthNotice('?error=oauth_cancelled');
  assert.equal(noticeForProviders(cancelled, []), cancelled);
  const empty = { message: '', tone: 'warning', seq: 0, focusSeq: 0 };
  assert.equal(noticeForProviders(empty, []), empty);
});

test('모르는 값은 무시하고, 값을 문구에 옮기지 않는다', () => {
  for (const search of ['', '?error=', '?error=access_denied', '?error=%3Cimg%20src%3Dx%3E', '?error=toString', '?error=OAUTH_FAILED', '?oauth_failed=1']) {
    assert.equal(oauthErrorMessage(search), '', search);
  }
});

test('주소에서 error만 지우고 나머지 쿼리는 그대로 둔다', () => {
  assert.equal(searchWithoutError('?error=oauth_failed'), '');
  assert.equal(searchWithoutError('?error=x&error=y'), '');
  assert.equal(searchWithoutError(''), '');
  const kept = new URLSearchParams(searchWithoutError('?redirect_uri=http%3A%2F%2Flocalhost%3A5178%2F%3Fa%3D1&error=oauth_cancelled'));
  assert.deepEqual([...kept.keys()], ['redirect_uri']);
  assert.equal(kept.get('redirect_uri'), 'http://localhost:5178/?a=1');
});

test('화면: 소셜 버튼은 목록에서만 그리고, 구분선은 그 덩어리 안에만 있다', () => {
  assert.match(app, /fetchEnabledProviders\(AUTH_URL\)\.then\(setProviders\)/);
  assert.match(app, /const socialNames = providers \?\? SOCIAL_PROVIDERS;/);
  assert.match(app, /const social = socialNames\.length > 0 && \(/);
  assert.equal([...app.matchAll(/auth-divider"/g)].length, 1);
  assert.equal([...app.matchAll(/handleOAuthLogin\(/g)].length, 1);
  assert.match(app, /onClick=\{\(\) => handleOAuthLogin\(name\)\}/);
  for (const name of SOCIAL_PROVIDERS) assert.match(app, new RegExp(`\\n  ${name}:\\s+\\{ Logo: `), `${name} 버튼 정의가 없다`);
});

test('화면: 목록을 읽는 동안은 자리만 잡고 보이지도 눌리지도 않는다', () => {
  assert.match(app, /providers \? 'auth-social-area' : 'auth-social-area auth-social-area--pending'/);
  assert.match(app, /aria-hidden=\{providers \? undefined : true\}/);
  assert.match(app, /disabled=\{!providers\}/);
  assert.match(css, /\.auth-social-area--pending \{ visibility: hidden; \}/);
});

test('화면: 주소의 error는 아는 코드의 문구로만 보이고, 읽은 뒤 주소에서 지운다', () => {
  assert.match(app, /const socialLine = useNoticeLine\(oauthPending \? undefined : oauthNotice\(window\.location\.search\)\);/);
  assert.equal([...app.matchAll(/oauth(Notice|ErrorMessage)\(/g)].length, 1);
  assert.match(app, /replaceState\(\{\}, '', window\.location\.pathname \+ searchWithoutError\(window\.location\.search\)\);/);
  assert.doesNotMatch(app, /setError\([^)]*urlParams/);
});
