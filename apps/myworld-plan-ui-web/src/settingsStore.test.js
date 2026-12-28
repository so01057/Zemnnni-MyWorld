import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { readSettings, settingsPayload } from './planSettings.js';
import { REQUEST_LIMIT_MS, REREAD_LIMIT_MS, limited } from './settingsLeave.js';
import { GIVE_UP_DELAY_MS, REREAD_DELAY_MS, SAVE_FAILED_MESSAGE, createSettingsStore } from './settingsStore.js';

const STORED = { showHolidaysYn: 'Y', showAnniversariesYn: 'Y', showPeriodYn: 'N', defaultCycleLength: 30, historyCycleCount: 4, notificationTime: '21:00' };
const PINK_ON = { ...STORED, showPeriodYn: 'Y' };
const settle = () => new Promise((resolve) => { setImmediate(resolve); });

/*
 * 지어낸 서버. gets와 patches는 차례대로 쓸 답이고, 다 쓰면 바로 성공한다. PATCH는 서버처럼 보낸 칸만 바꾸고 그때의 설정 전체를 답한다.
 * 답: at 뒤에 서버가 처리하고, 거기서 ms 뒤에 답이 온다. fails 처리하지 않고 실패(status를 주면 그 상태), hangs 닿지 않고 답이 없음, loses 처리하고 답만 끊김.
 * sent에는 보낸 차례대로 'GET' 또는 PATCH 본문이 쌓인다
 */
function setup(t, { gets = [], patches = [], stored = STORED } = {}) {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const s = { stored, sent: [], signals: [], notices: [], screens: [], get screen() { return s.screens.at(-1); } };
  const answer = (answers, body, limitMs) => limited((signal) => new Promise((resolve, reject) => {
    const { at = 0, ms = 0, fails, status, hangs, loses } = answers.shift() ?? {};
    s.sent.push(body ?? 'GET');
    s.signals.push(signal);
    signal.addEventListener('abort', () => reject(signal.reason));
    if (hangs) return;
    setTimeout(() => {
      if (!fails && body) s.stored = { ...s.stored, ...body };
      const now = s.stored;
      setTimeout(() => {
        if (fails) reject(Object.assign(new Error('지어낸 실패'), { status }));
        else if (loses) reject(new TypeError('지어낸 끊김'));
        else resolve(readSettings(now));
      }, ms);
    }, at);
  }), limitMs);
  s.store = createSettingsStore({
    read: (limitMs) => answer(gets, undefined, limitMs),
    send: (edit) => answer(patches, settingsPayload(edit)),
    onChange: (settings) => s.screens.push(settings),
    onSaveFailed: (text) => s.notices.push(text),
  });
  s.pass = async (ms) => {
    await settle();
    for (let left = ms; left > 0; left -= 10) { t.mock.timers.tick(Math.min(left, 10)); await settle(); }
  };
  s.open = async () => {
    s.store.load();
    await s.pass(30);
    s.sent.length = 0;
    s.screens.length = 0;
  };
  return s;
}
const never = (s, cell, value) => assert.ok(s.screens.every((screen) => screen[cell] !== value), `${cell}가 ${value}로 보인 적이 없다`);

