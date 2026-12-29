/*
 * 사진·음성·글로 일정 추가: 단추, 보내기, 카드, 이어 보기. 화면은 testing/planApp.js가 돌리고 서버는 여기의 지어낸 것이다.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { elementsIn, textOf } from '../../myworld-ui-common/src/testing/mountHooks.js';
import { LOST, openApp, reply } from './testing/planApp.js';

const CALENDARS = [{ id: 'fake-a', calendarName: '지어낸 가족', color: '#3172E0' }, { id: 'fake-b', calendarName: '지어낸 회사', color: '#2F9E44' }];
const ALL_WAYS = { enabled: true, image: true, audio: true, text: true };
const candidate = (id, extra = {}) => ({
  id, status: 'OPEN', title: `지어낸 일정 ${id}`, memo: null, startDt: '2027-01-15T14:00:00', endDt: '2027-01-15T15:00:00', allDayYn: 'N',
  calendarId: 'fake-a', color: null, unsureFields: [], sourceLine: '지어낸 원문', eventId: null, ...extra,
});
const extraction = (id, extra = {}) => ({ id, kind: 'image', status: 'READY', failCode: null, transcript: null, retryYn: 'N', createDt: '2026-12-30T03:00:00', items: [], ...extra });
const found = (...items) => ({ status: 'READY', transcript: '지어낸 받아쓴 글', items });
const refuse = (status, code) => reply(status, { status, code, detail: '지어낸 까닭' });
/* 화면이 서버의 값을 함께 쥐지 않게 베껴서 준다 */
const give = (data, status = 200) => reply(status, { data: structuredClone(data) });

const kindOf = (method, [, , id, , itemId, action], path) => {
  if (!id) return method === 'POST' ? 'upload' : 'list';
  if (path.endsWith('/retry')) return 'retry';
  if (action) return 'save';
  if (itemId) return method === 'PATCH' ? 'patch' : 'discardItem';
  return method === 'DELETE' ? 'discard' : 'read';
};

/*
 * 지어낸 서버. rows는 저장된 뽑기, access는 허용 답(또는 답을 주는 함수)이다. answers의 함수는 그 요청의 답을 대신한다(undefined면 보통 답).
 * results는 뽑는 중인 것을 물을 때마다 하나씩 덮는 값이다(다 쓰면 계속 뽑는 중)
 */
async function openPage(t, { rows = [], access = ALL_WAYS, answers = {}, results = [] } = {}) {
  const sent = [];
  const events = [];
  const uploads = [];
  const answer = {
    list: () => give(rows.filter((x) => x.status !== 'READY' || x.items.some((i) => i.status === 'OPEN'))),
    upload() { rows.unshift(extraction('x1', { status: 'PENDING' })); return give(rows[0], 202); },
    read({ row }) { if (row.status === 'PENDING') Object.assign(row, results.shift()); return give(row); },
    retry({ row }) { row.status = 'PENDING'; return give(row, 202); },
    discard({ row }) { rows.splice(rows.indexOf(row), 1); return reply(204, null); },
    discardItem({ item }) { item.status = 'DISCARDED'; return reply(204, null); },
    patch({ item, body }) { Object.assign(item, body, { unsureFields: item.unsureFields.filter((f) => !(f in body)) }); return give(item); },
    save({ item, body }) {
      Object.assign(item, body);
      const event = { id: `event-${item.id}`, title: item.title, calendarId: item.calendarId, startDt: item.startDt, endDt: item.endDt, allDayYn: 'N', assignees: [] };
      if (item.status === 'OPEN') events.push(event);
      Object.assign(item, { status: 'SAVED', eventId: event.id });
      return give(event);
    },
  };
  const page = await openApp(t, {
    on: ({ method, path, body }) => {
      if (path === '/calendars') return give(CALENDARS);
      if (path.startsWith('/events?')) { sent.push('달력 읽기'); return give(events); }
      if (path.startsWith('/events/')) return give({ id: 'event-a', calendarId: 'fake-a', startDt: '2027-05-06T14:00:00' });
      if (path === '/extractions/access') return typeof access === 'function' ? access() : give(access);
      if (method !== 'GET' && !path.startsWith('/extractions')) sent.push(`${method} ${path}`);
      if (!path.startsWith('/extractions')) return undefined;
      sent.push(`${method} ${path}`);
      const parts = path.split('/');
      const kind = kindOf(method, parts, path);
      if (kind === 'upload') uploads.push(Object.fromEntries(body));
      const row = rows.find((x) => x.id === parts[2]);
      const request = { row, item: row?.items.find((i) => i.id === parts[4]), body };
      return answers[kind]?.(request) ?? answer[kind](request);
    },
  });
  Object.assign(page, { sent, events, uploads });
  page.button = () => elementsIn(page.app.result).find((e) => e.props?.className === 'btn-secondary extract-open');
  page.isOpen = () => Boolean(page.shown('ExtractWindow'));
  page.openWindow = async () => {
    page.button().props.onClick();
    await page.settle();
    return screenOf(page, await page.mount('ExtractWindow'));
  };
  /* 남은 뽑기 하나를 목록에서 골라 카드를 연다 */
  page.openCards = async () => {
    const s = await page.openWindow();
    await s.openRow();
    return s;
  };
  return page;
}

