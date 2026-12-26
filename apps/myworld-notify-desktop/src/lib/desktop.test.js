import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { loginPageUrl } from '../../../myworld-ui-common/src/auth/session.js';
import { documentTitle } from '../../../myworld-notify-ui-web/src/lib/rooms.js';
import { isAutoStartOn, shouldRegisterAutoStart } from './auto-start.js';
import { APP_ID, DATA_DIR, DEFAULT_APP_URL, loginUrl, resolveAppUrl } from './config.js';
import { appIconPng, badgePng, drawAppIcon, drawBadge } from './icon.js';
import { externalTarget, isAllowedInApp, isSameOrigin, RETRY_URL } from './navigation.js';
import { needsTrayNotice, SETTLE_MS, toastBody, toastCount } from './toast.js';
import { badgeLabel, parseUnreadTitle, trayTooltip } from './unread.js';
import { DEFAULT_SIZE, normalizeWindowState } from './window-state.js';

test('parseUnreadTitle: 화면이 지금 쓰는 제목(documentTitle)을 그대로 읽는다', () => {
  for (const count of [0, 1, 3, 99, 100, 12345]) assert.equal(parseUnreadTitle(documentTitle(count)), count);
});

test('parseUnreadTitle: 형식이 맞지 않으면 null', () => {
  for (const title of ['', 'myworld 알림', '로그인', '(3)알림', '(0) 알림', '(03) 알림', '(-1) 알림', '(3) 알림 ', ' (3) 알림', '(3) 알림 - x', '(1e3) 알림', '(1234567890) 알림', undefined, null, 3]) {
    assert.equal(parseUnreadTitle(title), null, String(title));
  }
});

test('badgeLabel: 1~99, 넘으면 99+, 0 이거나 모르면 없음', () => {
  assert.equal(badgeLabel(1), '1');
  assert.equal(badgeLabel(99), '99');
  assert.equal(badgeLabel(100), '99+');
  assert.equal(badgeLabel(0), '');
  assert.equal(badgeLabel(null), '');
  assert.equal(badgeLabel(-2), '');
  assert.equal(badgeLabel(1.5), '');
});

test('trayTooltip: 안 읽은 수가 있을 때만 붙인다', () => {
  assert.equal(trayTooltip(0), 'myworld 알림');
  assert.equal(trayTooltip(null), 'myworld 알림');
  assert.equal(trayTooltip(3), 'myworld 알림 · 안 읽은 알림 3개');
  assert.equal(trayTooltip(250), 'myworld 알림 · 안 읽은 알림 99+개');
});

test('isAllowedInApp: zemnnni.com 과 소셜 로그인 주소의 https 만', () => {
  for (const url of [
    'https://notify.zemnnni.com/',
    'https://auth.zemnnni.com/login?redirect=x',
    'https://zemnnni.com/',
    'https://NOTIFY.ZEMNNNI.COM/rooms/plan',
    'https://kauth.kakao.com/oauth/authorize?client_id=x',
    'https://accounts.kakao.com/login',
    'https://accounts.google.com/o/oauth2/v2/auth',
  ]) assert.equal(isAllowedInApp(url), true, url);
  for (const url of [
    'http://notify.zemnnni.com/',
    'https://zemnnni.com.evil.example/',
    'https://evilzemnnni.com/',
    'https://zemnnni.com@evil.example/',
    'https://user:pw@notify.zemnnni.com/',
    'https://evil.example/?next=https://notify.zemnnni.com',
    'https://www.google.com/',
    'https://kakao.com/',
    'http://localhost:5181/',
    'file:///C:/Windows/win.ini',
    'javascript:alert(1)',
    'data:text/html,x',
    RETRY_URL,
    'about:blank',
    '',
    null,
  ]) assert.equal(isAllowedInApp(url), false, String(url));
});

