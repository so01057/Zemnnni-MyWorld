import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const app = readFileSync(new URL('./App.jsx', import.meta.url), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');

test('돌려보낼 주소에 토큰을 붙이지 않는다', () => {
  assert.doesNotMatch(app, /accessToken=/);
  assert.doesNotMatch(app, /goToService\([^)]/);
  assert.match(app, /window\.location\.href = target;/);
});

test('refresh 쿠키를 받는 요청(silent, login, oauth confirm, oauth register)은 모두 credentials: include다', () => {
  const calls = [...app.matchAll(/fetch\(`\$\{AUTH_URL\}(\/[^`]*)`,\s*\{([^}]*)\}/g)].map((m) => ({ path: m[1], options: m[2] }));
  const cookiePaths = ['/api/v1/auth/silent', '/api/v1/auth/login', '/api/v1/auth/oauth/confirm/', '/api/v1/auth/oauth/register'];
  for (const prefix of cookiePaths) {
    const found = calls.filter((c) => c.path.startsWith(prefix));
    assert.ok(found.length > 0, `${prefix} 호출을 찾지 못했다`);
    for (const call of found) assert.match(call.options, /credentials:\s*'include'/, `${call.path}에 credentials가 없다`);
  }
});