/* 훅이 없는 자식(카드, 결과, 고르기)까지 펼쳐 읽는다 */
const PLAIN = ['ExtractCard', 'ExtractResult', 'ExtractStart', 'ExtractRecord', 'AlbumWarning'];
const isPlain = (node) => PLAIN.includes(node.type?.name);
function drawn(node) {
  if (Array.isArray(node)) return node.flatMap(drawn);
  if (!node || typeof node !== 'object') return [];
  return isPlain(node) ? [node, ...drawn(node.type(node.props))] : [node, ...drawn(node.props?.children)];
}
function drawnText(node) {
  if (Array.isArray(node)) return node.map(drawnText).join('');
  if (!node || typeof node !== 'object') return textOf(node);
  return drawnText(isPlain(node) ? node.type(node.props) : node.props?.children);
}
function screenOf(page, { view }) {
  const one = (test, within = view.result) => drawn(within).find((e) => e.props && test(e));
  const named = (name) => one((e) => e.type?.name === name)?.props;
  const button = (text, within) => one((e) => e.type === 'button' && textOf(e) === text, within);
  const act = async (call) => { const answer = call(); await page.settle(); return answer; };
  return {
    one, named, button,
    card: (id) => one((e) => e.type?.name === 'ExtractCard' && e.props.item.id === id),
    text: (within = view.result) => drawnText(within),
    press: (text, within) => act(() => { button(text, within).props.onClick(); }),
    openRow: () => act(() => { one((e) => e.props.className === 'extract-row').props.onClick(); }),
    pick: (label, file) => act(() => { one((e) => e.type?.name === 'FilePick' && e.props.label === label).props.onPick(file); }),
    type: (value) => act(() => { one((e) => e.type === 'textarea').props.onChange({ target: { value } }); }),
    close: () => act(() => named('PlanModal').onClose()),
  };
}
const photo = () => new File(['지어낸 사진'], 'fake.jpg', { type: 'image/jpeg' });
const voice = () => new File(['지어낸 소리'], 'fake.m4a', { type: 'audio/mp4' });
async function sendPhoto(s) {
  await s.pick('사진 고르기', photo());
  await s.press('보내기');
}
/* 후보의 고치기 창 */
async function openEdit(page, s, id) {
  await s.press('고치기', s.card(id));
  const edit = await page.mount('EventModal');
  const change = async (test, value) => { edit.find(test).props.onChange({ target: { value } }); await page.settle(); };
  return Object.assign(edit, {
    title: (value) => change((e) => e.props.autoFocus, value),
    memo: (value) => change((e) => e.props.className === 'form-textarea', value),
  });
}

for (const [name, access] of [
  ['허용되지 않음', { enabled: false, image: false, audio: false, text: false }],
  ['읽지 못함', () => refuse(500, 'COMMON500')],
  ['답을 받기 전', () => new Promise(() => {})],
]) {
  test(`${name}: 단추가 없고 다른 요청도 보내지 않는다`, async (t) => {
    const page = await openPage(t, { access });
    assert.equal(page.button(), undefined);
    assert.deepEqual(page.sent.filter((s) => s.includes('extractions')), []);
  });
}

