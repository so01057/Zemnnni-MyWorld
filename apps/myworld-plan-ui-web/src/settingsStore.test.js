import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { REQUEST_LIMIT_MS, REREAD_DELAY_MS, SAVE_FAILED_MESSAGE, createSettingsStore } from './settingsStore.js';

const STORED = { showHolidaysYn: 'Y', showAnniversariesYn: 'Y', showPeriodYn: 'N', defaultCycleLength: 30, historyCycleCount: 4, notificationTime: '21:00:00' };
const settle = () => new Promise((resolve) => { setImmediate(resolve); });

/*
 * 지어낸 서버. gets와 puts는 차례대로 쓸 답이고, 다 쓰면 바로 성공한다. PUT은 서버처럼 전체를 덮어쓴다.
 * 답: ms 뒤에 온다. fails 실패(status를 주면 그 상태), hangs 답이 없음, loses 저장하고 답만 끊김. 끊긴 요청은 저장되지 않는다.
 * sent의 LEAVE는 떠날 때 보낸 것이고 그 본문은 leaves에 쌓인다
 */
function setup(t, { gets = [], puts = [], stored = STORED } = {}) {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const s = { stored, sent: [], leaves: [], signals: [], notices: [], screens: [], get screen() { return s.screens.at(-1); } };
  const answer = (answers, body, signal) => new Promise((resolve, reject) => {
    const { ms = 0, fails, status, hangs, loses } = answers.shift() ?? {};
    s.signals.push(signal);
    signal?.addEventListener('abort', () => reject(signal.reason));
    if (hangs) return;
    setTimeout(() => {
      if (signal?.aborted) return;
      if (fails) { reject(Object.assign(new Error('지어낸 실패'), { status })); return; }
      if (body) s.stored = JSON.parse(body);
      if (loses) reject(new TypeError('지어낸 끊김'));
      else resolve(s.stored);
    }, ms);
  });
  const api = (path, { method = 'GET', body, signal } = {}) => {
    assert.equal(path, '/settings');
    s.sent.push(method);
    return answer(method === 'PUT' ? puts : gets, body, signal);
  };
  s.store = createSettingsStore({ api, onChange: (settings) => s.screens.push(settings), onSaveFailed: (text) => s.notices.push(text) });
  s.leave = () => s.store.leave((body, signal) => {
    s.sent.push('LEAVE');
    s.leaves.push(JSON.parse(body));
    return answer(puts, body, signal);
  });
  s.pass = async (ms) => {
    await settle();
    for (let left = ms; left > 0; left -= 10) { t.mock.timers.tick(Math.min(left, 10)); await settle(); }
  };
  return s;
}

test('설정을 모르는 채 저장하면 먼저 읽는다. 꺼 둔 Pink와 나머지 값은 그대로이고, 읽은 값이 화면에 들어간다', async (t) => {
  const s = setup(t, { gets: [{ fails: true }] });
  s.store.load();
  await s.pass(20);
  assert.equal(s.screen.showPeriod, null);

  s.store.change({ showHolidays: false });
  assert.deepEqual([s.screen.showHolidays, s.screen.showPeriod], [false, null], '저장을 기다리지 않고 화면이 바뀐다');
  await s.pass(50);
  assert.deepEqual(s.sent, ['GET', 'GET', 'PUT']);
  assert.deepEqual(s.stored, { ...STORED, showHolidaysYn: 'N', notificationTime: '21:00' });
  assert.deepEqual(s.screen, {
    showHolidays: false, showAnniversaries: true, showPeriod: false, defaultCycleLength: 30, historyCycleCount: 4, notificationTime: '21:00', unread: false,
  });
  assert.ok(s.screens.every((screen) => screen.showPeriod !== true), '꺼 둔 Pink는 한 번도 켜진 것으로 나오지 않는다');
  await s.pass(REREAD_DELAY_MS);
  assert.deepEqual(s.sent, ['GET', 'GET', 'PUT'], '이미 알면 다시 읽지 않는다');
});

