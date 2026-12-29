/*
 * 일정 창과 캘린더 설정 창에서 적던 것이 말없이 사라지지 않는지. 화면은 testing/planApp.js가 돌린다.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { DOWN, LOST, openApp, reply } from './testing/planApp.js';

const FAKE_CALENDAR = { id: 'fake-a', calendarName: '지어낸 캘린더', color: '#3172E0', myRole: 'MEMBER' };
const FAKE_EVENT = {
  id: 'fake-1', calendarId: 'fake-a', title: '지어낸 일정', memo: null, color: null, allDayYn: 'N', assignees: [],
  startDt: '2026-12-28T09:00:00', endDt: '2026-12-28T10:00:00',
};
const UNSURE = '저장됐는지 알 수 없어요. 달력에서 확인해 주세요.';
const LEFT_UNSURE = '저장됐는지 확인하지 못했어요. 닫으면 적은 내용은 이 화면에서 사라져요.';

/* 캘린더 하나가 있는 화면. save는 새 일정 저장의 답, remove는 지우기의 답, rename은 별명 저장의 답이다 */
async function openCalendar(t, { stored = [], save, remove, rename = () => reply(200, { data: null }) } = {}) {
  const sent = [];
  let nickname = '지어낸 별명';
  const page = await openApp(t, {
    on: ({ method, path, body }) => {
      if (method !== 'GET') sent.push(`${method} ${path}`);
      if (path.startsWith('/events?')) { sent.push('읽기'); return reply(200, { data: [...stored] }); }
      if (path === '/events' && method === 'POST') return save();
      if (path === '/events/fake-1' && method === 'DELETE') return remove();
      if (path === '/calendars') return reply(200, { data: [FAKE_CALENDAR] });
      if (path === '/calendars/fake-a/nickname') {
        const answer = rename();
        nickname = body.nickname;
        return answer;
      }
      if (path === '/calendars/fake-a') return reply(200, { data: { ...FAKE_CALENDAR, inviteCode: '', members: [{ userId: 'me', nickname, memberRole: 'MEMBER' }] } });
      return undefined;
    },
  });
  page.sent = sent;
  return page;
}
const windowOf = (view) => view.find((element) => element.type?.name === 'PlanModal').props;
const askOf = (view) => view.find((element) => element.type?.name === 'DiscardDraftDialog')?.props;
const titleOf = (view) => view.find((element) => element.props.autoFocus && element.props.className === 'form-input').props;

async function openNew(page) {
  page.openNew();
  await page.settle();
  return page.mount('EventModal');
}
async function openPage(t, options) {
  const page = await openCalendar(t, options);
  /* 달력의 날짜를 누르면 새 일정, 일정을 누르면 고치기 */
  page.openNew = () => page.shown('CalendarGrid').onDayClick(new Date(2026, 11, 28));
  page.openEvent = () => page.shown('CalendarGrid').onEventClick(FAKE_EVENT, '2026-12-28');
  return page;
}
async function type(page, view, value) {
  titleOf(view).onChange({ target: { value } });
  await page.settle();
}

for (const [name, answer, isStored] of [
  ['저장된 뒤의 502', () => reply(502, {}), true],
  ['저장되지 않은 502', () => reply(502, {}), false],
  ['끊김', LOST, true],
]) {
  test(`일정 저장이 ${name}이면 알 수 없다고 하고 달력을 다시 읽으며, 저절로 다시 보내지 않는다`, async (t) => {
    const stored = [];
    const page = await openPage(t, { stored, save: () => { if (isStored) stored.push(FAKE_EVENT); return answer(); } });
    const view = await openNew(page);
    await type(page, view, '지어낸 새 일정');
    page.sent.length = 0;
    await view.press('저장');
    await page.pass(3000);
    assert.deepEqual(page.sent, ['POST /events', '읽기']);
    assert.match(view.text(), new RegExp(UNSURE));
    assert.equal(Object.values(page.shown('CalendarGrid').eventsByDay).flat().length, isStored ? 1 : 0, '저장된 일정은 달력에 보인다');
    assert.equal(windowOf(view).busy, false);
    assert.equal(windowOf(view).onClose(), false);
    await page.settle();
    assert.equal(askOf(view).unsure, true);
    askOf(view).onDiscard();
    await page.settle();
    assert.equal(page.shown('EventModal'), undefined);
  });
}