test('꺼진 길은 보이지 않고, 무엇이 보내지는지는 늘 보인다', async (t) => {
  const page = await openPage(t, { access: { ...ALL_WAYS, audio: false } });
  assert.equal(textOf(page.button()), '사진·음성으로 추가');
  const s = await page.openWindow();
  assert.match(s.text(), /사진·글과 내 캘린더 이름이 Claude\(Anthropic\)로 보내져요/);
  assert.ok(s.button('글 붙여 넣기'));
  assert.equal(s.button('녹음하기'), undefined);
});

for (const [name, kind, send, heading] of [
  ['사진', 'image', sendPhoto],
  ['음성 파일', 'audio', async (s) => { await s.pick('음성 파일 고르기', voice()); await s.press('보내기'); }, '이렇게 들었어요'],
  ['글', 'text', async (s) => { await s.press('글 붙여 넣기'); await s.type('지어낸 안내문'); await s.press('보내기'); }, '붙여 넣은 글'],
]) {
  test(`${name}: 올리고, 2초마다 묻고, 카드를 저장하면 일정이 하나 생긴다`, async (t) => {
    const page = await openPage(t, { results: [{}, { ...found(candidate('a')), kind, transcript: heading ? '지어낸 원문 전체' : null }] });
    const s = await page.openWindow();
    await send(s);
    assert.equal(page.uploads.length, 1);
    assert.equal(page.uploads[0].kind, kind);
    assert.ok(page.uploads[0].uploadKey);
    assert.match(s.text(), /일정을 뽑는 중이에요/);
    await page.pass(4100);
    assert.equal(page.sent.filter((x) => x === 'GET /extractions/x1').length, 2);
    assert.match(s.text(), /확인할 일정이 1개 있어요/);
    const source = s.one((e) => e.type === 'details');
    assert.equal(source && s.text(source), heading && `${heading}지어낸 원문 전체`);
    await s.press('저장', s.card('a'));
    assert.match(s.text(), /저장했어요/);
    assert.equal(page.events.length, 1);
    assert.ok(!page.sent.includes('POST /events'));
    assert.equal(Object.values(page.shown('CalendarGrid').eventsByDay).length, 1, '달력을 다시 읽어 보인다');
  });
}

test('200으로 온 올리기(먼저 받은 것)도 202와 똑같이 이어진다', async (t) => {
  const page = await openPage(t, { answers: { upload: () => give(extraction('x9', found(candidate('a')))) } });
  const s = await page.openWindow();
  await sendPhoto(s);
  assert.ok(s.card('a'));
  assert.equal(page.button().props['aria-label'], '사진·음성으로 추가, 남은 것 1개');
});

test('올린 결과를 모르면 같은 uploadKey로 한 번 더 보내고, 그래도 모르면 사람이 다시 보낸다', async (t) => {
  let losses = 2;
  const page = await openPage(t, { answers: { upload: () => { losses -= 1; return losses >= 0 ? LOST() : undefined; } } });
  const s = await page.openWindow();
  await sendPhoto(s);
  assert.equal(page.uploads.length, 2);
  assert.match(s.text(), /보냈는지 알 수 없어요/);
  await s.press('다시 보내기');
  assert.equal(page.uploads.length, 3);
  assert.equal(new Set(page.uploads.map((u) => u.uploadKey)).size, 1);
  assert.match(s.text(), /일정을 뽑는 중이에요/);
});

test('버린 뽑기의 uploadKey라고 하면(PLAN059) 창을 두고 새 값으로 다시 보낸다', async (t) => {
  let first = true;
  const page = await openPage(t, { answers: { upload: () => { const refused = first; first = false; return refused ? refuse(404, 'PLAN059') : undefined; } } });
  const s = await page.openWindow();
  await sendPhoto(s);
  assert.match(s.text(), /이미 버린 자료예요/);
  await s.press('다시 보내기');
  assert.equal(new Set(page.uploads.map((u) => u.uploadKey)).size, 2);
  assert.ok(page.isOpen());
});

