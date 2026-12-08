import { test } from 'node:test';
import assert from 'node:assert/strict';
import { allowedRedirect, parsePatterns } from './redirect.js';

const prod = parsePatterns('https://zemnnni.com, https://*.zemnnni.com');
const dev = parsePatterns('http://localhost:*,http://127.0.0.1:*');

test('운영: zemnnni.com과 그 서브도메인만 통과', () => {
  assert.equal(allowedRedirect('https://blog.zemnnni.com/manage', prod), 'https://blog.zemnnni.com/manage');
  assert.equal(allowedRedirect('https://zemnnni.com', prod), 'https://zemnnni.com/');
  assert.equal(allowedRedirect('https://plan.zemnnni.com/?eventId=1', prod), 'https://plan.zemnnni.com/?eventId=1');
});

test('운영: 바깥 주소와 흉내 낸 주소는 막는다', () => {
  for (const bad of [
    'https://evil.example',
    'https://zemnnni.com.evil.example',
    'https://evilzemnnni.com',
    'http://blog.zemnnni.com',
    'https://blog.zemnnni.com:8443',
    'https://user:pw@blog.zemnnni.com',
    'javascript:alert(1)',
    '//evil.example',
    '/relative',
    '',
    null,
  ]) {
    assert.equal(allowedRedirect(bad, prod), null, String(bad));
  }
});

test('로컬: localhost는 아무 포트나, 다른 호스트는 막는다', () => {
  assert.equal(allowedRedirect('http://localhost:5177/manage', dev), 'http://localhost:5177/manage');
  assert.equal(allowedRedirect('http://127.0.0.1:5176', dev), 'http://127.0.0.1:5176/');
  assert.equal(allowedRedirect('http://localhost.evil.example:5177', dev), null);
  assert.equal(allowedRedirect('https://localhost:5177', dev), null);
});