test('거절된 저장(400)은 서버의 글을 보이고 다시 읽지 않는다. 앞 저장을 모르면 뒤에 거절돼도 묻는 창은 모른다고 한다', async (t) => {
  let save = () => reply(400, { detail: '지어낸 까닭' });
  const page = await openPage(t, { save: () => save() });
  const view = await openNew(page);
  await type(page, view, '지어낸 새 일정');
  page.sent.length = 0;
  await view.press('저장');
  assert.deepEqual(page.sent, ['POST /events']);
  assert.match(view.text(), /지어낸 까닭/);
  windowOf(view).onClose();
  await page.settle();
  assert.equal(askOf(view).unsure, false);
  save = DOWN;
  await view.press('저장');
  save = () => reply(400, { detail: '지어낸 까닭' });
  await view.press('저장');
  assert.match(view.text(), /지어낸 까닭/);
  assert.equal(askOf(view).unsure, true);
});

test('묻는 창의 설명은 저장됐는지 모를 때 달라진다', async () => {
  const { readFileSync } = await import('node:fs');
  const text = readFileSync(new URL('./DiscardDraftDialog.jsx', import.meta.url), 'utf8');
  assert.match(text, /title="적던 내용을 버릴까요\?"/);
  assert.ok(text.includes(`unsure ? '${LEFT_UNSURE}' : '저장하지 않은 내용은 사라져요.'`));
});

test('일정을 지우는 답은 그 일정의 창만 닫고, 그사이 연 새 일정과 적던 것은 둔다', async (t) => {
  let done;
  const page = await openPage(t, { remove: () => new Promise((resolve) => { done = () => resolve(reply(204, null)); }) });
  page.openEvent();
  await page.settle();
  const old = await page.mount('EventModal');
  await old.press('삭제');
  windowOf(old).onClose();
  await page.settle();
  assert.equal(page.shown('EventModal'), undefined);
  const view = await openNew(page);
  await type(page, view, '지어낸 적던 일정');
  done();
  await page.settle();
  assert.equal(page.shown('EventModal').mode, 'create');
  assert.equal(titleOf(view).value, '지어낸 적던 일정');
});

for (const [name, reopen] of [['그대로 둔', false], ['닫았다 다시 연', true]]) {
  test(`지운 일정의 창은 ${name} 것도 닫힌다`, async (t) => {
    let done;
    const page = await openPage(t, { remove: () => new Promise((resolve) => { done = () => resolve(reply(204, null)); }) });
    page.openEvent();
    await page.settle();
    const view = await page.mount('EventModal');
    await view.press('삭제');
    if (reopen) {
      windowOf(view).onClose();
      await page.settle();
      page.openEvent();
      await page.settle();
    }
    assert.equal(page.shown('EventModal').mode, 'edit');
    done();
    await page.settle();
    assert.equal(page.shown('EventModal'), undefined);
  });
}

test('등록하지 않은 댓글도 적은 것이라 닫기 전에 묻는다', async (t) => {
  const page = await openPage(t);
  page.openEvent();
  await page.settle();
  const view = await page.mount('EventModal');
  view.find((element) => element.props.placeholder === '댓글 남기기').props.onChange({ target: { value: '지어낸 댓글' } });
  await page.settle();
  assert.equal(windowOf(view).onClose(), false);
  await page.settle();
  assert.ok(askOf(view));
  assert.ok(page.shown('EventModal'), '일정 창은 남는다');
});

test('일정 창이 떠 있는 동안 꾹 누른 Escape는 첫 번만 창에 닿는다', async (t) => {
  const page = await openPage(t);
  await openNew(page);
  const press = (repeat) => {
    const event = Object.assign(new Event('keydown', { cancelable: true }), { key: 'Escape', repeat });
    page.firstWindow.dispatchEvent(event);
    return event.defaultPrevented;
  };
  assert.deepEqual([press(false), press(true), press(true)], [false, true, true]);
});

const NICKNAME = (view) => view.find((element) => element.props.placeholder === 'me').props;
const RENAME = 'PUT /calendars/fake-a/nickname';
async function openSettings(t, options) {
  const page = await openPage(t, options);
  page.options().onSelectSettings('fake-a');
  await page.settle();
  const view = await page.mount('CalendarSettingsModal');
  page.sent.length = 0;
  return { page, view };
}
/* ✕와 바탕 누름은 칸의 blur가 먼저 온다. 뒤로 가기와 Escape는 blur 없이 닫힌다(PlanModal의 onClose 하나로 온다) */
const CLOSE_WAYS = {
  '✕': (view) => { NICKNAME(view).onBlur(); windowOf(view).onClose(); },
  '바탕 누름': (view) => { NICKNAME(view).onBlur(); windowOf(view).onClose(); },
  Escape: (view) => windowOf(view).onClose(),
  '뒤로 가기': (view) => (windowOf(view).onBack ?? windowOf(view).onClose)(),
};
for (const [name, close] of Object.entries(CLOSE_WAYS)) {
  test(`별명을 적고 ${name}(으)로 닫으면 한 번 저장하고, 바뀐 것이 없으면 보내지 않는다`, async (t) => {
    const { page, view } = await openSettings(t);
    NICKNAME(view).onChange({ target: { value: ' 지어낸 새 별명 ' } });
    await page.settle();
    close(view);
    await page.settle();
    assert.equal(page.shown('CalendarSettingsModal'), undefined);
    assert.equal(page.sent.filter((line) => line === RENAME).length, 1);

    page.options().onSelectSettings('fake-a');
    await page.settle();
    const again = await page.mount('CalendarSettingsModal');
    page.sent.length = 0;
    NICKNAME(again).onChange({ target: { value: '지어낸 새 별명 ' } });
    await page.settle();
    close(again);
    await page.settle();
    assert.deepEqual(page.sent, []);
  });
}