test('isAllowedInApp: 개발용 로컬 주소로 띄웠을 때만 loopback 이 된다', () => {
  const local = { local: true };
  assert.equal(isAllowedInApp('http://localhost:5173/login', local), true);
  assert.equal(isAllowedInApp('http://127.0.0.1:8080/oauth2/authorization/kakao', local), true);
  assert.equal(isAllowedInApp('https://kauth.kakao.com/oauth/authorize', local), true);
  assert.equal(isAllowedInApp('http://192.168.0.10:5181/', local), false);
  assert.equal(isAllowedInApp('http://localhost.evil.example/', local), false);
  assert.equal(isAllowedInApp('file:///C:/x.html', local), false);
});

test('externalTarget: http·https 만 기본 브라우저로 넘긴다', () => {
  assert.equal(externalTarget('https://example.com/a?b=1'), 'https://example.com/a?b=1');
  assert.equal(externalTarget('http://example.com'), 'http://example.com/');
  for (const url of ['file:///C:/x.exe', 'javascript:alert(1)', 'ms-settings:', 'mailto:a@example.com', RETRY_URL, 'not a url', '', undefined]) {
    assert.equal(externalTarget(url), null, String(url));
  }
});

test('isSameOrigin: 알림 화면 자신만', () => {
  assert.equal(isSameOrigin('https://notify.zemnnni.com/rooms/plan', 'https://notify.zemnnni.com'), true);
  assert.equal(isSameOrigin('https://auth.zemnnni.com/', 'https://notify.zemnnni.com'), false);
  assert.equal(isSameOrigin('http://notify.zemnnni.com/', 'https://notify.zemnnni.com'), false);
  assert.equal(isSameOrigin('', 'https://notify.zemnnni.com'), false);
});

test('resolveAppUrl: https 나 이 PC 의 http 만 받고 나머지는 기본 주소', () => {
  assert.deepEqual(resolveAppUrl(undefined), { url: `${DEFAULT_APP_URL}/`, origin: DEFAULT_APP_URL, local: false });
  assert.deepEqual(resolveAppUrl('http://localhost:5181'), { url: 'http://localhost:5181/', origin: 'http://localhost:5181', local: true });
  assert.deepEqual(resolveAppUrl(' http://127.0.0.1:5181/ '), { url: 'http://127.0.0.1:5181/', origin: 'http://127.0.0.1:5181', local: true });
  assert.equal(resolveAppUrl('https://notify.example.com/x').url, 'https://notify.example.com/x');
  assert.equal(resolveAppUrl('https://notify.example.com/x').local, false);
  for (const bad of ['http://example.com/', 'file:///C:/x.html', 'javascript:alert(1)', 'https://a:b@example.com/', 'nonsense', '']) {
    assert.equal(resolveAppUrl(bad).url, `${DEFAULT_APP_URL}/`, bad);
  }
});

test('toastCount: 수가 늘었고 창이 안 보이거나 포커스가 없을 때만', () => {
  const settled = { msSinceLoad: SETTLE_MS };
  assert.equal(toastCount({ previous: 1, next: 3, visible: false, focused: false, ...settled }), 2);
  assert.equal(toastCount({ previous: 0, next: 1, visible: true, focused: false, ...settled }), 1);
  assert.equal(toastCount({ previous: 1, next: 3, visible: true, focused: true, ...settled }), 0);
  assert.equal(toastCount({ previous: 3, next: 3, visible: false, focused: false, ...settled }), 0);
  assert.equal(toastCount({ previous: 3, next: 1, visible: false, focused: false, ...settled }), 0);
});

test('toastCount: 앞의 수를 모르거나 화면이 막 떴으면 띄우지 않는다', () => {
  const hidden = { visible: false, focused: false };
  assert.equal(toastCount({ previous: null, next: 5, msSinceLoad: SETTLE_MS, ...hidden }), 0);
  assert.equal(toastCount({ previous: 2, next: null, msSinceLoad: SETTLE_MS, ...hidden }), 0);
  assert.equal(toastCount({ previous: 0, next: 5, msSinceLoad: 0, ...hidden }), 0);
  assert.equal(toastCount({ previous: 0, next: 5, msSinceLoad: SETTLE_MS - 1, ...hidden }), 0);
  assert.equal(toastCount({ previous: 0, next: 5, msSinceLoad: undefined, ...hidden }), 0);
  assert.equal(toastBody(2), '새 알림 2개');
});