test('화면은 이 저장 길만 쓴다', () => {
  const source = (name) => readFileSync(new URL(name, import.meta.url), 'utf8');
  assert.doesNotMatch(source('./App.jsx'), /['"`]\/settings['"`]/);
  assert.match(source('./App.jsx'), /= usePlanSettings\(\{ api, accessToken, url: `\$\{GATEWAY_URL\}\$\{PLAN_PATH\}\/settings`, onSaveFailed: showToast \}\)/);
  assert.match(source('./usePlanSettings.js'), /createSettingsStore\(\{ api,/);
});

for (const gap of [60, 800]) {
  test(`첫 답이 실패하고 다음 답이 1.5초 걸려도 ${gap}ms 간격으로 끈 두 설정이 모두 저장된다`, async (t) => {
    const s = setup(t, { gets: [{ fails: true }, { ms: 1500 }] });
    s.store.load();
    await s.pass(20);
    s.store.change({ showHolidays: false });
    await s.pass(gap);
    s.store.change({ showAnniversaries: false });
    await s.pass(3000);
    assert.deepEqual(s.stored, { ...STORED, showHolidaysYn: 'N', showAnniversariesYn: 'N', notificationTime: '21:00' });
    assert.deepEqual([s.screen.showHolidays, s.screen.showAnniversaries, s.screen.showPeriod], [false, false, false]);
    assert.deepEqual(s.notices, []);
  });
}

test('느린 첫 읽기가 끝나기 전에 바꾼 것도 그 답 위에 얹어 저장한다', async (t) => {
  const s = setup(t, { gets: [{ ms: 2500 }] });
  s.store.load();
  await s.pass(100);
  s.store.change({ showHolidays: false });
  s.store.change({ notificationTime: '07:15' });
  await s.pass(3000);
  assert.deepEqual(s.sent, ['GET', 'PUT', 'PUT']);
  assert.deepEqual(s.stored, { ...STORED, showHolidaysYn: 'N', notificationTime: '07:15' });
  assert.deepEqual([s.screen.showHolidays, s.screen.notificationTime], [false, '07:15']);
});

test('먼저 읽기가 실패하면 보내지 않고, 알리고 되돌린다', async (t) => {
  const s = setup(t, { gets: [{ fails: true }, { fails: true }] });
  s.store.load();
  await s.pass(20);
  s.store.change({ notificationTime: '07:15' });
  assert.equal(s.screen.notificationTime, '07:15');
  await s.pass(50);
  assert.deepEqual(s.sent, ['GET', 'GET']);
  assert.deepEqual(s.notices, [SAVE_FAILED_MESSAGE]);
  assert.deepEqual([s.screen.notificationTime, s.screen.showPeriod], ['09:00', null]);
  assert.deepEqual(s.stored, STORED);
});

test('PUT이 실패하면 알리고 그 값만 되돌리며, 뒤의 저장은 이어서 한다', async (t) => {
  const s = setup(t, { puts: [{ ms: 300, fails: true }] });
  s.store.load();
  await s.pass(20);
  s.store.change({ showHolidays: false });
  s.store.change({ showAnniversaries: false });
  await s.pass(1000);
  assert.deepEqual(s.notices, [SAVE_FAILED_MESSAGE]);
  assert.deepEqual([s.screen.showHolidays, s.screen.showAnniversaries], [true, false]);
  assert.deepEqual(s.stored, { ...STORED, showAnniversariesYn: 'N', notificationTime: '21:00' });
});

test('실패하는 사이 같은 칸을 다시 바꿨으면 새 값을 덮지 않고, 새 값이 저장되면 실패를 알리지 않는다', async (t) => {
  const s = setup(t, { puts: [{ ms: 300, fails: true }, { ms: 300 }] });
  s.store.load();
  await s.pass(20);
  s.store.change({ notificationTime: '07:15' });
  await s.pass(100);
  s.store.change({ notificationTime: '08:30' });
  await s.pass(250);
  assert.equal(s.screen.notificationTime, '08:30');
  await s.pass(1000);
  assert.deepEqual([s.screen.notificationTime, s.stored.notificationTime, s.notices.length], ['08:30', '08:30', 0]);
});

test('답이 없는 저장은 끊고 알린 뒤 다음 저장으로 넘어간다', async (t) => {
  const s = setup(t, { puts: [{ hangs: true }] });
  s.store.load();
  await s.pass(20);
  s.store.change({ showHolidays: false });
  s.store.change({ showAnniversaries: false });
  await s.pass(REQUEST_LIMIT_MS + 100);
  assert.equal(s.notices.length, 1);
  assert.deepEqual([s.screen.showHolidays, s.screen.showAnniversaries, s.stored.showAnniversariesYn], [true, false, 'N']);
});

test('Pink 계산 방식도 같은 줄에서 저장하고, 끝난 뒤에 화면이 바뀐다. 실패는 부른 쪽이 받는다', async (t) => {
  const s = setup(t, { puts: [{ ms: 300 }, { ms: 300 }, { fails: true }] });
  s.store.load();
  await s.pass(20);
  s.store.change({ showHolidays: false });
  const saving = s.store.save({ defaultCycleLength: null, historyCycleCount: 6 });
  await s.pass(100);
  assert.equal(s.screen.defaultCycleLength, 30);
  await s.pass(1000);
  await saving;
  assert.deepEqual(s.stored, { ...STORED, showHolidaysYn: 'N', defaultCycleLength: null, historyCycleCount: 6, notificationTime: '21:00' });
  assert.deepEqual([s.screen.defaultCycleLength, s.screen.historyCycleCount], [null, 6]);

  const rejected = assert.rejects(s.store.save({ defaultCycleLength: 28, historyCycleCount: 6 }), /지어낸 실패/);
  await s.pass(50);
  await rejected;
  assert.deepEqual([s.screen.defaultCycleLength, s.notices.length], [null, 0]);
});

test('다시 읽기가 성공하면 값이 들어오고, 못 읽었다는 표시는 한 번도 나오지 않는다', async (t) => {
  const s = setup(t, { gets: [{ fails: true }], stored: { ...STORED, showPeriodYn: 'Y' } });
  s.store.load();
  await s.pass(REREAD_DELAY_MS - 100);
  assert.deepEqual([s.sent.length, s.screen.showPeriod], [1, null]);
  await s.pass(300);
  assert.deepEqual([s.sent.length, s.screen.showPeriod], [2, true]);
  assert.ok(s.screens.every((screen) => !screen.unread));
});

test('다시 읽기도 실패하면 그때 표시하고, 뒤에 저장하며 값을 알게 되면 표시가 사라진다', async (t) => {
  const s = setup(t, { gets: [{ fails: true }, { ms: 500, fails: true }], stored: { ...STORED, showPeriodYn: 'Y' } });
  s.store.load();
  await s.pass(REREAD_DELAY_MS + 300);
  assert.deepEqual([s.sent.length, s.screen.unread], [2, false], '다시 읽는 중에는 표시하지 않는다');
  await s.pass(500);
  assert.deepEqual([s.screen.unread, s.screen.showPeriod], [true, null]);
  await s.pass(REREAD_DELAY_MS * 3);
  assert.equal(s.sent.length, 2, '스스로 다시 읽는 것은 한 번뿐이다');

  s.store.change({ showHolidays: false });
  await s.pass(50);
  assert.deepEqual([s.screen.unread, s.screen.showPeriod, s.stored.showPeriodYn], [false, true, 'Y']);
});

test('화면을 떠나거나 새로 읽기 시작하면 앞 읽기의 다시 읽기는 하지 않는다', async (t) => {
  const s = setup(t, { gets: [{ fails: true }] });
  s.store.load();
  await s.pass(20);
  s.store.stop();
  await s.pass(REREAD_DELAY_MS * 2);
  assert.deepEqual([s.sent.length, s.screen.unread], [1, false]);
});

test('요청마다 끊는 신호를 넘기고, 끝난 요청의 시계는 지운다', async (t) => {
  const s = setup(t);
  s.store.load();
  await s.pass(20);
  s.store.change({ showHolidays: false });
  await s.pass(REQUEST_LIMIT_MS + 100);
  assert.equal(s.signals.length, 2);
  assert.ok(s.signals.every((signal) => signal instanceof AbortSignal && !signal.aborted));
});

test('스스로 다시 읽기도 줄에 선다. 먼저 선 저장이 값을 알아 오면 읽지 않는다', async (t) => {
  const s = setup(t, { gets: [{ fails: true }, { ms: 300 }] });
  s.store.load();
  await s.pass(REREAD_DELAY_MS - 100);
  s.store.change({ showHolidays: false });
  await s.pass(2000);
  assert.deepEqual(s.sent, ['GET', 'GET', 'PUT']);
});

test('스위치와 까닭 글이 이어져 있다', () => {
  const app = readFileSync(new URL('./App.jsx', import.meta.url), 'utf8');
  assert.match(app, /aria-describedby=\{describedBy\}/);
  assert.match(app, /describedBy=\{settingsUnread \? unreadId : undefined\}/);
  assert.match(app, /<AlbumWarning id=\{unreadId\}>/);
});

/* 저장이 실패한 뒤 한 번 다시 읽기 */

const PINK_ON = { ...STORED, showPeriodYn: 'Y' };

test('서버는 저장했는데 답만 잃으면 다시 읽어 새 값을 지키고, 이어서 다른 설정을 저장해도 지켜진다', async (t) => {
  const s = setup(t, { puts: [{ ms: 300, loses: true }], stored: PINK_ON });
  s.store.load();
  await s.pass(20);
  s.store.change({ showPeriod: false });
  const from = s.screens.length;
  await s.pass(1000);
  assert.deepEqual(s.sent, ['GET', 'PUT', 'GET']);
  assert.deepEqual(s.notices, []);
  s.store.change({ showHolidays: false });
  await s.pass(100);
  assert.deepEqual([s.stored.showPeriodYn, s.stored.showHolidaysYn], ['N', 'N']);
  assert.ok(s.screens.slice(from).every((screen) => screen.showPeriod === false), '껐던 Pink가 도로 켜져 보이지 않는다');
});

test('답을 잃은 Pink 계산 방식도 저장돼 있으면 성공이다', async (t) => {
  const s = setup(t, { puts: [{ loses: true }] });
  s.store.load();
  await s.pass(20);
  const saving = s.store.save({ defaultCycleLength: 28, historyCycleCount: null });
  await s.pass(100);
  await saving;
  assert.deepEqual([s.screen.defaultCycleLength, s.screen.historyCycleCount], [28, null]);
});

test('다시 읽는 동안 같은 칸을 바꾸면 새 값을 덮지 않고, 줄에 남은 바꿈은 다시 읽은 값에 얹는다', async (t) => {
  const s = setup(t, { gets: [{}, { ms: 500 }], puts: [{ loses: true }] });
  s.store.load();
  await s.pass(20);
  s.store.change({ notificationTime: '07:15' });
  await s.pass(100);
  assert.deepEqual(s.sent, ['GET', 'PUT', 'GET']);
  s.store.change({ notificationTime: '08:30' });
  s.store.change({ showHolidays: false });
  const from = s.screens.length;
  await s.pass(1000);
  assert.ok(s.screens.slice(from).every((screen) => screen.notificationTime === '08:30'));
  assert.deepEqual([s.stored.notificationTime, s.stored.showHolidaysYn, s.notices.length], ['08:30', 'N', 0]);
});

test('알림은 다시 읽은 뒤에 낸다. 다시 읽기도 실패하면 앞서 알던 값으로 돌아가며 알린다', async (t) => {
  const s = setup(t, { gets: [{}, { ms: 500, fails: true }], puts: [{ fails: true, status: 503 }] });
  s.store.load();
  await s.pass(20);
  s.store.change({ showHolidays: false });
  await s.pass(300);
  assert.deepEqual([s.notices.length, s.screen.showHolidays], [0, false]);
  await s.pass(500);
  assert.deepEqual(s.sent, ['GET', 'PUT', 'GET']);
  assert.deepEqual([s.notices.length, s.screen.showHolidays, s.screen.showPeriod], [1, true, false]);
});

test('서버가 거절한 저장(4xx)은 다시 읽지 않고 바로 알린다', async (t) => {
  const s = setup(t, { puts: [{ fails: true, status: 400 }] });
  s.store.load();
  await s.pass(20);
  s.store.change({ showHolidays: false });
  await s.pass(100);
  assert.deepEqual(s.sent, ['GET', 'PUT']);
  assert.deepEqual([s.notices.length, s.screen.showHolidays], [1, true]);
});

/* 화면을 떠날 때 */

test('앞 저장의 답이 1초 걸리는 동안 떠나면, 보내던 것과 기다리던 것을 모두 얹어 바로 한 번 보낸다', async (t) => {
  const s = setup(t, { puts: [{ ms: 1000 }], stored: PINK_ON });
  s.store.load();
  await s.pass(20);
  s.store.change({ showHolidays: false });
  s.store.change({ showPeriod: false });
  await s.pass(20);
  assert.deepEqual(s.sent, ['GET', 'PUT']);
  s.leave();
  assert.deepEqual(s.sent, ['GET', 'PUT', 'LEAVE'], 'pagehide가 끝나기 전에 나가야 한다');
  assert.deepEqual(s.leaves, [{ ...PINK_ON, showHolidaysYn: 'N', showPeriodYn: 'N', notificationTime: '21:00' }]);
  assert.ok(s.signals[1].aborted, '늦게 닿아 덮지 않게 앞 저장을 끊는다');
  await s.pass(3000);
  assert.deepEqual(s.stored, s.leaves[0]);
});

test('설정을 모르는 채 떠나면 아무것도 보내지 않는다', async (t) => {
  const s = setup(t, { gets: [{ hangs: true }] });
  s.store.load();
  await s.pass(20);
  s.store.change({ showHolidays: false });
  s.leave();
  await s.pass(100);
  assert.deepEqual(s.sent, ['GET']);
});

test('남은 것이 없이 떠나면 보내지 않는다', async (t) => {
  const s = setup(t);
  s.leave();
  s.store.load();
  await s.pass(20);
  s.leave();
  s.store.change({ showHolidays: false });
  await s.pass(100);
  s.leave();
  assert.deepEqual(s.sent, ['GET', 'PUT']);
});

test('뒤로 가기로 그대로 돌아오면 거듭 보내지 않고, 줄이 이어지며 화면과 저장값이 맞는다', async (t) => {
  const s = setup(t, { puts: [{ ms: 1000 }, { ms: 300 }], stored: PINK_ON });
  s.store.load();
  await s.pass(20);
  s.store.change({ showHolidays: false });
  s.store.change({ showPeriod: false });
  const saving = s.store.save({ defaultCycleLength: null, historyCycleCount: 6 });
  await s.pass(20);
  s.leave();
  s.leave();
  s.store.load();
  await s.pass(1000);
  await saving;
  assert.deepEqual(s.sent, ['GET', 'PUT', 'LEAVE', 'GET']);
  s.store.change({ notificationTime: '07:15' });
  await s.pass(100);
  assert.deepEqual(s.sent, ['GET', 'PUT', 'LEAVE', 'GET', 'PUT']);
  assert.deepEqual(s.stored, {
    showHolidaysYn: 'N', showAnniversariesYn: 'Y', showPeriodYn: 'N', defaultCycleLength: null, historyCycleCount: 6, notificationTime: '07:15',
  });
  assert.deepEqual(s.screen, {
    showHolidays: false, showAnniversaries: true, showPeriod: false, defaultCycleLength: null, historyCycleCount: 6, notificationTime: '07:15', unread: false,
  });
  assert.deepEqual(s.notices, []);
});

test('돌아와 더 바꾸고 앞 것의 답 전에 또 떠나면, 새 것까지 얹어 다시 보낸다', async (t) => {
  const s = setup(t, { puts: [{ ms: 1000 }, { ms: 1000 }] });
  s.store.load();
  await s.pass(20);
  s.store.change({ showHolidays: false });
  await s.pass(20);
  s.leave();
  s.store.change({ showAnniversaries: false });
  await s.pass(20);
  s.leave();
  await s.pass(2000);
  assert.deepEqual(s.sent, ['GET', 'PUT', 'LEAVE', 'LEAVE']);
  assert.deepEqual([s.stored.showHolidaysYn, s.stored.showAnniversariesYn, s.notices.length], ['N', 'N', 0]);
});

test('떠날 때 보낸 것이 실패한 채 돌아오면 한 번 다시 읽어 되돌리고 알리며, 다음 저장은 이어서 한다', async (t) => {
  const s = setup(t, { puts: [{ ms: 1000 }, { fails: true }] });
  s.store.load();
  await s.pass(20);
  s.store.change({ showHolidays: false });
  s.store.change({ showAnniversaries: false });
  await s.pass(20);
  s.leave();
  await s.pass(100);
  assert.deepEqual(s.sent, ['GET', 'PUT', 'LEAVE', 'GET']);
  assert.deepEqual(s.notices, [SAVE_FAILED_MESSAGE, SAVE_FAILED_MESSAGE]);
  assert.deepEqual([s.screen.showHolidays, s.screen.showAnniversaries], [true, true]);
  s.store.change({ showHolidays: false });
  await s.pass(100);
  assert.equal(s.stored.showHolidaysYn, 'N');
});
