/*
 * 옵션 패널의 스위치와 Pink 기록 창이 설정 저장에 이어져 있는지. 화면은 testing/planApp.js가 돌린다.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { elementsIn, textOf } from '../../myworld-ui-common/src/testing/mountHooks.js';
import { FOCUSABLE, initialFocusIndex } from '../../myworld-ui-common/src/modalFocus.js';
import { GIVE_UP_DELAY_MS, REREAD_DELAY_MS } from './settingsStore.js';
import { DOWN, HANGS, LOST, OK, STORED, openApp, reply } from './testing/planApp.js';

const HISTORY = '기본 6주기';
const FIXED = '예: 30';

test('스위치와 알림 시각은 저마다 제 칸만 보낸다', async (t) => {
  const page = await openApp(t);
  const toggled = { target: { checked: false } };
  for (const [name, event, body] of [
    ['onToggleShowHolidays', toggled, { showHolidaysYn: 'N' }],
    ['onToggleShowAnniversaries', toggled, { showAnniversariesYn: 'N' }],
    ['onToggleShowPeriod', toggled, { showPeriodYn: 'N' }],
    ['onChangeNotificationTime', { target: { value: '07:15' } }, { notificationTime: '07:15' }],
  ]) {
    page.saves.length = 0;
    page.options()[name](event);
    await page.settle();
    assert.deepEqual(page.saves, [body], name);
  }
  const { showHolidays, showAnniversaries, showPeriod, notificationTime } = page.options();
  assert.deepEqual([showHolidays, showAnniversaries, showPeriod, notificationTime], [false, false, false, '07:15']);
});

test('설정을 읽지 못한 채 창을 열면 주기 칸과 저장이 꺼지고 까닭이 보이며, 날짜 기록은 된다', async (t) => {
  const page = await openApp(t, { reads: [DOWN] });
  await page.openDialog();
  const inside = () => elementsIn(page.cells());
  assert.deepEqual(page.isOff(), [true, true, true, true]);
  assert.match(page.text(), /설정을 불러오는 중이에요/);
  await page.pass(REREAD_DELAY_MS + 100);
  assert.deepEqual(page.isOff(), [true, true, true, true]);
  assert.match(page.text(), /설정을 불러오지 못해 지금은 바꿀 수 없어요\. 새로고침해 주세요\./);
  assert.doesNotMatch(page.text(), /불러오는 중/);
  assert.deepEqual(['평균으로 계산', '고정값 사용', '저장'].filter((text) => !inside().some((element) => element.type === 'button' && textOf(element) === text)), [], '끄는 묶음 안에 있다');
  assert.ok(inside().some((element) => element.props?.placeholder === HISTORY));
  assert.ok(inside().every((element) => !element.props?.['aria-current']), '모르는 방식을 고른 것으로 보이지 않는다');

  assert.ok(!inside().some((element) => textOf(element) === '기록 추가'));
  await page.press('기록 추가');
  assert.deepEqual([page.records, page.saves.length], [1, 0]);
});

test('읽히면 저장된 값이 채워지고 켜진다', async (t) => {
  const page = await openApp(t, { reads: [DOWN, OK] });
  await page.openDialog();
  await page.pass(REREAD_DELAY_MS + 100);
  assert.deepEqual(page.isOff(), [false, false, false, false, false]);
  assert.deepEqual([page.field(HISTORY).value, page.field(FIXED).value], ['4', '30']);
  assert.doesNotMatch(page.text(), /불러오/);
});

test('저장은 창에 보인 값과 달라진 칸만 보내고, 달라진 것이 없으면 보내지 않는다', async (t) => {
  const page = await openApp(t);
  await page.openDialog();
  await page.press('저장');
  assert.deepEqual([page.saves, page.asked], [[], 1]);
  assert.match(page.text(), /바뀐 것이 없어요/);
  assert.equal(page.busy(), false);
  await page.type(HISTORY, '6');
  await page.press('저장');
  await page.type(FIXED, '28');
  await page.press('저장');
  assert.deepEqual(page.saves, [{ historyCycleCount: 6 }, { defaultCycleLength: 28 }]);
  assert.doesNotMatch(page.text(), /바뀐 것이 없어요/);
  await page.press('평균으로 계산');
  await page.type(HISTORY, '');
  await page.press('저장');
  assert.deepEqual(page.saves.slice(2), [{ defaultCycleLength: null, historyCycleCount: null }]);
});

test('저장에 성공하면 알리고, "바뀐 것이 없어요."와 함께 칸이나 방식을 바꾸면 지운다. 범위를 벗어난 값은 까닭을 보인다', async (t) => {
  const page = await openApp(t);
  await page.openDialog();
  for (const change of [() => page.type(HISTORY, '6'), () => page.type(FIXED, '28'), () => page.press('평균으로 계산'), () => page.press('고정값 사용')]) {
    await page.press('저장');
    assert.match(page.text(), /저장했어요\.|바뀐 것이 없어요\./);
    await change();
    assert.doesNotMatch(page.text(), /저장했어요|바뀐 것이/);
  }
  await page.type(FIXED, '27');
  await page.press('저장');
  assert.match(page.text(), /저장했어요\.$/m);
  await page.type(HISTORY, '99');
  await page.press('저장');
  assert.match(page.text(), /2~24개 사이로 입력해 주세요\./);
  await page.type(HISTORY, '6');
  await page.type(FIXED, '99');
  await page.press('저장');
  assert.match(page.text(), /15~60일 사이로 입력해 주세요\./);
});

test('저장 실패는 창 안에 보인다. 서버의 글은 그대로, 연결이 끊긴 것은 공통 글로 보인다', async (t) => {
  let answer = () => reply(400, { detail: '지어낸 까닭' });
  const page = await openApp(t, { save: () => answer(), record: LOST });
  await page.openDialog();
  await page.type(HISTORY, '6');
  await page.press('저장');
  assert.match(page.text(), /지어낸 까닭/);
  assert.equal(page.busy(), false);
  answer = LOST;
  await page.press('저장');
  assert.match(page.text(), /서버에 연결할 수 없습니다\./);
  assert.doesNotMatch(page.text(), /지어낸/);
  assert.equal(page.field(HISTORY).value, '6', '적은 값은 남는다');
});

test('알림 시각 칸을 지우면 서버가 정한 09:00이 저장된 뒤 칸에 보인다', async (t) => {
  let done;
  const page = await openApp(t, { save: () => new Promise((resolve) => { done = () => resolve(reply(200, { data: { ...STORED, notificationTime: '09:00:00' } })); }) });
  page.options().onChangeNotificationTime({ target: { value: '' } });
  await page.settle();
  assert.deepEqual([page.saves, page.options().notificationTime], [[{ notificationTime: '' }], '']);
  done();
  await page.settle();
  assert.equal(page.options().notificationTime, '09:00');
});

test('예정일이 답이 없으면 5초 뒤 창을 닫을 수 있고 저장 오류로 보이지 않는다. 늦게 오면 다시 누르라는 글이 바뀐다', async (t) => {
  let days = () => reply(200, { data: [] });
  const page = await openApp(t, { days: (options) => days(options) });
  await page.openDialog();
  let arrive;
  days = () => new Promise((resolve) => { arrive = () => resolve(reply(200, { data: [] })); });
  await page.type(HISTORY, '6');
  await page.press('저장');
  await page.pass(4500);
  assert.equal(page.busy(), true);
  await page.pass(1000);
  assert.equal(page.busy(), false);
  assert.match(page.text(), /저장했어요\. 예정일은 아직/);
  assert.ok(!elementsIn(page.dialog.result).some((element) => element.type?.name === 'AlbumWarning'));
  arrive();
  await page.settle();
  assert.match(page.text(), /저장했어요\.$/m);
  assert.doesNotMatch(page.text(), /예정일은 아직/);
});

test('저장이 실패하고 다시 읽기에 답이 없어도 7초 안에 창을 닫을 수 있다', async (t) => {
  const page = await openApp(t, { reads: [OK, HANGS], save: DOWN });
  await page.openDialog();
  await page.type(HISTORY, '6');
  await page.press('저장');
  assert.equal(page.busy(), true);
  const saving = page.controls().at(-1).props;
  assert.deepEqual([saving.disabled, saving['aria-disabled']], [false, true], '포커스를 잃지 않는다');
  await page.press('저장 중...');
  assert.equal(page.saves.length, 1, '저장하는 동안에는 다시 보내지 않는다');
  await page.pass(5000 - 200);
  assert.equal(page.busy(), true);
  await page.pass(GIVE_UP_DELAY_MS + 1000);
  assert.equal(page.busy(), false);
});

/* Dialog가 첫 포커스를 고르는 규칙 그대로, 속성만으로 고른다. DOM에서는 장면 period-cells-off, period-cells-on이 본다 */
test('주기 칸이 꺼진 채 창을 열면 첫 포커스는 켜져 있는 종류 칸이 받는다', async (t) => {
  assert.match(FOCUSABLE, /input:not\(\[disabled\]\)/);
  const page = await openApp(t, { reads: [HANGS] });
  await page.openDialog();
  const enabled = elementsIn(page.dialog.result).filter((element) => ['button', 'input', 'select'].includes(element.type) && !element.props.disabled);
  assert.equal(enabled[initialFocusIndex(enabled.map((element) => ({ tagName: element.type.toUpperCase(), type: element.props.type })))].type, 'select');
});

test('저장은 됐는데 예정일을 받지 못하면, 저장을 다시 누를 때 설정은 보내지 않고 예정일만 다시 받는다', async (t) => {
  let days = () => reply(200, { data: [] });
  const page = await openApp(t, { days: () => days() });
  await page.openDialog();
  days = DOWN;
  await page.type(HISTORY, '6');
  await page.press('저장');
  assert.deepEqual([page.saves.length, page.asked], [1, 2]);
  assert.match(page.text(), /저장했어요\. 예정일은 아직/);
  await page.press('저장');
  assert.deepEqual([page.saves.length, page.asked], [1, 3]);
  assert.match(page.text(), /저장했어요\. 예정일은 아직/);
  await page.openDialog();
  days = () => reply(200, { data: [] });
  await page.press('저장');
  assert.deepEqual([page.saves.length, page.asked], [1, 4], '창을 다시 열어도 기억한다');
  assert.doesNotMatch(page.text(), /예정일은 아직|바뀐 것이/);
  await page.press('저장');
  assert.deepEqual([page.saves.length, page.asked], [1, 4]);
  assert.match(page.text(), /바뀐 것이 없어요/);
});
