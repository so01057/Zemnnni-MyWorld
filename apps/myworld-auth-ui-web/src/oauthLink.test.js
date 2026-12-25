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
  assert.match(app, /setView\(PENDING_VIEW\[json\.data\.status\] \?\? 'oauth-register'\)/);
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
  assert.match(link, /이 계정으로 잇기/);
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
