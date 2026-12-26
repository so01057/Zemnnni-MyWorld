import { test } from 'node:test';
import assert from 'node:assert/strict';
import { WINDOWS_APP_URL, canGetWindowsApp } from './windowsApp.js';

const chrome = (platform) => `Mozilla/5.0 (${platform}) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36`;

test('Windows 브라우저에는 받기 링크를 보인다', () => {
  assert.equal(canGetWindowsApp(chrome('Windows NT 10.0; Win64; x64')), true);
  assert.equal(canGetWindowsApp(`${chrome('Windows NT 10.0; Win64; x64')} Edg/141.0.0.0`), true);
  assert.equal(canGetWindowsApp('Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:145.0) Gecko/20100101 Firefox/145.0'), true);
});

test('휴대폰·태블릿·맥·리눅스에는 보이지 않는다', () => {
  assert.equal(canGetWindowsApp(chrome('Linux; Android 10; K')), false);
  assert.equal(canGetWindowsApp('Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1'), false);
  assert.equal(canGetWindowsApp(chrome('Macintosh; Intel Mac OS X 10_15_7')), false);
  assert.equal(canGetWindowsApp(chrome('X11; Linux x86_64')), false);
  assert.equal(canGetWindowsApp(chrome('Windows NT 10.0; Win64; x64; Xbox; Xbox One')), false);
  assert.equal(canGetWindowsApp('Mozilla/5.0 (Windows Phone 10.0; Android 6.0.1) Mobile Safari/537.36'), false);
});

test('앱 창(Electron) 안에서는 보이지 않는다', () => {
  assert.equal(canGetWindowsApp(`${chrome('Windows NT 10.0; Win64; x64')} myworld-notify-desktop/0.1.0 Electron/45.0.0`), false);
});

test('user agent가 없으면 보이지 않는다', () => {
  assert.equal(canGetWindowsApp(undefined), false);
  assert.equal(canGetWindowsApp(''), false);
});

test('주소는 버전이 없는 고정 이름으로 최신 릴리스를 가리킨다', () => {
  assert.match(WINDOWS_APP_URL, /\/releases\/latest\/download\/MyWorld-Notify-Setup\.exe$/);
});
