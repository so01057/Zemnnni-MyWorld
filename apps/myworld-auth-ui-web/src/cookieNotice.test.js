import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import {
  COOKIE_BLOCKED, NETWORK_ERROR, OAUTH_REDIRECT_KEY, LoginError,
  clearOauthRedirect, cookiesBlocked, messageOf, readOauthRedirect, saveOauthRedirect,
} from './cookieNotice.js';

const app = readFileSync(new URL('./App.jsx', import.meta.url), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');

const ENGLISH = "Failed to read the 'sessionStorage' property from 'Window': Access is denied for this document.";

function securityError() {
  const error = new Error(ENGLISH);
  error.name = 'SecurityError';
  return error;
}

/* Chrome에서 쿠키를 전부 막으면 window.sessionStorage 게터가 SecurityError를 던진다 */
function blockedWindow() {
  const win = {};
  Object.defineProperty(win, 'sessionStorage', { get() { throw securityError(); } });
  return win;
}

const throwingWindow = {
  sessionStorage: {
    getItem() { throw securityError(); },
    setItem() { throw securityError(); },
    removeItem() { throw securityError(); },
  },
};

function workingWindow() {
  const data = new Map();
  return {
    data,
    sessionStorage: { getItem: (k) => data.get(k) ?? null, setItem: (k, v) => data.set(k, v), removeItem: (k) => data.delete(k) },
  };
}

const hasKorean = (text) => /[가-힣]/.test(text);

test('저장소를 막은 브라우저에서 돌아갈 주소 읽기는 값이 없는 것으로 본다', () => {
  for (const win of [blockedWindow(), throwingWindow, { sessionStorage: null }, undefined]) {
    assert.equal(readOauthRedirect(win), null);
  }
});

test('저장소를 막은 브라우저에서 돌아갈 주소 쓰기·지우기는 예외 없이 건너뛴다', () => {
  for (const win of [blockedWindow(), throwingWindow, { sessionStorage: null }, undefined]) {
    assert.doesNotThrow(() => saveOauthRedirect('http://localhost:5176', win));
    assert.doesNotThrow(() => clearOauthRedirect(win));
  }
});

test('저장소를 쓸 수 있으면 전과 같이 돌아갈 주소를 남기고 읽고 지운다', () => {
  const win = workingWindow();
  assert.equal(readOauthRedirect(win), null);
  saveOauthRedirect('http://localhost:5176', win);
  assert.equal(win.data.get(OAUTH_REDIRECT_KEY), 'http://localhost:5176');
  assert.equal(readOauthRedirect(win), 'http://localhost:5176');
  clearOauthRedirect(win);
  assert.equal(readOauthRedirect(win), null);
});

test('sessionStorage 게터가 SecurityError를 던지면 쿠키가 막힌 것으로 본다(Chromium은 이때도 cookieEnabled가 true다)', () => {
  assert.equal(cookiesBlocked(blockedWindow(), { cookieEnabled: true }), true);
  assert.equal(cookiesBlocked(blockedWindow(), undefined), true);
});

test('navigator.cookieEnabled가 false면 쿠키가 막힌 것으로 본다', () => {
  assert.equal(cookiesBlocked(workingWindow(), { cookieEnabled: false }), true);
});

test('쿠키가 될 수 있는 문맥은 막힌 것으로 보지 않는다', () => {
  assert.equal(cookiesBlocked(workingWindow(), { cookieEnabled: true }), false);
  assert.equal(cookiesBlocked(workingWindow(), {}), false);
  assert.equal(cookiesBlocked({ sessionStorage: null }, { cookieEnabled: true }), false);
  assert.equal(cookiesBlocked(undefined, undefined), false);
  const otherError = {};
  Object.defineProperty(otherError, 'sessionStorage', { get() { throw new TypeError('not supported'); } });
  assert.equal(cookiesBlocked(otherError, { cookieEnabled: true }), false);
  const throwingNav = {};
  Object.defineProperty(throwingNav, 'cookieEnabled', { get() { throw securityError(); } });
  assert.equal(cookiesBlocked(workingWindow(), throwingNav), false);
});

test('저장소·쿠키 접근 거부는 "서버에 연결할 수 없어요"가 아니라 쿠키 안내로 보인다', () => {
  assert.equal(messageOf(securityError(), '요청에 실패했습니다.'), COOKIE_BLOCKED);
  assert.notEqual(COOKIE_BLOCKED, NETWORK_ERROR);
  assert.match(COOKIE_BLOCKED, /쿠키를 막고 있어/);
  assert.match(COOKIE_BLOCKED, /쿠키를 허용한 뒤 다시 로그인해 주세요/);
});

test('fetch 실패(TypeError)는 네트워크 안내다', () => {
  assert.equal(messageOf(new TypeError('Failed to fetch'), '요청에 실패했습니다.'), NETWORK_ERROR);
  assert.equal(messageOf(new TypeError('Failed to fetch'), '요청에 실패했습니다.', '지어낸 연결 안내'), '지어낸 연결 안내');
});

test('화면이 쓴 문구(LoginError)는 그대로 보인다', () => {
  assert.equal(messageOf(new LoginError('아이디 또는 비밀번호가 올바르지 않습니다.'), '요청에 실패했습니다.'), '아이디 또는 비밀번호가 올바르지 않습니다.');
  assert.equal(messageOf(new LoginError(''), '요청에 실패했습니다.'), '요청에 실패했습니다.');
});

test('예외의 영어 원문은 어떤 경우에도 사용자에게 보이지 않는다', () => {
  const fallback = '요청에 실패했습니다.';
  const quota = new Error('The quota has been exceeded.');
  quota.name = 'QuotaExceededError';
  const errors = [
    securityError(),
    quota,
    new TypeError("Cannot read properties of null (reading 'getItem')"),
    new SyntaxError('Unexpected token < in JSON at position 0'),
    new Error('Something went wrong'),
    new RangeError('Maximum call stack size exceeded'),
    null,
    undefined,
    'plain string',
  ];
  for (const err of errors) {
    const shown = messageOf(err, fallback);
    assert.ok(hasKorean(shown), `한글 문구가 아니다: ${shown}`);
    assert.ok([COOKIE_BLOCKED, NETWORK_ERROR, fallback].includes(shown), `정해 둔 문구가 아니다: ${shown}`);
  }
});

test('로그인 화면은 sessionStorage·localStorage를 직접 부르지 않는다', () => {
  assert.doesNotMatch(app, /\b(sessionStorage|localStorage)\b/);
});

test('로그인 화면은 err.message를 그대로 보이지 않고, 던지는 오류는 모두 LoginError다', () => {
  assert.doesNotMatch(app, /err\.message/);
  assert.doesNotMatch(app, /throw new Error\(/);
  const caught = [...app.matchAll(/catch \(err\) \{([^}]*)\}/g)].map((m) => m[1].trim());
  assert.ok(caught.length >= 4, '로그인·가입·소셜 확인·소셜 가입의 catch를 찾지 못했다');
  for (const body of caught) assert.match(body, /^if \(request\.here\(\)\) setError\(messageOf\(err, MSG\.\w+(, MSG\.\w+)?\)\);$/);
});

test('쿠키가 막혀 있으면 로그인·가입·소셜 로그인 요청을 보내기 전에 멈춘다', () => {
  for (const handler of ['handleOAuthLogin', 'handleLogin', 'handleRegister', 'handleOAuthConfirm', 'handleOAuthRegister']) {
    const start = app.indexOf(`const ${handler} = `);
    assert.ok(start >= 0, `${handler}를 찾지 못했다`);
    const body = app.slice(start, app.indexOf('\n  };', start));
    const stop = body.indexOf('if (stopIfCookieBlocked()) return;');
    assert.ok(stop >= 0, `${handler}가 쿠키 막힘을 보지 않는다`);
    for (const leaving of ['fetch(', 'window.location']) {
      const at = body.indexOf(leaving);
      if (at >= 0) assert.ok(stop < at, `${handler}가 쿠키 막힘을 보기 전에 ${leaving}를 부른다`);
    }
  }
});

test('쿠키가 막혀 있으면 다른 오류가 없어도 안내가 보인다', () => {
  assert.match(app, /const shownError = errorLine\.line\.message \|\| \(cookieBlocked \? COOKIE_BLOCKED : ''\);/);
  assert.match(app, /const errorMsg = <LiveNotice line=\{\{ \.\.\.errorLine\.line, message: shownError \}\} \/>;/);
});

test('쿠키가 막혀 멈출 때는 알림 줄의 announce로 다시 알리고 포커스를 옮긴다', () => {
  assert.match(app, /if \(cookieBlocked\) errorLine\.announce\(COOKIE_BLOCKED\);/);
});

test('돌아갈 주소는 로그인이 이어지는 동안에만 둔다: 로그인이 끝날 때와 로그인 화면으로 돌아올 때 지운다', () => {
  const source = app.replace(/\r\n/g, '\n');
  /* 소셜 로그인으로 이어지는 중(대기 정보 조회·확인 화면)에는 지우지 않는다 */
  assert.equal(source.match(/clearOauthRedirect\(\)/g).length, 2, '로그인 완료와 dropOauthRedirect 두 곳뿐이다');
  assert.match(source, /const showLogin = \(\) => \{ dropOauthRedirect\(failedSocial\); setView\('login'\); \};/);
  assert.match(source, /goTo\('login'\);\n    dropOauthRedirect\(true\);/);
  assert.match(source, /const giveUpSocial = \(\) => \{ goTo\('login'\); setPendingToken\(''\); dropOauthRedirect\(true\); \};/);
  assert.equal(source.match(/giveUpSocial\(\);/g).length, 4, '소셜 화면의 그만두기 버튼 넷');
});
