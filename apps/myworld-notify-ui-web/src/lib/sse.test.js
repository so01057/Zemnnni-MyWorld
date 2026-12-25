import { test } from 'node:test';
import assert from 'node:assert/strict';
import { SSE_INITIAL_STATE, SSE_MAX_EVENT_CHARS, parseSseChunk } from './sse.js';

/* 조각들을 차례로 넣고 나온 이벤트를 모은다 */
function parseAll(chunks, max) {
  let state = SSE_INITIAL_STATE;
  const events = [];
  let overflow = false;
  chunks.forEach((chunk) => {
    const parsed = parseSseChunk(state, chunk, max);
    state = parsed.state;
    events.push(...parsed.events);
    overflow = overflow || parsed.overflow;
  });
  return { events, state, overflow };
}

test('서버 형식(id, event, data, 빈 줄)을 이벤트 하나로 읽는다', () => {
  const { events } = parseAll(['id: 01FAKE\nevent: notification\ndata: {"id":"01FAKE"}\n\n']);
  assert.deepEqual(events, [{ event: 'notification', id: '01FAKE', data: '{"id":"01FAKE"}' }]);
});

test('id는 그 이벤트에 적힌 것만 싣는다: 뒤따르는 unread에는 id가 없다', () => {
  const { events } = parseAll(['id:01A\nevent:notification\ndata:{}\n\nevent:unread\ndata:{"unreadCount":1}\n\n']);
  assert.deepEqual(events.map((e) => [e.event, e.id]), [['notification', '01A'], ['unread', '']]);
});

test('주석 줄(: ping)은 이벤트가 아니다', () => {
  const { events, state } = parseAll([': ping\n\n', ': ping\n\nevent: reset\ndata: {}\n\n']);
  assert.deepEqual(events, [{ event: 'reset', id: '', data: '{}' }]);
  assert.equal(state.buffer, '');
});

test('빈 줄이 오기 전에는 이벤트를 내지 않고, event가 없으면 message다', () => {
  const half = parseAll(['data: a\n']);
  assert.deepEqual(half.events, []);
  assert.deepEqual(parseAll(['data: a\n', '\n']).events, [{ event: 'message', id: '', data: 'a' }]);
});

test('data가 여러 줄이면 줄바꿈으로 잇고, data가 없는 덩어리는 버린다', () => {
  assert.deepEqual(parseAll(['data: a\ndata: b\n\nevent: only\n\n']).events, [{ event: 'message', id: '', data: 'a\nb' }]);
});

test('어디서 잘린 조각이든 이어 붙여 같은 결과를 낸다(CRLF, CR 포함)', () => {
  const whole = 'id: 01A\r\nevent: notification\r\ndata: {"title":"가나다"}\r\n\r\n: ping\r\revent: unread\rdata: {"n":1}\r\r\n';
  const expected = parseAll([whole]).events;
  assert.equal(expected.length, 2);
  for (let cut = 1; cut < whole.length; cut += 1) {
    assert.deepEqual(parseAll([whole.slice(0, cut), whole.slice(cut)]).events, expected, `cut=${cut}`);
  }
  assert.deepEqual(parseAll([...whole]).events, expected);
});

test('맨 앞 BOM은 버린다', () => {
  assert.deepEqual(parseAll(['\uFEFFdata: a\n\n']).events, [{ event: 'message', id: '', data: 'a' }]);
});

test('상한: 줄이 끝나지 않은 채 상한을 넘으면 overflow로 알리고 모은 것을 버린다', () => {
  const { events, state, overflow } = parseAll(['data: ', 'x'.repeat(60), 'x'.repeat(60)], 100);
  assert.equal(overflow, true);
  assert.deepEqual(events, []);
  assert.deepEqual([state.buffer, state.data.length, state.size], ['', 0, 0]);
});

test('상한: data 줄이 여러 개 쌓여 넘어도 overflow다', () => {
  const lines = Array.from({ length: 30 }, () => 'data: 0123456789\n');
  assert.equal(parseAll(lines, 100).overflow, true);
});

test('상한: 넘기 전에 완성된 이벤트는 내보낸다', () => {
  const { events, overflow } = parseAll([`data: ok\n\ndata: ${'x'.repeat(200)}`], 100);
  assert.deepEqual(events, [{ event: 'message', id: '', data: 'ok' }]);
  assert.equal(overflow, true);
});

test('상한: 이벤트가 끝나면 크기를 다시 센다. 작은 이벤트는 아무리 많이 와도 넘지 않는다', () => {
  const chunk = 'data: 0123456789\n\n'.repeat(1000);
  const { events, overflow } = parseAll([chunk], 100);
  assert.equal(events.length, 1000);
  assert.equal(overflow, false);
});

test('상한: heartbeat만 오래 와도 쌓이지 않는다', () => {
  const { overflow, state } = parseAll(Array.from({ length: 500 }, () => ': ping\n\n'), 100);
  assert.equal(overflow, false);
  assert.equal(state.buffer, '');
});

test('기본 상한은 알림 하나보다 넉넉하다', () => {
  assert.ok(SSE_MAX_EVENT_CHARS >= 64 * 1024);
  assert.equal(parseAll([`data: ${'x'.repeat(4000)}\n\n`]).overflow, false);
});