test('하루 한도(PLAN058)는 다시 보내기 없이 알린다. 다시 시도에서 오면 그 단추를 없앤다', async (t) => {
  const limit = () => refuse(429, 'PLAN058');
  const page = await openPage(t, { rows: [extraction('f', { status: 'FAILED', failCode: 'CLAUDE_TIMEOUT', retryYn: 'Y' })], answers: { upload: limit, retry: limit } });
  const s = await page.openWindow();
  await s.press('새로 추가');
  await sendPhoto(s);
  assert.match(s.text(), /오늘은 더 뽑을 수 없어요\. 내일 다시 해 주세요\./);
  assert.equal(s.button('다시 보내기'), undefined);
  await s.press('돌아가기');
  await s.press('남은 것 보기');
  await s.openRow();
  assert.match(s.text(), /너무 오래 걸려/);
  await s.press('다시 시도');
  assert.match(s.text(), /오늘은 더 뽑을 수 없어요/);
  assert.equal(s.button('다시 시도'), undefined);
  assert.ok(s.button('새로 올리기'));
});

/* 글을 보내고 답이 오기 전에 창을 닫은 뒤, 거절을 받는다 */
async function refusedWhileClosed(t, status, code) {
  let refuseNow;
  const page = await openPage(t, { answers: { upload: () => new Promise((resolve) => { refuseNow = () => resolve(refuse(status, code)); }) } });
  const s = await page.openWindow();
  await s.press('글 붙여 넣기');
  await s.type('지어낸 안내문');
  await s.press('보내기');
  await s.close();
  assert.equal(page.isOpen(), false);
  refuseNow();
  await page.settle();
  return page;
}
const typed = (s) => s.one((e) => e.type === 'textarea')?.props.value;

test('보내는 중에 닫은 뒤 하루 한도로 거절되면 알림이 까닭을 말하고, 다시 연 창에 글이 그대로 있다', async (t) => {
  const page = await refusedWhileClosed(t, 429, 'PLAN058');
  assert.deepEqual(page.toasts, ['일정을 뽑을 자료를 보내지 못했어요. 오늘은 더 뽑을 수 없어요. 내일 다시 해 주세요.']);
  const s = await page.openWindow();
  assert.equal(typed(s), '지어낸 안내문');
  assert.match(s.text(), /오늘은 더 뽑을 수 없어요/);
  assert.equal(s.button('다시 보내기'), undefined);
  assert.equal(await s.close(), false, '돌려받은 글도 닫기 전에 묻는다');
  s.named('DiscardDraftDialog').onDiscard();
  await page.settle();
  assert.equal(typed(await page.openWindow()), undefined, '버린 글은 다시 나오지 않는다');
});

test('보내는 중에 닫은 뒤 다시 보낼 수 있게 거절되면 다시 보내라고 알리고, 돌아가도 글이 남는다', async (t) => {
  const page = await refusedWhileClosed(t, 409, 'PLAN057');
  assert.deepEqual(page.toasts, ['일정을 뽑을 자료를 보내지 못했어요. "사진·음성으로 추가"에서 다시 보내 주세요.']);
  const s = await page.openWindow();
  assert.ok(s.button('다시 보내기'));
  await s.press('돌아가기');
  assert.equal(typed(s), '지어낸 안내문');
});

test('음성이 꺼졌으면(PLAN064) 사진과 글만 남긴다', async (t) => {
  const page = await openPage(t, { answers: { upload: () => refuse(400, 'PLAN064') } });
  const s = await page.openWindow();
  await s.pick('음성 파일 고르기', voice());
  await s.press('보내기');
  assert.match(s.text(), /지금은 음성을 받을 수 없어요/);
  await s.press('돌아가기');
  assert.ok(s.button('글 붙여 넣기'));
  assert.equal(s.button('녹음하기'), undefined);
});

test('0개로 끝나면 뽑을 일정이 없다고 하고, 받아쓴 글과 남은 개수는 보이지 않는다', async (t) => {
  const page = await openPage(t, { results: [{ status: 'READY', items: [] }] });
  const s = await page.openWindow();
  await sendPhoto(s);
  await page.pass(2100);
  assert.match(s.text(), /뽑을 일정이 없어요/);
  assert.doesNotMatch(s.text(), /이렇게 들었어요/);
  assert.ok(s.button('다시 하기'));
  assert.equal(page.button().props['aria-label'], undefined);
  await s.press('직접 추가');
  assert.equal(page.isOpen(), false);
  assert.equal(page.shown('EventModal').mode, 'create');
  assert.equal(page.shown('EventModal').candidate, undefined);
});

