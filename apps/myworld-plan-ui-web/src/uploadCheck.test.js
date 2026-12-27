import { test } from 'node:test';
import assert from 'node:assert/strict';
import { BUSY_CODE, BUSY_MESSAGE, TIMEOUT_MESSAGE } from './albumUpload.js';
import { FULL_CODE } from './gifticon.js';
import { sendGifticon } from './gifticonUpload.js';
import { createUploadCheck, findSaved, READ_LIMIT_MS, SLOW_TWICE_MESSAGE, UNSURE_MESSAGE } from './uploadCheck.js';

const ME = 'fake-me';
const photo = (id, byteSize = 10, uploaderId = ME) => ({ id, byteSize, uploaderId });
const row = (uploadKey = 'fake-key-1', file = { name: 'fake.png', size: 10 }) => ({ uploadKey, file });
const error = (status, code) => Object.assign(new Error(`fake ${status}`), { status, code });
const lost = () => { throw new TypeError('Failed to fetch'); };
const options = { wait: async () => {}, isStopped: () => false, messageOf: (e) => (e instanceof TypeError ? '서버에 연결할 수 없습니다.' : e.message) };

/* lists: 목록 읽기마다의 답. 오류면 던진다. 마지막 것은 계속 쓴다 */
function server(lists) {
  let reads = 0;
  return {
    reads: () => reads,
    list: async () => {
      const answer = lists[Math.min(reads++, lists.length - 1)];
      if (answer instanceof Error) throw answer;
      return answer;
    },
  };
}
const send = (check, s, post, target = row(), extra = {}) => check.send(target, { listKey: 'CAL1/2026-12-01', list: s.list, post: async () => post(), ...options, ...extra });
const checkOf = () => createUploadCheck({ userId: ME });

test('가리기: 전에 없던 내 사진 가운데 크기가 같은 것이 하나일 때만 찾았다고 한다. 이름은 보지 않는다', () => {
  const known = new Set(['old']);
  const of = (photos, k = known) => findSaved(photos, { size: 10, userId: ME, known: k }).verdict;
  assert.equal(of([photo('old'), photo('new')]), 'found');
  assert.equal(of([photo('old')]), 'none');
  assert.equal(of([photo('new', 11), photo('other', 10, 'fake-you')]), 'none');
  assert.equal(of([photo('a'), photo('b')]), 'unsure');
  assert.equal(of([photo('a')], null), 'unsure');
});

test('저장된 뒤 답만 잃었으면 다시 읽은 목록에서 찾아 올라간 것으로 센다', async () => {
  const s = server([[photo('old')], [photo('old'), photo('new')]]);
  const result = await send(checkOf(), s, lost);
  assert.deepEqual([result.status, result.message, result.unsure, result.list.length], ['done', '', true, 2]);
});

test('502·503·504와 시간 초과도 목록을 다시 읽는다', async () => {
  for (const status of [502, 503, 504, 408]) {
    const s = server([[], [photo('new')]]);
    assert.equal((await send(checkOf(), s, () => { throw error(status); })).status, 'done', String(status));
    assert.equal(s.reads(), 2);
  }
});

test('서버가 분명히 거절했으면 다시 읽지 않는다', async () => {
  for (const [status, code] of [[400, 'PLAN049'], [403, 'PLAN002'], [413], [409, 'PLAN053'], [500]]) {
    const s = server([[]]);
    const result = await send(checkOf(), s, () => { throw error(status, code); });
    assert.deepEqual([result.status, result.message, result.unsure, result.list], ['failed', `fake ${status}`, undefined, undefined]);
    assert.equal(s.reads(), 1, '올리기 전 읽기뿐이다');
  }
});

test('목록에 없으면 처음 실패를 그대로, 가릴 수 없으면 "올라갔을 수도 있어요"를 보인다', async () => {
  assert.equal((await send(checkOf(), server([[], []]), lost)).message, '서버에 연결할 수 없습니다.');
  const two = await send(checkOf(), server([[], [photo('a'), photo('b')]]), lost);
  assert.deepEqual([two.status, two.message], ['failed', UNSURE_MESSAGE]);
  /* 올리기 전 목록을 못 읽었으면 전부터 있던 것과 가릴 수 없다 */
  const blind = await send(checkOf(), server([new Error('fake'), [photo('a')]]), lost);
  assert.deepEqual([blind.status, blind.message], ['failed', UNSURE_MESSAGE]);
});

test('목록을 다시 읽는 것도 실패하면 처음 실패를 그대로 보인다', async () => {
  const result = await send(checkOf(), server([[], new Error('fake')]), lost);
  assert.deepEqual([result.status, result.message, result.list, result.unknown], ['failed', '서버에 연결할 수 없습니다.', undefined, true]);
});