test('별명 저장이 실패하면 다음에 닫을 때 다시 보낸다', async (t) => {
  const { page, view } = await openSettings(t, { rename: () => reply(400, {}) });
  NICKNAME(view).onChange({ target: { value: '지어낸 새 별명' } });
  await page.settle();
  NICKNAME(view).onBlur();
  await page.settle();
  windowOf(view).onClose();
  await page.settle();
  assert.deepEqual(page.sent, [RENAME, RENAME]);
});

test('별명을 적고 "닫기" 단추로 닫으면 칸을 떠난 적이 없어도 한 번 저장한다', async (t) => {
  const { page, view } = await openSettings(t);
  NICKNAME(view).onChange({ target: { value: '지어낸 새 별명' } });
  await page.settle();
  await view.press('닫기');
  assert.equal(page.shown('CalendarSettingsModal'), undefined);
  assert.equal(page.sent.filter((line) => line === RENAME).length, 1);
  assert.deepEqual(page.toasts, []);
});

for (const [name, rename] of [['거절(400)', () => reply(400, {})], ['끊김', LOST]]) {
  test(`닫으며 보낸 별명 저장이 ${name}이면 창이 없어도 알린다`, async (t) => {
    const { page, view } = await openSettings(t, { rename });
    NICKNAME(view).onChange({ target: { value: '지어낸 새 별명' } });
    await page.settle();
    windowOf(view).onClose();
    await page.settle();
    assert.equal(page.shown('CalendarSettingsModal'), undefined);
    assert.deepEqual(page.toasts, ['별명을 저장하지 못했어요. 잠시 뒤 다시 시도해 주세요.']);
  });
}

test('닫은 캘린더의 늦은 정보는 그 뒤에 연 다른 캘린더의 설정 창에 뜨지 않는다', async (t) => {
  const calendars = [FAKE_CALENDAR, { ...FAKE_CALENDAR, id: 'fake-b', calendarName: '지어낸 둘째 캘린더' }];
  const answers = {};
  const page = await openApp(t, {
    on: ({ path }) => {
      if (path === '/calendars') return reply(200, { data: calendars });
      const calendar = calendars.find((c) => path === `/calendars/${c.id}`);
      return calendar && new Promise((resolve) => { answers[calendar.id] = () => resolve(reply(200, { data: { ...calendar, inviteCode: '', members: [] } })); });
    },
  });
  const opened = () => page.shown('CalendarSettingsModal')?.calendar.id;
  page.options().onSelectSettings('fake-a');
  await page.settle();
  page.options().onSelectSettings('fake-b');
  await page.settle();
  answers['fake-a']();
  await page.settle();
  assert.equal(opened(), undefined, '둘째의 정보가 오기 전에 첫째 것으로 열리지 않는다');
  answers['fake-b']();
  await page.settle();
  assert.equal(opened(), 'fake-b');
});

for (const [name, path, item, shown] of [
  ['일정', '/events?', (id) => ({ ...FAKE_EVENT, id }), (page) => Object.values(page.shown('CalendarGrid').eventsByDay).flat().map((ev) => ev.id)],
  ['예정일', '/period/predictions?', (id) => ({ date: '2026-12-28', nickname: id }), (page) => Object.values(page.shown('CalendarGrid').periodByDay).flat().map((day) => day.nickname)],
]) {
  test(`달을 옮긴 뒤 앞 달의 ${name}이 늦게 와도 새로 읽은 것을 덮지 않는다`, async (t) => {
    const held = [];
    const page = await openApp(t, {
      on: (request) => {
        if (request.path === '/calendars') return reply(200, { data: [FAKE_CALENDAR] });
        return request.path.startsWith(path) ? new Promise((resolve) => { held.push((id) => resolve(reply(200, { data: [item(id)] }))); }) : undefined;
      },
    });
    const before = held.length;
    page.shown('CalendarGrid').onOutsideDayClick(new Date(2027, 1, 1));
    await page.settle();
    assert.deepEqual([before, held.length], [1, 2]);
    held[1]('새것');
    await page.settle();
    assert.deepEqual(shown(page), ['새것']);
    held[0]('옛것');
    await page.settle();
    assert.deepEqual(shown(page), ['새것']);
  });
}
