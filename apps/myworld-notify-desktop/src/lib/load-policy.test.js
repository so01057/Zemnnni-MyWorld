import assert from 'node:assert/strict';
import { test } from 'node:test';
import { createLoadPolicy } from './load-policy.js';

const target = { url: 'https://notify.zemnnni.com/', origin: 'https://notify.zemnnni.com', local: false };
const LOGIN = 'https://auth.zemnnni.com/?redirect_uri=x';

test('4xx 와 5xx 는 서버 글 대신 안내, 정상 응답과 안내 페이지 자신은 그대로', () => {
  for (const status of [400, 403, 404, 429, 500, 503]) assert.equal(createLoadPolicy(target).navigated(target.url, status), 'offline', String(status));
  for (const status of [200, 304]) assert.equal(createLoadPolicy(target).navigated(target.url, status), 'page', String(status));
  assert.equal(createLoadPolicy(target).navigated('file:///C:/app/offline/index.html', -1), 'page');
  assert.equal(createLoadPolicy(target).navigated(LOGIN, 404), 'offline');
});

test('소셜 로그인 제공자의 4xx 는 그 화면을 그대로 두고, 5xx 는 안내', () => {
  for (const status of [400, 401, 403]) assert.equal(createLoadPolicy(target).navigated('https://accounts.google.com/x', status), 'page');
  assert.equal(createLoadPolicy(target).navigated('https://kauth.kakao.com/x', 503), 'offline');
});

test('401 은 로그인으로 보내고, 다녀와서도 401 이면 안내에서 멈춘다', () => {
  const policy = createLoadPolicy(target);
  assert.equal(policy.navigated(target.url, 401), 'login');
  assert.equal(policy.navigated(LOGIN, 200), 'page');
  assert.equal(policy.navigated(target.url, 401), 'offline');
  assert.equal(policy.navigated(target.url, 401), 'offline', '저절로 다시 부를 때는 로그인으로 보내지 않는다');
  policy.retried();
  assert.equal(policy.navigated(target.url, 401), 'login', '사용자가 누르면 다시 보낸다');
});

test('401: 알림 화면이 한 번 뜬 뒤나 로그인 화면이 안 떴을 때는 다시 로그인으로 보낸다', () => {
  const policy = createLoadPolicy(target);
  policy.navigated(target.url, 401);
  policy.navigated(target.url, 200);
  assert.equal(policy.navigated(target.url, 401), 'login');
  assert.equal(policy.failed(LOGIN), 'offline');
  assert.equal(policy.navigated(target.url, 401), 'login');
});

test('offlineQuery: 안내를 보인 채 또 실패했을 때만 값이 있다', () => {
  const policy = createLoadPolicy(target);
  policy.failed(target.url);
  assert.deepEqual(policy.offlineQuery(1), {});
  policy.navigated('file:///C:/app/offline/index.html', -1);
  policy.navigated(target.url, 503);
  assert.deepEqual(policy.offlineQuery(2), { failedAt: '2', manual: '0', focus: '0' });
  policy.navigated(target.url, 200);
  policy.failed(target.url);
  assert.deepEqual(policy.offlineQuery(3), {});
});

test('offlineQuery: 단추에 초점이 있었으면 돌려주고, 눌러서 실패한 것만 소리로 알린다', () => {
  const policy = createLoadPolicy(target);
  const failAgain = () => {
    policy.failed(target.url);
    return policy.offlineQuery(1);
  };
  failAgain();
  policy.retryFocused(true);
  assert.deepEqual(failAgain(), { failedAt: '1', manual: '0', focus: '1' });
  assert.deepEqual(failAgain(), { failedAt: '1', manual: '0', focus: '0' }, '새 안내 페이지가 다시 알려 주지 않으면 없는 것이다');
  policy.retried();
  assert.deepEqual(failAgain(), { failedAt: '1', manual: '1', focus: '1' });
  policy.retryFocused(true);
  policy.navigated(target.url, 200);
  failAgain();
  assert.deepEqual(failAgain(), { failedAt: '1', manual: '0', focus: '0' }, '화면이 한 번 뜨면 앞의 초점은 잊는다');
});

test('offlineQuery: 눌러서 다시 불렀고 401 뒤 로그인 화면이 답하지 않아도 누른 것을 잊지 않는다', () => {
  const policy = createLoadPolicy(target);
  policy.navigated(target.url, 401);
  policy.failed(LOGIN);
  assert.deepEqual(policy.offlineQuery(1), {});
  policy.retried();
  assert.equal(policy.navigated(target.url, 401), 'login');
  policy.failed(LOGIN);
  assert.deepEqual(policy.offlineQuery(2), { failedAt: '2', manual: '1', focus: '1' });
});