test('알 수 없는 장에는 "올리지 못했어요" 글을 쓰지 않는다. 목록에 없으면 알 수 없음이 아니다', async () => {
  const slow = () => { throw error(408); };
  const blind = await send(checkOf(), server([[], new Error('fake')]), slow);
  assert.deepEqual([blind.message, blind.unknown], [UNSURE_MESSAGE, true]);
  const two = await send(checkOf(), server([[], [photo('a'), photo('b')]]), slow);
  assert.deepEqual([two.message, two.unknown], [UNSURE_MESSAGE, true]);
  const check = checkOf();
  const same = row();
  await send(check, server([[], [photo('a'), photo('b')]]), slow, same);
  assert.equal((await send(check, server([[photo('a'), photo('b')]]), slow, same)).message, UNSURE_MESSAGE, '두 번째 시간 초과');
  const none = await send(checkOf(), server([[], []]), lost);
  assert.equal(none.unknown, undefined);
});

test('알 수 없던 장을 다시 보낸 답이 거절이어도 여전히 알 수 없다. 다른 장은 아니다', async () => {
  const check = checkOf();
  const s = server([[], new Error('fake')]);
  await send(check, s, lost);
  const busy = () => { throw error(503, BUSY_CODE); };
  const again = await send(check, s, busy);
  assert.deepEqual([again.status, again.message, again.unknown], ['failed', BUSY_MESSAGE, true]);
  assert.equal((await send(check, s, busy, row('fake-key-9'))).unknown, undefined);
});

test('크기가 같은 두 파일 가운데 하나만 저장되면 다른 하나를 올라간 것으로 세지 않는다', async () => {
  const a = row('fake-key-a');
  const b = row('fake-key-b');
  /* 앞 장이 저장됐는데 다시 읽기가 실패했고, 뒤 장은 저장되지 않았다 */
  const blind = checkOf();
  const s = server([[], new Error('fake'), [photo('of-a')]]);
  assert.equal((await send(blind, s, lost, a)).unknown, true);
  const second = await send(blind, s, lost, b);
  assert.deepEqual([second.status, second.unknown], ['failed', true]);
  /* 앞 장은 저장되지 않았고 뒤 장만 저장됐다 */
  const late = checkOf();
  const t = server([[], [], [photo('of-b')]]);
  await send(late, t, lost, a);
  assert.equal((await send(late, t, lost, b)).status, 'failed');
});

test('올리기 전 목록을 읽는 사이 그만두면 보내지 않는다', async () => {
  let posted = 0;
  const result = await send(checkOf(), server([[]]), () => { posted += 1; }, row(), { isStopped: () => true });
  assert.deepEqual([result.status, result.busy, posted], ['ready', undefined, 0]);
});

/* 끝나지 않는 목록 읽기. 끊겼는지와 늦은 답을 볼 수 있다 */
function hanging() {
  const calls = [];
  return {
    calls,
    list: (signal) => new Promise((resolve) => { calls.push({ signal, resolve }); }),
  };
}

test('보내기 전에 목록을 읽는 사이 끊으면 읽던 요청을 끊고, 늦게 온 답이 올리기를 시작하지 않는다. 다음에는 다시 읽는다', async () => {
  const check = checkOf();
  const s = hanging();
  const controller = new AbortController();
  let posted = 0;
  let sending = 0;
  const post = () => { posted += 1; return photo('new'); };
  const first = check.send(row(), { listKey: 'k', list: s.list, post: async () => post(), ...options, signal: controller.signal, onSend: () => { sending += 1; } });
  controller.abort();
  assert.deepEqual(await first, { status: 'ready', message: '' });
  assert.equal(s.calls[0].signal.aborted, true);
  s.calls[0].resolve([]);
  await new Promise((resolve) => { setImmediate(resolve); });
  assert.deepEqual([posted, sending], [0, 0]);

  const again = check.send(row(), { listKey: 'k', list: s.list, post: async () => post(), ...options, signal: new AbortController().signal, onSend: () => { sending += 1; } });
  assert.equal(s.calls.length, 2, '끊긴 읽기를 "못 읽음"으로 남기지 않는다');
  s.calls[1].resolve([]);
  assert.equal((await again).status, 'done');
  assert.deepEqual([posted, sending], [1, 1]);
});

test('읽을 목록이 없으면(기프티콘, 이미 읽은 날짜) 부른 그 자리에서 보내기 시작한다', async () => {
  let sent = 0;
  const onSend = () => { sent += 1; };
  const gifticon = createUploadCheck().send(row(), { list: async () => [], post: async () => ({}), sender: sendGifticon, ...options, onSend });
  assert.equal(sent, 1);
  await gifticon;
  const check = checkOf();
  await send(check, server([[]]), () => photo('a'));
  const second = send(check, server([[]]), () => photo('b'), row('fake-key-2'), { onSend });
  assert.equal(sent, 2);
  await second;
});