test('화면은 이 저장 길만 쓴다', () => {
  const source = (name) => readFileSync(new URL(name, import.meta.url), 'utf8');
  assert.doesNotMatch(source('./App.jsx'), /['"`]\/settings['"`]/);
  assert.match(source('./App.jsx'), /= usePlanSettings\(\{ api, accessToken, userId: myUserId, onSaveFailed: showToast \}\)/);
  for (const name of ['./usePlanSettings.js', './settingsLeave.js']) assert.doesNotMatch(source(name), /'PUT'|fetch\(/);
});

/* 바꾼 칸만, 기다리지 않고 */

test('다른 칸은 바꾼 칸만 담아 서로 기다리지 않고 바로 보낸다', async (t) => {
  const s = setup(t, { patches: [{ ms: 1000 }, { ms: 1000 }], stored: PINK_ON });
  await s.open();
  s.store.change({ showPeriod: false });
  s.store.change({ showHolidays: false });
  s.store.change({ notificationTime: '07:15' });
  await settle();
  assert.deepEqual(s.sent, [{ showPeriodYn: 'N' }, { showHolidaysYn: 'N' }, { notificationTime: '07:15' }]);
  assert.deepEqual([s.screen.showPeriod, s.screen.showHolidays, s.screen.notificationTime], [false, false, '07:15'], '답을 기다리지 않고 화면이 바뀐다');
  await s.pass(1100);
  assert.deepEqual(s.stored, { ...STORED, showPeriodYn: 'N', showHolidaysYn: 'N', notificationTime: '07:15' });
  assert.deepEqual(s.notices, []);
});

test('같은 칸을 잇달아 세 번 바꾸면 앞 저장이 끝난 뒤 마지막 값만 보낸다', async (t) => {
  const s = setup(t, { patches: [{ ms: 500 }] });
  await s.open();
  s.store.change({ notificationTime: '07:15' });
  await s.pass(100);
  s.store.change({ notificationTime: '08:30' });
  s.store.change({ showHolidays: false });
  await s.pass(100);
  s.store.change({ notificationTime: '10:45' });
  const from = s.screens.length - 1;
  await s.pass(100);
  assert.deepEqual(s.sent, [{ notificationTime: '07:15' }, { showHolidaysYn: 'N' }]);
  await s.pass(1000);
  assert.deepEqual(s.sent, [{ notificationTime: '07:15' }, { showHolidaysYn: 'N' }, { notificationTime: '10:45' }]);
  assert.equal(s.stored.notificationTime, '10:45');
  assert.ok(s.screens.slice(from).every((screen) => screen.notificationTime === '10:45'), '앞 저장의 답이 화면을 되돌리지 않는다');
  assert.deepEqual(s.notices, []);
});

test('틈 없이 세 번 바꾸면 마지막 값만 간다', async (t) => {
  const s = setup(t);
  await s.open();
  s.store.change({ showHolidays: false });
  s.store.change({ showHolidays: true });
  s.store.change({ showHolidays: false });
  await s.pass(100);
  assert.deepEqual(s.sent, [{ showHolidaysYn: 'N' }]);
  assert.deepEqual([s.stored.showHolidaysYn, s.screen.showHolidays, s.notices.length], ['N', false, 0]);
});

test('앞 저장이 실패해도 기다리던 같은 칸의 값을 보내고, 앞 실패는 알리지 않는다', async (t) => {
  for (const status of [400, 503]) {
    await t.test(`${status}`, async (st) => {
      const s = setup(st, { patches: [{ ms: 300, fails: true, status }, { ms: 300 }] });
      await s.open();
      s.store.change({ notificationTime: '07:15' });
      await s.pass(100);
      s.store.change({ notificationTime: '08:30' });
      const from = s.screens.length - 1;
      await s.pass(GIVE_UP_DELAY_MS + 1000);
      assert.deepEqual(s.sent, [{ notificationTime: '07:15' }, { notificationTime: '08:30' }]);
      assert.ok(s.screens.slice(from).every((screen) => screen.notificationTime === '08:30'));
      assert.deepEqual([s.stored.notificationTime, s.notices.length], ['08:30', 0]);
    });
  }
});

/* 답이 뒤바뀔 때 */

test('답이 뒤바뀌어 와도 다른 칸을 옛값으로 돌리지 않는다', async (t) => {
  const s = setup(t, { patches: [{ ms: 1000 }, { ms: 100 }], stored: PINK_ON });
  await s.open();
  s.store.change({ showPeriod: false });
  await s.pass(50);
  s.store.change({ showHolidays: false });
  const from = s.screens.length - 1;
  await s.pass(1500);
  assert.ok(s.screens.slice(from).every((screen) => !screen.showPeriod && !screen.showHolidays));
  assert.deepEqual([s.stored.showPeriodYn, s.stored.showHolidaysYn], ['N', 'N']);
});

test('읽는 동안 저장이 확인된 칸에는 읽은 답을 쓰지 않고, 나머지 칸에는 쓴다', async (t) => {
  const s = setup(t, { gets: [{ ms: 1000 }] });
  s.store.load();
  await s.pass(100);
  s.store.change({ showHolidays: false });
  await s.pass(100);
  assert.deepEqual([s.screen.showHolidays, s.screen.showPeriod], [false, null]);
  const from = s.screens.length - 1;
  await s.pass(1000);
  assert.ok(s.screens.slice(from).every((screen) => !screen.showHolidays));
  assert.deepEqual([s.screen.showPeriod, s.screen.defaultCycleLength, s.screen.notificationTime], [false, 30, '21:00']);
});

test('먼저 보낸 읽기의 답이 나중에 와도 뒤에 읽은 값을 덮지 않는다', async (t) => {
  const s = setup(t, { gets: [{ ms: 1000 }, {}], patches: [{ loses: true }] });
  s.store.load();
  await s.pass(100);
  s.store.change({ showHolidays: false });
  await s.pass(100);
  assert.deepEqual(s.sent, ['GET', { showHolidaysYn: 'N' }, 'GET']);
  await s.pass(1500);
  assert.deepEqual([s.screen.showHolidays, s.notices.length], [false, 0]);
});

/* 설정을 모를 때 */

test('설정을 모르는 채 저장해도 바꾼 칸만 가서 꺼 둔 Pink는 그대로이고, 켜진 것으로 보이지 않는다', async (t) => {
  const s = setup(t, { gets: [{ fails: true }] });
  s.store.load();
  await s.pass(30);
  s.store.change({ showHolidays: false });
  await s.pass(100);
  assert.deepEqual(s.sent, ['GET', { showHolidaysYn: 'N' }], '먼저 읽지 않는다');
  assert.deepEqual(s.stored, { ...STORED, showHolidaysYn: 'N' });
  assert.deepEqual([s.screen.showHolidays, s.screen.showPeriod], [false, null]);
  await s.pass(REREAD_DELAY_MS);
  assert.deepEqual([s.screen.showHolidays, s.screen.showPeriod, s.screen.defaultCycleLength], [false, false, 30]);
  never(s, 'showPeriod', true);
});

test('다시 읽기가 성공하면 값이 들어오고, 못 읽었다는 표시는 한 번도 나오지 않는다', async (t) => {
  const s = setup(t, { gets: [{ fails: true }], stored: PINK_ON });
  s.store.load();
  await s.pass(REREAD_DELAY_MS - 100);
  assert.deepEqual([s.sent.length, s.screen.showPeriod], [1, null]);
  await s.pass(300);
  assert.deepEqual([s.sent.length, s.screen.showPeriod], [2, true]);
  never(s, 'unread', true);
});

test('다시 읽기도 실패하면 그때 표시하고, 뒤에 저장이 되면 한 번 읽어 표시가 사라진다', async (t) => {
  const s = setup(t, { gets: [{ fails: true }, { ms: 500, fails: true }], stored: PINK_ON });
  s.store.load();
  await s.pass(REREAD_DELAY_MS + 300);
  assert.deepEqual([s.sent.length, s.screen.unread], [2, false], '다시 읽는 중에는 표시하지 않는다');
  await s.pass(500);
  assert.deepEqual([s.screen.unread, s.screen.showPeriod], [true, null]);
  await s.pass(REREAD_DELAY_MS * 3);
  assert.equal(s.sent.length, 2, '스스로 다시 읽는 것은 한 번뿐이다');

  s.store.change({ showHolidays: false });
  await s.pass(100);
  assert.deepEqual(s.sent.slice(2), [{ showHolidaysYn: 'N' }, 'GET']);
  assert.deepEqual([s.screen.unread, s.screen.showPeriod, s.screen.showHolidays, s.stored.showPeriodYn], [false, true, false, 'Y']);
});

test('화면을 떠나거나 새로 읽기 시작하면 앞 읽기의 다시 읽기는 하지 않는다', async (t) => {
  const s = setup(t, { gets: [{ fails: true }] });
  s.store.load();
  await s.pass(30);
  s.store.stop();
  await s.pass(REREAD_DELAY_MS * 2);
  assert.deepEqual([s.sent.length, s.screen.unread], [1, false]);
});

test('스위치와 까닭 글이 이어져 있다', () => {
  const app = readFileSync(new URL('./App.jsx', import.meta.url), 'utf8');
  assert.match(app, /aria-describedby=\{describedBy\}/);
  assert.match(app, /describedBy=\{settingsUnread \? unreadId : undefined\}/);
  assert.match(app, /<AlbumWarning id=\{unreadId\}>/);
});

/* 저장이 실패할 때 */

test('서버가 거절한 저장(4xx)은 다시 읽지 않고, 그 칸만 되돌리고 바로 알린다', async (t) => {
  const s = setup(t, { patches: [{ ms: 300, fails: true, status: 400 }] });
  await s.open();
  s.store.change({ showHolidays: false });
  s.store.change({ showAnniversaries: false });
  await s.pass(400);
  assert.deepEqual(s.sent, [{ showHolidaysYn: 'N' }, { showAnniversariesYn: 'N' }]);
  assert.deepEqual(s.notices, [SAVE_FAILED_MESSAGE]);
  assert.deepEqual([s.screen.showHolidays, s.screen.showAnniversaries, s.stored.showAnniversariesYn], [true, false, 'N']);
});

test('서버는 저장했는데 답만 잃으면 다시 읽어 새 값을 지키고 알리지 않는다', async (t) => {
  const s = setup(t, { patches: [{ ms: 300, loses: true }], stored: PINK_ON });
  await s.open();
  s.store.change({ showPeriod: false });
  await s.pass(1000);
  assert.deepEqual(s.sent, [{ showPeriodYn: 'N' }, 'GET']);
  assert.deepEqual([s.screen.showPeriod, s.notices.length], [false, 0]);
  never(s, 'showPeriod', true);
});

test('저장되지 않은 5xx는 다시 읽은 뒤 그 칸만 되돌리고 한 번 알린다', async (t) => {
  const s = setup(t, { gets: [{}, { ms: 500 }], patches: [{ fails: true, status: 503 }] });
  await s.open();
  s.store.change({ showHolidays: false });
  s.store.change({ showAnniversaries: false });
  await s.pass(300);
  assert.deepEqual([s.notices.length, s.screen.showHolidays], [0, false], '다시 읽는 동안에는 알리지 않는다');
  await s.pass(500);
  assert.deepEqual(s.notices, [SAVE_FAILED_MESSAGE]);
  assert.deepEqual([s.screen.showHolidays, s.screen.showAnniversaries, s.screen.showPeriod], [true, false, false]);
});

test('저장도 다시 읽기도 실패하면 잠시 뒤 그 칸만 되돌리고 알린다', async (t) => {
  const s = setup(t, { gets: [{}, { fails: true }], patches: [{ fails: true }] });
  await s.open();
  s.store.change({ showHolidays: false });
  s.store.change({ showAnniversaries: false });
  await s.pass(GIVE_UP_DELAY_MS - 100);
  assert.deepEqual([s.notices.length, s.screen.showHolidays], [0, false]);
  await s.pass(300);
  assert.deepEqual(s.notices, [SAVE_FAILED_MESSAGE]);
  assert.deepEqual([s.screen.showHolidays, s.screen.showAnniversaries], [true, false]);
});

test('실패를 확인하는 동안 같은 칸을 다시 바꾸면 바로 보내고, 앞 실패는 알리지도 덮지도 않는다', async (t) => {
  for (const get of [{ ms: 500 }, { ms: 500, fails: true }]) {
    await t.test(get.fails ? '다시 읽기도 실패' : '다시 읽기는 성공', async (st) => {
      const s = setup(st, { gets: [{}, get], patches: [{ fails: true }] });
      await s.open();
      s.store.change({ notificationTime: '07:15' });
      await s.pass(100);
      s.store.change({ notificationTime: '08:30' });
      const from = s.screens.length - 1;
      await s.pass(GIVE_UP_DELAY_MS + 1000);
      assert.deepEqual(s.sent, [{ notificationTime: '07:15' }, 'GET', { notificationTime: '08:30' }]);
      assert.ok(s.screens.slice(from).every((screen) => screen.notificationTime === '08:30'));
      assert.deepEqual([s.stored.notificationTime, s.notices.length], ['08:30', 0]);
      s.store.leave();
      assert.equal(s.sent.length, 3, '끝난 앞값을 떠날 때 보내지 않는다');
    });
  }
});

test('답이 없는 저장은 끊고 다시 읽어 되돌린다. 다른 칸은 그동안 저장된다', async (t) => {
  const s = setup(t, { patches: [{ hangs: true }] });
  await s.open();
  s.store.change({ showHolidays: false });
  s.store.change({ showAnniversaries: false });
  await s.pass(100);
  assert.equal(s.stored.showAnniversariesYn, 'N');
  await s.pass(REQUEST_LIMIT_MS + 100);
  assert.deepEqual(s.sent.at(-1), 'GET');
  assert.deepEqual([s.notices.length, s.screen.showHolidays, s.screen.showAnniversaries], [1, true, false]);
  assert.deepEqual(s.signals.map((signal) => signal.aborted), [false, true, false, false], '끝난 요청의 시계는 지운다');
});

test('저장이 실패한 뒤의 다시 읽기는 5초에 끊고, 화면을 열 때의 읽기는 20초를 기다린다', async (t) => {
  const s = setup(t, { gets: [{ hangs: true }, {}, { hangs: true }], patches: [{ fails: true, status: 503 }] });
  s.store.load();
  await s.pass(REQUEST_LIMIT_MS - 100);
  assert.equal(s.signals[0].aborted, false);
  await s.pass(REREAD_DELAY_MS + 200);
  assert.deepEqual([s.signals[0].aborted, s.screen.known], [true, true]);
  s.store.change({ showHolidays: false });
  await s.pass(REREAD_LIMIT_MS - 100);
  assert.deepEqual([s.sent.at(-1), s.signals.at(-1).aborted], ['GET', false]);
  await s.pass(200);
  assert.equal(s.signals.at(-1).aborted, true);
  await s.pass(GIVE_UP_DELAY_MS);
  assert.deepEqual([s.notices.length, s.screen.showHolidays], [1, true]);
});

test('같은 칸의 앞 저장이 됐는지 모르게 실패했으면, 뒤의 저장이 거절돼도 다시 읽어 서버 값에 맞춘다', async (t) => {
  const s = setup(t, { patches: [{ ms: 300, loses: true }, { fails: true, status: 400 }] });
  await s.open();
  s.store.change({ notificationTime: '07:15' });
  await s.pass(100);
  s.store.change({ notificationTime: '08:30' });
  await s.pass(500);
  assert.deepEqual(s.sent, [{ notificationTime: '07:15' }, { notificationTime: '08:30' }, 'GET']);
  assert.deepEqual([s.screen.notificationTime, s.stored.notificationTime, s.notices.length], ['07:15', '07:15', 1]);

  s.store.change({ showHolidays: false });
  await s.pass(100);
  s.sent.length = 0;
  await s.pass(100);
  assert.deepEqual(s.sent, [], '맞춘 뒤에는 더 읽지 않는다');
});

test('앞 저장의 다시 읽기까지 실패했으면, 한참 뒤 같은 칸의 저장이 거절돼도 다시 읽는다. 다른 칸이나 다시 저장된 칸이면 읽지 않는다', async (t) => {
  const refused = { fails: true, status: 400 };
  const s = setup(t, { gets: [{}, { fails: true }], patches: [{ loses: true }, refused, refused, {}, refused] });
  await s.open();
  s.store.change({ notificationTime: '07:15' });
  await s.pass(GIVE_UP_DELAY_MS + 100);
  assert.equal(s.screen.notificationTime, '21:00');
  s.sent.length = 0;
  s.store.change({ showHolidays: false });
  await s.pass(50);
  assert.deepEqual(s.sent, [{ showHolidaysYn: 'N' }]);
  s.store.change({ notificationTime: '08:30' });
  await s.pass(50);
  assert.deepEqual(s.sent.slice(1), [{ notificationTime: '08:30' }, 'GET']);
  assert.equal(s.screen.notificationTime, '07:15');
  s.store.change({ notificationTime: '10:45' });
  await s.pass(50);
  s.store.change({ notificationTime: '11:00' });
  await s.pass(50);
  assert.deepEqual(s.sent.slice(3), [{ notificationTime: '10:45' }, { notificationTime: '11:00' }]);
  assert.equal(s.screen.notificationTime, '10:45');
});

test('저장된 값을 읽기 전에는 known이 거짓이고, 다른 칸이 저장돼도 읽은 것으로 치지 않는다', async (t) => {
  const s = setup(t, { gets: [{ ms: 500 }] });
  s.store.load();
  await s.pass(50);
  s.store.change({ showHolidays: false });
  await s.pass(100);
  assert.deepEqual([s.screen.showHolidays, s.screen.known], [false, false]);
  await s.pass(500);
  assert.deepEqual([s.screen.known, s.screen.defaultCycleLength], [true, 30]);
});

/* Pink 기록 창의 계산 방식 */

test('Pink 계산 방식은 두 칸을 한 번에 보내고, 저장이 끝난 뒤에 화면이 바뀐다', async (t) => {
  const s = setup(t, { patches: [{ ms: 300 }] });
  await s.open();
  const saving = s.store.save({ defaultCycleLength: null, historyCycleCount: 6 });
  await s.pass(100);
  assert.deepEqual(s.sent, [{ defaultCycleLength: null, historyCycleCount: 6 }]);
  assert.equal(s.screen.defaultCycleLength, 30);
  await s.pass(300);
  await saving;
  assert.deepEqual([s.screen.defaultCycleLength, s.screen.historyCycleCount], [null, 6]);
});

test('Pink 계산 방식의 실패는 부른 쪽이 받고, 답만 잃은 것이면 성공이다', async (t) => {
  const s = setup(t, { patches: [{ fails: true, status: 400 }, { loses: true }] });
  await s.open();
  const rejected = assert.rejects(s.store.save({ defaultCycleLength: 28, historyCycleCount: 6 }), /지어낸 실패/);
  await s.pass(50);
  await rejected;
  assert.deepEqual([s.screen.defaultCycleLength, s.notices.length], [30, 0]);
  const saving = s.store.save({ defaultCycleLength: 28, historyCycleCount: null });
  await s.pass(100);
  await saving;
  assert.deepEqual([s.screen.defaultCycleLength, s.screen.historyCycleCount], [28, null]);
});

/* 화면을 떠날 때 */

test('떠나면 확인되지 않은 칸의 마지막 값만 모아 바로 한 번 보내고, 가던 요청은 끊지 않는다', async (t) => {
  const s = setup(t, { patches: [{}, { ms: 1000 }, { ms: 1000 }], stored: PINK_ON });
  await s.open();
  s.store.change({ showAnniversaries: false });
  await s.pass(50);
  s.store.change({ showPeriod: false });
  s.store.change({ notificationTime: '07:15' });
  await s.pass(50);
  s.store.change({ notificationTime: '08:30' });
  await s.pass(50);
  assert.equal(s.sent.length, 3);
  s.store.leave();
  assert.deepEqual(s.sent.slice(3), [{ showPeriodYn: 'N', notificationTime: '08:30' }], 'pagehide가 끝나기 전에 나가야 하고, 확인된 칸은 빠진다');
  assert.ok(s.signals.every((signal) => !signal.aborted));
  await s.pass(2000);
  assert.deepEqual(s.stored, { ...STORED, showAnniversariesYn: 'N', showPeriodYn: 'N', notificationTime: '08:30' });
  assert.deepEqual(s.notices, []);
});

/* 토큰이 바뀔 때 거듭 보낸 저장이 늦게 닿을 때 */

test('거듭 보낸 저장이 늦게 닿아도 같은 칸의 다음 값을 덮지 않고, 다른 칸은 기다리지 않는다', async (t) => {
  const s = setup(t, { patches: [{ at: 100 }, { at: 1000 }] });
  await s.open();
  s.store.change({ showHolidays: false });
  await s.pass(20);
  s.store.leave();
  await s.pass(150);
  s.store.change({ showHolidays: true });
  s.store.change({ showAnniversaries: false });
  await s.pass(200);
  assert.deepEqual(s.sent, [{ showHolidaysYn: 'N' }, { showHolidaysYn: 'N' }, { showAnniversariesYn: 'N' }]);
  assert.equal(s.screen.showHolidays, true, '화면은 기다리지 않는다');
  await s.pass(1500);
  assert.deepEqual(s.sent.slice(3), [{ showHolidaysYn: 'Y' }]);
  assert.deepEqual([s.stored.showHolidaysYn, s.stored.showAnniversariesYn, s.screen.showHolidays, s.notices.length], ['Y', 'N', true, 0]);
});

test('기다리는 사이 또 거듭 보내도 모두 끝난 뒤에 마지막 값만 보내고, 떠나면 기다리지 않고 바로 보낸다', async (t) => {
  const s = setup(t, { patches: [{}, { at: 500 }, { at: 1000 }] });
  await s.open();
  s.store.change({ showHolidays: false });
  s.store.change({ notificationTime: '07:15' });
  await settle();
  s.sent.length = 0;
  s.store.leave();
  assert.deepEqual(s.sent, [{ showHolidaysYn: 'N', notificationTime: '07:15' }]);
  await s.pass(20);
  s.store.change({ showHolidays: true });
  await s.pass(20);
  s.store.leave();
  assert.deepEqual(s.sent.slice(1), [{ showHolidaysYn: 'Y', notificationTime: '07:15' }], '기다리던 값도 떠날 때 바로 나간다');
  s.store.change({ showHolidays: false });
  await s.pass(900);
  assert.equal(s.sent.length, 2);
  await s.pass(500);
  assert.deepEqual(s.sent.slice(2), [{ showHolidaysYn: 'N' }]);
  assert.equal(s.stored.showHolidaysYn, 'N');
});

test('거듭 보낸 저장이 실패하거나 답이 없어도 다음 값은 결국 나간다', async (t) => {
  for (const [resend, ms] of [[{ fails: true, status: 503 }, 50], [{ hangs: true }, REQUEST_LIMIT_MS + 50]]) {
    await t.test(resend.hangs ? '답이 없음' : '실패', async (st) => {
      const s = setup(st, { patches: [{ at: 20 }, resend] });
      await s.open();
      s.store.change({ showHolidays: false });
      await s.pass(10);
      s.store.leave();
      await s.pass(30);
      s.store.change({ showHolidays: true });
      await s.pass(ms);
      assert.deepEqual([s.stored.showHolidaysYn, s.sent.length, s.notices.length], ['Y', 3, 0]);
    });
  }
});

test('저장과 다시 읽기가 모두 실패한 뒤 떠나도(WebKit의 차례) 그 칸까지 함께 보낸다', async (t) => {
  const s = setup(t, { gets: [{}, { fails: true }, { fails: true }], patches: [{ fails: true }, { fails: true }], stored: PINK_ON });
  await s.open();
  s.store.change({ showHolidays: false });
  s.store.change({ showPeriod: false });
  await s.pass(50);
  assert.deepEqual(s.sent, [{ showHolidaysYn: 'N' }, { showPeriodYn: 'N' }, 'GET', 'GET']);
  s.store.leave();
  await s.pass(50);
  assert.deepEqual(s.sent.slice(4), [{ showHolidaysYn: 'N', showPeriodYn: 'N' }]);
  assert.deepEqual([s.stored.showHolidaysYn, s.stored.showPeriodYn], ['N', 'N']);
});

test('되돌리고 알린 바꿈은 한참 뒤에 떠날 때 보내지 않는다', async (t) => {
  const s = setup(t, { gets: [{}, { fails: true }], patches: [{ fails: true }] });
  await s.open();
  s.store.change({ showHolidays: false });
  await s.pass(GIVE_UP_DELAY_MS + 200);
  assert.equal(s.notices.length, 1);
  s.store.leave();
  assert.deepEqual(s.sent, [{ showHolidaysYn: 'N' }, 'GET']);
});

test('설정을 모르는 채 떠나도 바꾼 칸만 보내 꺼 둔 Pink는 그대로다', async (t) => {
  const s = setup(t, { gets: [{ hangs: true }], patches: [{ hangs: true }] });
  s.store.load();
  await s.pass(20);
  s.store.change({ showHolidays: false });
  await s.pass(20);
  s.store.leave();
  await s.pass(50);
  assert.deepEqual(s.sent.at(-1), { showHolidaysYn: 'N' });
  assert.deepEqual(s.stored, { ...STORED, showHolidaysYn: 'N' });
});

test('남은 것이 없이 떠나면 보내지 않는다', async (t) => {
  const s = setup(t);
  s.store.leave();
  await s.open();
  s.store.leave();
  s.store.change({ showHolidays: false });
  await s.pass(100);
  s.store.leave();
  assert.deepEqual(s.sent, [{ showHolidaysYn: 'N' }]);
});

test('떠났다가 화면이 그대로 돌아오면 다시 읽고, 화면과 저장값이 맞는다', async (t) => {
  const s = setup(t, { patches: [{ ms: 1000, loses: true }], stored: PINK_ON });
  await s.open();
  s.store.change({ showPeriod: false });
  await s.pass(20);
  s.store.leave();
  s.store.load();
  await s.pass(2000);
  assert.deepEqual([s.screen.showPeriod, s.stored.showPeriodYn, s.notices.length], [false, 'N', 0]);
  s.store.change({ notificationTime: '07:15' });
  await s.pass(100);
  assert.deepEqual(s.stored, { ...STORED, notificationTime: '07:15' });
  never(s, 'showPeriod', true);
});