test('normalizeWindowState: 기억한 위치가 지금 모니터 안일 때만 쓴다', () => {
  const areas = [{ x: 0, y: 0, width: 1920, height: 1040 }, { x: -1920, y: 0, width: 1920, height: 1040 }];
  assert.deepEqual(normalizeWindowState({ x: -1500, y: 100, width: 500, height: 800, maximized: false }, areas), { x: -1500, y: 100, width: 500, height: 800, maximized: false });
  assert.deepEqual(normalizeWindowState({ x: 5000, y: 100, width: 500, height: 800 }, areas), { width: 500, height: 800, maximized: false });
  assert.deepEqual(normalizeWindowState({ x: 100, y: -500, width: 500, height: 800 }, areas), { width: 500, height: 800, maximized: false });
  assert.deepEqual(normalizeWindowState({ x: 100, y: 100, width: 500, height: 800, maximized: true }, []), { width: 500, height: 800, maximized: true });
});

test('normalizeWindowState: 없거나 깨진 값은 기본 크기', () => {
  for (const saved of [null, undefined, 'x', [], { width: 'a' }, { width: 10, height: 10 }, { width: 1.5, height: NaN }]) {
    assert.deepEqual(normalizeWindowState(saved, []), { ...DEFAULT_SIZE, maximized: false });
  }
});

test('아이콘과 배지: PNG 로 나오고 모르는 글자는 그리지 않는다', () => {
  const signature = [0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a];
  const icon = appIconPng(32);
  assert.deepEqual([...icon.subarray(0, 8)], signature);
  assert.equal(icon.readUInt32BE(16), 32);
  assert.equal(icon.readUInt32BE(20), 32);
  assert.equal(drawAppIcon(16).length, 16 * 16 * 4);
  assert.notDeepEqual(drawAppIcon(32, { dot: true }), drawAppIcon(32));
  for (const size of [16, 20, 24, 32]) {
    for (const label of ['1', '42', '99', '99+']) {
      const rgba = drawBadge(label, size);
      assert.equal(rgba.length, size * size * 4, label);
      const middleLeft = (size / 2) * size * 4;
      assert.deepEqual([...rgba.subarray(middleLeft, middleLeft + 3)], [207, 34, 46], label);
      assert.deepEqual([...badgePng(label, size).subarray(0, 8)], signature, label);
    }
  }
  assert.notDeepEqual(drawBadge('1'), drawBadge('7'));
  for (const label of ['', 'ab', '100', '1000', null]) assert.equal(badgePng(label), null, String(label));
});

test('배지: 16px 에서 글자가 바탕 밖으로 나가지 않고 획이 2px 이다', () => {
  const isWhite = (rgba, x, y) => rgba[(y * 16 + x) * 4 + 1] === 255;
  for (const label of ['8', '88', '99+']) {
    const rgba = drawBadge(label, 16);
    const xs = [];
    for (let y = 0; y < 16; y += 1) for (let x = 0; x < 16; x += 1) if (isWhite(rgba, x, y)) xs.push(x);
    assert.ok(Math.min(...xs) >= 1 && Math.max(...xs) <= 14, label);
    assert.equal(Math.min(...xs) + Math.max(...xs), 15, `${label} 는 가운데에 있다`);
  }
  const plus = drawBadge('99+', 16);
  assert.deepEqual([6, 7, 8, 9].map((x) => isWhite(plus, x, 3)), [false, true, true, false]);
});

