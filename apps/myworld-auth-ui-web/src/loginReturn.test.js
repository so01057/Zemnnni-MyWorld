import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const app = readFileSync(new URL('./App.jsx', import.meta.url), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');

test('돌려보낼 주소에 토큰을 붙이지 않는다', () => {
  assert.doesNotMatch(app, /accessToken=/);
  assert.doesNotMatch(app, /goToService\([^)]/);
  assert.match(app, /window\.location\.href = target;/);
});

test('쿠키를 받거나 싣는 요청(silent, login, oauth pending, oauth confirm, oauth register)은 모두 credentials: include다', () => {
  const calls = [...app.matchAll(/fetch\(`\$\{AUTH_URL\}(\/[^`]*)`,\s*\{([^}]*)\}/g)].map((m) => ({ path: m[1], options: m[2] }));
  const cookiePaths = ['/api/v1/auth/silent', '/api/v1/auth/login', '/api/v1/auth/oauth/pending/', '/api/v1/auth/oauth/confirm/', '/api/v1/auth/oauth/register'];
  for (const prefix of cookiePaths) {
    const found = calls.filter((c) => c.path.startsWith(prefix));
    assert.ok(found.length > 0, `${prefix} 호출을 찾지 못했다`);
    for (const call of found) assert.match(call.options, /credentials:\s*'include'/, `${call.path}에 credentials가 없다`);
  }
});

test('주소로 받은 redirect_uri를 검사 없이 location에 넣지 않는다', () => {
  assert.doesNotMatch(app, /location\.(href|assign|replace)\s*(=|\()\s*redirectUri/);
  assert.doesNotMatch(app, /window\.open\(/);
  assert.match(app, /const backTarget = safeRedirect\(redirectUri\);/);
});

test('"돌아가기" 버튼은 검사를 통과한 주소가 있을 때만 그리고 그 주소로만 간다', () => {
  const button = /\{([A-Za-z]+) && <p className="auth-back">[\s\S]*?onClick=\{\(\) => \{ window\.location\.href = ([A-Za-z]+); \}\}>돌아가기/.exec(app);
  assert.ok(button, '돌아가기 버튼을 찾지 못했다');
  assert.equal(button[1], 'backTarget');
  assert.equal(button[2], 'backTarget');
});

test('location에 넣는 값은 검사한 주소(target, backTarget)와 gateway 주소뿐이다', () => {
  const assigned = [...app.matchAll(/window\.location\.href = ([^;]+);/g)].map((m) => m[1].trim());
  assert.deepEqual(assigned.sort(), ['`${AUTH_URL}/oauth2/authorization/${provider}`', 'backTarget', 'target'].sort());
});
