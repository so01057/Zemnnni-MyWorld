import { test } from 'node:test';
import assert from 'node:assert/strict';
import { notificationHref, safePath } from './link.js';

const URLS = { plan: 'http://localhost:5176', blog: 'https://blog.example.test/', system: '' };

test('safePath: /로 시작하는 경로만 받는다', () => {
  assert.equal(safePath('/calendars/1'), '/calendars/1');
  assert.equal(safePath('/posts/한글?tab=a#b'), '/posts/한글?tab=a#b');
  assert.equal(safePath('/'), '/');
});

test('safePath: 빈 값과 글자가 아닌 값은 누를 수 없다', () => {
  for (const v of ['', null, undefined, 3, {}, ['/a']]) assert.equal(safePath(v), '');
});

test('safePath: 밖으로 나가는 모양을 거절한다', () => {
  const bad = [
    'https://evil.example/x', 'javascript:alert(1)', 'events/1', ' /a',
    '//evil.example', '//evil.example/x', '/\\evil.example', '/a\\b', '\\\\evil.example',
    '/a\tb', '/a\nb', '/a\rb', '/a\u0000b', '/a\u007fb', '/a\u0085b', '/a\u2028b',
    '/a\u202eb', '/a\u2066b',
  ];
  for (const v of bad) assert.equal(safePath(v), '', JSON.stringify(v));
});

test('safePath: 500자까지(글자 수)', () => {
  assert.equal(safePath('/' + '가'.repeat(499)).length, 500);
  assert.equal(safePath('/' + '가'.repeat(500)), '');
});

test('notificationHref: service의 화면 주소 + path', () => {
  assert.equal(notificationHref(URLS, 'plan', '/calendars/1?x=1'), 'http://localhost:5176/calendars/1?x=1');
  assert.equal(notificationHref(URLS, 'blog', '/posts/a'), 'https://blog.example.test/posts/a');
});

test('notificationHref: path가 비거나 나쁘면 링크가 없다', () => {
  assert.equal(notificationHref(URLS, 'plan', ''), '');
  assert.equal(notificationHref(URLS, 'plan', '//evil.example/x'), '');
  assert.equal(notificationHref(URLS, 'plan', '/\\evil.example'), '');
  assert.equal(notificationHref(URLS, 'plan', 'https://evil.example'), '');
});

test('notificationHref: 화면 주소를 모르는 service는 링크가 없다', () => {
  assert.equal(notificationHref(URLS, 'system', '/a'), '');
  assert.equal(notificationHref(URLS, 'unknown', '/a'), '');
  assert.equal(notificationHref(URLS, 'constructor', '/a'), '');
  assert.equal(notificationHref(URLS, '__proto__', '/a'), '');
  assert.equal(notificationHref(null, 'plan', '/a'), '');
});

test('notificationHref: 화면 주소가 http(s)가 아니면 링크가 없다', () => {
  assert.equal(notificationHref({ plan: 'javascript:alert(1)' }, 'plan', '/a'), '');
  assert.equal(notificationHref({ plan: 'not a url' }, 'plan', '/a'), '');
});

test('notificationHref: 만든 주소의 origin은 늘 화면 주소와 같다', () => {
  for (const path of ['/a/../b', '/@evil.example', '/a:b', '/%2F%2Fevil.example', '/?next=//evil.example']) {
    const href = notificationHref(URLS, 'plan', path);
    assert.equal(new URL(href).origin, 'http://localhost:5176', path);
  }
});