test('첫 닫기 안내: 봤다고 적기 전까지만 보인다', () => {
  assert.equal(needsTrayNotice(null), true);
  assert.equal(needsTrayNotice({ autoStart: true }), true);
  assert.equal(needsTrayNotice({ autoStart: true, trayNoticeShown: true }), false);
});

test('loginUrl: 웹과 같은 로그인 주소이고, 로컬 주소로 띄웠으면 로컬 로그인 화면', () => {
  assert.equal(loginUrl(resolveAppUrl(undefined)), loginPageUrl('https://auth.zemnnni.com', `${DEFAULT_APP_URL}/`));
  assert.equal(loginUrl(resolveAppUrl('http://localhost:5181')), loginPageUrl('http://localhost:5173', 'http://localhost:5181/'));
  assert.equal(isAllowedInApp(loginUrl(resolveAppUrl(undefined))), true);
});

test('자동 실행: 처음 켰을 때만 스스로 등록하고, Windows 에서 끄거나 지운 것은 그대로 둔다', () => {
  assert.equal(shouldRegisterAutoStart(undefined, undefined), true);
  assert.equal(shouldRegisterAutoStart(undefined, { enabled: false }), false);
  assert.equal(shouldRegisterAutoStart(true, { enabled: false }), false);
  assert.equal(shouldRegisterAutoStart(true, { enabled: true }), false);
  assert.equal(shouldRegisterAutoStart(true, undefined), false);
  assert.equal(shouldRegisterAutoStart(false, undefined), false);
  assert.equal(isAutoStartOn({ enabled: true }), true);
  assert.equal(isAutoStartOn({ enabled: false }), false);
  assert.equal(isAutoStartOn(undefined), false);
});

test('제거 스크립트: 앱과 같은 이름을 쓰고 이 앱의 폴더 하나만 지운다', () => {
  const { build } = JSON.parse(readFileSync(new URL('../../package.json', import.meta.url), 'utf8'));
  const script = readFileSync(new URL(`../../${build.nsis.include}`, import.meta.url), 'utf8').replaceAll('\r\n', '\n');
  assert.equal(build.appId, APP_ID);
  assert.equal(build.nsis.deleteAppDataOnUninstall, false);
  assert.deepEqual([...script.matchAll(/^\s*Push "(.*)"\n\s*Call un\.removeTree$/gm)].map((match) => match[1]), [`$APPDATA\\${DATA_DIR}`]);
  assert.match(script, /로그인 정보도 지워집니다/);
});

test('제거 스크립트: 제거할 때 링크를 따라가지 않는다', () => {
  const script = readFileSync(new URL('../../installer/installer.nsh', import.meta.url), 'utf8').replace(/^\s*#.*$/gm, '');
  assert.doesNotMatch(script, /RMDir\s+\/r/i);
  assert.match(script, /= 0x410\s+System::Call 'kernel32::RemoveDirectoryW\(w R3\)'/);
  assert.match(script, /= 0x400\s+System::Call 'kernel32::DeleteFileW\(w R3\)'/);
  assert.match(script, /= 0x10\s+Push \$R3\s+Call un\.removeTree/);
});

test('제거 스크립트: 제거할 때 이름이 특이한 항목은 건너뛰고, 남은 것이 있는 폴더는 지우지 않는다', () => {
  const script = readFileSync(new URL('../../installer/installer.nsh', import.meta.url), 'utf8').replace(/^\s*#.*$/gm, '');
  const body = script.slice(script.indexOf('Function un.removeTree'), script.indexOf('FunctionEnd'));
  const skip = body.search(/StrCpy \$R3 \$R2 1 -1\s+\$\{if\} \$R3 != "\."\s+\$\{andIf\} \$R3 != " "\s+StrCpy \$R3 "\$R0\\\$R2"/);
  assert.ok(skip > 0 && skip < body.indexOf('GetFileAttributesW'), '속성을 묻기 전에 거른다');
  assert.deepEqual(script.match(/^\s*RMDir.*$/gim).map((line) => line.trim()), ['RMDir "$R0"']);
});
