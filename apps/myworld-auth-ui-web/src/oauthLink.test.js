import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const app = readFileSync(new URL('./App.jsx', import.meta.url), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
const css = readFileSync(new URL('./index.css', import.meta.url), 'utf8');

const block = (view) => {
  const start = app.indexOf(`{view === '${view}' && pendingInfo && (`);
  assert.ok(start >= 0, `${view} 화면을 찾지 못했다`);
  const end = app.indexOf("{view === '", start + 1);
  return app.slice(start, end < 0 ? undefined : end);
};

test('대기 상태 link는 잇기 확인 화면으로, existing은 로그인 확인 화면으로 간다', () => {
  assert.match(app, /const PENDING_VIEW = \{ existing: 'oauth-confirm', link: 'oauth-link' \};/);
  assert.match(app, /goTo\(PENDING_VIEW\[json\.data\.status\] \?\? 'oauth-register'\)/);
});

test('잇기 요청(confirm)은 버튼을 눌렀을 때만 간다: confirm fetch는 한 곳이고 화면을 열 때 부르지 않는다', () => {
  const calls = [...app.matchAll(/\/api\/v1\/auth\/oauth\/confirm\//g)];
  assert.equal(calls.length, 1);
  const uses = [...app.matchAll(/handleOAuthConfirm\(/g)];
  assert.equal(uses.length, 2);
  for (const use of uses) {
    assert.equal(app.slice(use.index - 'onClick={() => '.length, use.index), 'onClick={() => ');
  }
});

test('잇기 확인 화면에는 가린 이메일과 어느 소셜인지만 보인다(닉네임은 보이지 않는다)', () => {
  const link = block('oauth-link');
  assert.match(link, /'이 계정에 잇기'/);
  assert.doesNotMatch(link, /이 계정으로 잇기/);
  assert.match(link, /PROVIDER_LABEL\[pendingInfo\.provider\]/);
  assert.match(link, /\{pendingInfo\.email\}/);
  assert.doesNotMatch(link, /pendingInfo\.nickname/);
});

test('로그인 확인 화면의 "연결된 계정"은 닉네임과 가린 이메일을 함께 보이고, 닉네임은 글자 그대로·한 줄로 줄여 보인다', () => {
  const confirm = block('oauth-confirm');
  assert.match(confirm, /auth-account-value--clip" title=\{pendingInfo\.nickname\}>\{pendingInfo\.nickname\}</);
  assert.match(confirm, /\{pendingInfo\.email\}/);
  assert.match(confirm, /!pendingInfo\.nickname && <div className="auth-account-value">\(이메일 없음\)</);
  assert.doesNotMatch(app, /dangerouslySetInnerHTML|innerHTML/);
  assert.match(css, /\.auth-account-value--clip \{ overflow: hidden; text-overflow: ellipsis; white-space: nowrap; \}/);
});

test('확인이 거절되면 로그인 화면으로 돌아가고, 아니면 확인 화면에 남는다', () => {
  const start = app.indexOf('const handleOAuthConfirm = ');
  const body = app.slice(start, app.indexOf('\n  };', start));
  assert.match(body, /else if \(request\.here\(\)\) showFailure\(confirmFailure\(res\.status, json, fallback\)\);/);
  /* 소셜 가입도 같은 길로 돌아간다 */
  assert.match(app, /showFailure\(socialRegisterFailure\(res\.status, json\)\);/);
  assert.match(app, /if \(next === 'login'\) returnToLogin\(message\);/);
  assert.match(body, /catch \(err\) \{ if \(request\.here\(\)\) setError\(messageOf\(err, MSG\.request\)\); \}/);
  const back = app.slice(app.indexOf('const returnToLogin = '), start);
  for (const step of ["setPendingToken('');", 'setPendingInfo(null);', 'setError(message);', 'setFocusTitle(focus);', "goTo('login');"]) {
    assert.ok(back.includes(step), `${step}가 없다`);
  }
});

test('로그인 화면으로 돌아오면 제목이 포커스를 받고 아이디 칸은 빼앗지 않는다', () => {
  assert.match(app, /<h1 className="auth-title" ref=\{titleRef\} tabIndex=\{-1\}>로그인<\/h1>/);
  assert.match(app, /if \(!focusTitle \|\| view === 'checking' \|\| view === 'oauth-retry'\) return;\s*titleRef\.current\?\.focus\(\);/);
  assert.match(app, /autoFocus=\{!signedUp && !focusTitle\}/);
});

test('주소의 oauth_pending은 화면이 열릴 때 기록 항목을 바꿔치기해 지운다', () => {
  assert.doesNotMatch(app, /pushState/);
  assert.match(app, /window\.history\.replaceState\(\{\}, '', window\.location\.pathname \+ \(redirectUri \? `\?redirect_uri=/);
});

test('"다시 확인"은 포커스를 잃지 않는다: disabled로 막지 않고, 옮겨 간 화면의 제목이 포커스를 받는다', () => {
  const source = app.replace(/\r\n/g, '\n');
  assert.match(source, /aria-disabled=\{submitting \|\| undefined\} onClick=\{\(\) => \{ if \(!submitting\) loadPending\(pendingToken, true\); \}\}/);
  assert.match(source, /if \(again\) setFocusTitle\(true\);\n\s*goTo\(PENDING_VIEW/);
  /* 옮겨 갈 수 있는 네 화면의 제목이 모두 포커스를 받을 수 있다 */
  assert.equal(source.match(/ref=\{titleRef\} tabIndex=\{-1\}>/g).length, 4);
  assert.match(source, /id="auth-social-nickname" className="auth-input" autoFocus=\{!focusTitle\}/);
});