test('닫아도 계속 묻고, 다시 열면 목록부터 이어 보인다', async (t) => {
  const page = await openPage(t, { results: [{}, found(candidate('a'), candidate('b'))] });
  const s = await page.openWindow();
  await sendPhoto(s);
  await s.close();
  assert.equal(page.isOpen(), false);
  assert.equal(page.button().props['aria-label'], '사진·음성으로 추가, 남은 것 1개');
  await page.pass(4100);
  const again = await page.openWindow();
  assert.match(again.text(), /확인할 일정 2개/);
  await again.openRow();
  assert.ok(again.card('a') && again.card('b'));
});

test('2분이 지나면 묻기를 멈추고, 다시 확인을 누르면 다시 묻는다', async (t) => {
  const page = await openPage(t);
  const s = await page.openWindow();
  await sendPhoto(s);
  await page.pass(120100);
  const asked = page.sent.length;
  await page.pass(10000);
  assert.equal(page.sent.length, asked);
  await s.press('다시 확인');
  await page.pass(2100);
  assert.equal(page.sent.length, asked + 1);
});

test('고치고 저장하면 후보 저장 API로 한 번 가고 일정은 하나다', async (t) => {
  const page = await openPage(t, { rows: [extraction('x', found(candidate('a', { unsureFields: ['title'] })))] });
  const s = await page.openCards();
  assert.match(s.text(s.card('a')), /확인 필요/);
  const edit = await openEdit(page, s, 'a');
  await edit.title('고친 지어낸 일정');
  await edit.press('저장');
  assert.equal(page.shown('EventModal'), undefined);
  assert.deepEqual(page.events.map((e) => e.title), ['고친 지어낸 일정']);
  assert.ok(!page.sent.includes('POST /events'));
  assert.equal(page.sent.filter((x) => x.endsWith('/save')).length, 1);
  assert.match(s.text(s.card('a')), /고친 지어낸 일정저장했어요/);
});

test('고치는 창을 닫으면 바뀐 칸만 후보에 남고 묻지 않는다. 남기지 못하면 알리고, 그대로 다시 닫을 때 묻는다', async (t) => {
  let down = true;
  const bodies = [];
  const page = await openPage(t, {
    rows: [extraction('x', found(candidate('a', { unsureFields: ['title', 'memo'] })))],
    answers: { patch: ({ body }) => { bodies.push(body); return down ? LOST() : undefined; } },
  });
  const s = await page.openCards();
  const edit = await openEdit(page, s, 'a');
  const ask = () => edit.find((e) => e.type?.name === 'DiscardDraftDialog')?.props;
  const close = async () => {
    const closed = edit.find((e) => e.type?.name === 'PlanModal').props.onClose();
    await page.settle();
    return closed;
  };
  await edit.title('고친 지어낸 일정');
  assert.equal(await close(), false);
  assert.match(edit.text(), /고친 값을 남기지 못했어요/);
  assert.equal(ask(), undefined);
  await close();
  ask().onKeep();
  down = false;
  await edit.memo('지어낸 메모');
  await edit.press('닫기');
  assert.equal(page.shown('EventModal'), undefined);
  assert.deepEqual(bodies.at(-1), { title: '고친 지어낸 일정', memo: '지어낸 메모' });
  assert.doesNotMatch(s.text(s.card('a')), /확인 필요/);
  assert.equal(page.events.length, 0);
});

test('모두 저장은 확인 필요인 카드를 건너뛰고, 확인된 카드가 둘보다 적으면 없다', async (t) => {
  const page = await openPage(t, { rows: [extraction('x', found(candidate('a'), candidate('b', { unsureFields: ['startDt'] }), candidate('c')))] });
  const s = await page.openCards();
  assert.match(s.text(), /확인이 필요한 1개는 건너뛰어요/);
  await s.press('모두 저장');
  assert.deepEqual(page.events.map((e) => e.id), ['event-a', 'event-c']);
  assert.equal(s.card('b').props.item.status, 'OPEN');
  assert.equal(s.button('모두 저장'), undefined);
});

test('버린 카드는 사라지고, 이미 닫힌 카드(PLAN066)는 서버의 상태로 다시 읽는다', async (t) => {
  const page = await openPage(t, {
    rows: [extraction('x', found(candidate('a'), candidate('b')))],
    answers: {
      discardItem: ({ item }) => {
        if (item.id === 'a') return undefined;
        Object.assign(item, { status: 'SAVED', eventId: 'event-b' });
        return refuse(409, 'PLAN066');
      },
    },
  });
  const s = await page.openCards();
  await s.press('버리기', s.card('a'));
  assert.equal(s.card('a'), undefined);
  await s.press('버리기', s.card('b'));
  assert.match(s.text(s.card('b')), /저장했어요/);
});