test('목록 읽기가 한 번 멈췄으면 다음 날짜는 기다리지 않고 못 읽은 것으로 둔다', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const settle = () => new Promise((resolve) => { setImmediate(resolve); });
  const check = checkOf();
  const s = hanging();
  const first = check.send(row(), { listKey: 'day1', list: s.list, post: async () => photo('a'), ...options });
  t.mock.timers.tick(READ_LIMIT_MS);
  await settle();
  assert.equal((await first).status, 'done');

  let sent = false;
  const second = check.send(row('fake-key-2'), { listKey: 'day2', list: s.list, post: async () => photo('b'), ...options, onSend: () => { sent = true; } });
  assert.deepEqual([sent, s.calls.length], [true, 1]);
  assert.equal((await second).status, 'done');
  /* 못 읽은 채 올렸으므로 답을 잃으면 가릴 수 없다 */
  const third = await send(check, server([[photo('c')]]), lost, row('fake-key-3'), { listKey: 'day2' });
  assert.deepEqual([third.status, third.unknown], ['failed', true]);
});

test('답이 없는 목록 읽기는 기다리다 그만둔다', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const settle = () => new Promise((resolve) => { setImmediate(resolve); });
  let result;
  checkOf().send(row(), { listKey: 'k', list: () => new Promise(() => {}), post: async () => lost(), ...options }).then((r) => { result = r; });
  for (let i = 0; i < 2; i++) { await settle(); t.mock.timers.tick(READ_LIMIT_MS); }
  await settle();
  assert.equal(result.message, '서버에 연결할 수 없습니다.');
});

test('같은 장이 두 번째로 시간을 넘기면 더 빠른 연결을 알려 준다. 다른 장은 처음 문구다', async () => {
  const check = checkOf();
  const s = server([[]]);
  const slow = () => { throw error(408); };
  const first = row();
  assert.equal((await send(check, s, slow, first)).message, TIMEOUT_MESSAGE);
  assert.equal((await send(check, s, slow, first)).message, SLOW_TWICE_MESSAGE);
  assert.equal((await send(check, s, slow, row('fake-key-2', { name: 'fake.png', size: 10 }))).message, TIMEOUT_MESSAGE);
});

test('여러 장 가운데 올라간 것으로 센 사진은 다른 줄이 제 것으로 세지 않는다', async () => {
  const check = checkOf();
  const s = server([[], [photo('a')]]);
  assert.equal((await send(check, s, lost, row('fake-key-1'))).status, 'done');
  const second = await send(check, s, lost, row('fake-key-2'));
  assert.deepEqual([second.status, second.message], ['failed', '서버에 연결할 수 없습니다.']);
});

test('앞서 못 가린 장과 크기가 같으면, 뒤늦게 나타난 사진을 누구 것인지 단정하지 않는다', async () => {
  const check = checkOf();
  const s = server([[], [], [photo('late')]]);
  await send(check, s, lost, row('fake-key-1'));
  const second = await send(check, s, lost, row('fake-key-2'));
  assert.deepEqual([second.status, second.message], ['failed', UNSURE_MESSAGE]);
});

test('앞 장이 올라간 답을 받았으면 그 사진은 뒤 장의 것이 아니다', async () => {
  const check = checkOf();
  const s = server([[], [photo('a')]]);
  await send(check, s, () => photo('a'), row('fake-key-1'));
  assert.equal((await send(check, s, lost, row('fake-key-2'))).status, 'failed');
});

test('올리기 전 목록은 처음 한 번만 읽어, 다시 시도에서도 앞서 저장된 것을 알아본다', async () => {
  const check = checkOf();
  const s = server([[], new Error('fake'), [photo('a')]]);
  assert.equal((await send(check, s, lost)).status, 'failed');
  assert.equal((await send(check, s, lost)).status, 'done');
  assert.equal(s.reads(), 3);
});

test('기프티콘은 가리지 않는다. 알 수 없는 실패는 "올라갔을 수도 있어요", 한도는 그대로 멈춘다', async () => {
  const s = server([{ gifticons: [] }]);
  const gifticon = (post) => createUploadCheck().send(row(), { list: s.list, post: async () => post(), sender: sendGifticon, ...options });
  const result = await gifticon(lost);
  assert.deepEqual([result.status, result.message, result.unsure, result.list], ['failed', UNSURE_MESSAGE, true, undefined]);
  const full = await gifticon(() => { throw error(409, FULL_CODE); });
  assert.equal(Boolean(full.halt), true);
  assert.equal(s.reads(), 1);
});