test('캘린더가 비면 골라서 저장하고, 서버가 캘린더가 없다고 하면(PLAN056) 다시 고르게 한다', async (t) => {
  let gone = true;
  const bodies = [];
  const page = await openPage(t, {
    rows: [extraction('x', found(candidate('a', { calendarId: null }), candidate('b')))],
    answers: { save: ({ body }) => { bodies.push(body); return gone ? refuse(400, 'PLAN056') : undefined; } },
  });
  const s = await page.openCards();
  assert.equal(s.card('a').props.calendarId, 'fake-a', '기본값이 있다');
  s.card('a').props.onPick('fake-b');
  await page.settle();
  assert.equal(s.card('b').props.needsPick, false);
  await s.press('저장', s.card('b'));
  assert.equal(s.card('b').props.needsPick, true);
  assert.match(s.text(s.card('b')), /캘린더를 골라 주세요/);
  gone = false;
  await s.press('저장', s.card('a'));
  assert.deepEqual(bodies, [{}, { calendarId: 'fake-b' }]);
  assert.equal(page.events[0].calendarId, 'fake-b');
});

for (const [name, save] of [['끊김', LOST], ['502', () => reply(502, {})]]) {
  test(`저장 결과를 모르면(${name}) 일정 저장과 같은 글로 알리고 저절로 다시 보내지 않는다. 남은 카드도 보내지 않는다`, async (t) => {
    const page = await openPage(t, { rows: [extraction('x', found(candidate('a'), candidate('b')))], answers: { save } });
    const s = await page.openCards();
    page.sent.length = 0;
    await s.press('모두 저장');
    await page.pass(3000);
    assert.deepEqual(page.sent, ['POST /extractions/x/items/a/save', '달력 읽기']);
    assert.match(s.text(s.card('a')), /저장됐는지 알 수 없어요\. 달력에서 확인해 주세요\./);
    assert.ok(s.button('저장', s.card('a')));
  });
}

test('중간에 기능이 꺼지면(404) 창과 고치기 창을 닫고 단추를 숨긴다', async (t) => {
  const page = await openPage(t, { rows: [extraction('x', found(candidate('a')))], answers: { save: () => refuse(404, 'COMMON404') } });
  const s = await page.openCards();
  const edit = await openEdit(page, s, 'a');
  await edit.press('저장');
  assert.equal(page.isOpen(), false);
  assert.equal(page.shown('EventModal'), undefined);
  assert.equal(page.button(), undefined);
  assert.deepEqual(page.toasts, ['지금은 사진·음성으로 추가할 수 없어요.']);
});

/* 거절된 마이크. mic.allowed로 허용하고, permissions는 브라우저가 권한을 알려 주는 길이다 */
function denyMic(t, permissions) {
  const mic = { allowed: false };
  const getUserMedia = async () => {
    if (!mic.allowed) throw Object.assign(new Error('지어낸 거절'), { name: 'NotAllowedError' });
    return { getTracks: () => [{ stop() { mic.released = true; } }] };
  };
  /* Node 20에는 navigator가 없고 21부터는 있어서 통째로 바꿨다가 되돌린다 */
  const before = Object.getOwnPropertyDescriptor(globalThis, 'navigator');
  Object.defineProperty(globalThis, 'navigator', { configurable: true, value: { mediaDevices: { getUserMedia }, permissions } });
  globalThis.MediaRecorder = class {};
  t.after(() => {
    delete globalThis.navigator;
    if (before) Object.defineProperty(globalThis, 'navigator', before);
    delete globalThis.MediaRecorder;
  });
  return mic;
}

test('마이크를 거절하면 까닭과 음성 파일 고르기만 남고, 보내기 전에는 올리지 않는다', async (t) => {
  denyMic(t);
  const page = await openPage(t);
  const s = await page.openWindow();
  await s.press('녹음하기');
  assert.match(s.text(), /마이크를 쓸 수 없게 되어 있어요/);
  assert.equal(s.button('녹음하기'), undefined);
  await s.pick('음성 파일 고르기', voice());
  assert.ok(s.button('보내기'));
  assert.equal(page.uploads.length, 0);
});

test('마이크 권한이 허용으로 바뀌면 창을 닫지 않아도 녹음 단추가 나온다', async (t) => {
  const status = Object.assign(new EventTarget(), { state: 'denied' });
  denyMic(t, { query: async () => status });
  const page = await openPage(t);
  const s = await page.openWindow();
  await s.press('녹음하기');
  assert.equal(s.button('녹음하기'), undefined);
  assert.equal(s.button('다시 확인'), undefined, '스스로 알 수 있으면 누를 것이 없다');
  status.state = 'granted';
  status.dispatchEvent(new Event('change'));
  await page.settle();
  assert.ok(s.button('녹음하기'));
  assert.doesNotMatch(s.text(), /마이크를 쓸 수 없게/);
});

test('권한을 알려 주지 않는 브라우저면 "다시 확인"으로 녹음 단추를 되찾고, 켜 본 마이크는 놓는다', async (t) => {
  const mic = denyMic(t);
  const page = await openPage(t);
  const s = await page.openWindow();
  await s.press('녹음하기');
  await s.press('다시 확인');
  assert.match(s.text(), /아직 마이크를 쓸 수 없어요/);
  mic.allowed = true;
  await s.press('다시 확인');
  assert.ok(s.button('녹음하기'));
  assert.equal(mic.released, true);
});

test('처리 중인 단추는 disabled가 아니라 aria-disabled이고 눌러도 아무 일이 없다', async (t) => {
  let answer;
  const page = await openPage(t, {
    rows: [extraction('x', found(candidate('a'), candidate('b'))), extraction('y', found(candidate('c')))],
    answers: { save: () => new Promise((resolve) => { answer = () => resolve(refuse(400, 'PLAN056')); }) },
  });
  const s = await page.openCards();
  await s.press('저장', s.card('a'));
  const names = ['버리기', '고치기', '저장 중…'];
  const buttons = [...names.map((name) => s.button(name, s.card('a'))), s.button('저장', s.card('b')), s.button('모두 저장'), s.button('남은 것 보기')];
  for (const { props } of buttons) assert.deepEqual([props['aria-disabled'], props.disabled, props.onClick], [true, undefined, undefined]);
  answer();
  await page.settle();
  assert.equal(s.button('저장', s.card('a')).props['aria-disabled'], false);
});

for (const [name, label, file, what] of [['사진', '사진 고르기', photo, 'image'], ['음성 파일', '음성 파일 고르기', voice, 'audio']]) {
  test(`고른 ${name}이 있으면 닫기 전에 묻고, 버리면 닫힌다. 다시 고르기로 물러난 뒤에는 묻지 않는다`, async (t) => {
    const page = await openPage(t);
    const s = await page.openWindow();
    const ask = () => s.named('DiscardMaterialDialog');
    await s.pick(label, file());
    assert.equal(await s.close(), false);
    assert.equal(ask().what, what);
    ask().onKeep();
    await page.settle();
    assert.ok(page.isOpen() && s.button('보내기'));
    await s.close();
    ask().onDiscard();
    await page.settle();
    assert.equal(page.isOpen(), false);
    const again = await page.openWindow();
    await again.pick(label, file());
    await again.press('다시 고르기');
    await again.close();
    assert.equal(page.isOpen(), false);
  });
}

test('붙여 넣은 글이 있으면 닫기 전에 묻고, 없으면 바로 닫힌다', async (t) => {
  const page = await openPage(t);
  const s = await page.openWindow();
  await s.press('글 붙여 넣기');
  await s.type('지어낸 안내문');
  assert.equal(await s.close(), false);
  assert.ok(page.isOpen());
  s.named('DiscardDraftDialog').onKeep();
  await page.settle();
  await s.type('');
  await s.close();
  assert.equal(page.isOpen(), false);
});

test('달력에서 보기는 창을 닫고 그 일정의 달로 간다', async (t) => {
  const page = await openPage(t, { rows: [extraction('x', found(candidate('a'), candidate('b')))] });
  const s = await page.openCards();
  await s.press('저장', s.card('a'));
  await s.press('달력에서 보기', s.card('a'));
  assert.equal(page.isOpen(), false);
  assert.deepEqual([page.shown('CalendarGrid').year, page.shown('CalendarGrid').month], [2027, 4]);
});
