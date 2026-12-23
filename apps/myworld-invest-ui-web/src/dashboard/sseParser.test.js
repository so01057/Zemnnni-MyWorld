import { test } from 'node:test';
import assert from 'node:assert/strict';
import { SSE_INITIAL_STATE, SSE_MAX_PENDING_CHARS, parseSseChunk } from './sseParser.js';

/* 조각들을 차례로 넣고 나온 이벤트를 모은다 */
function parseAll(chunks) {
    let state = SSE_INITIAL_STATE;
    const events = [];
    chunks.forEach((chunk) => {
        const parsed = parseSseChunk(state, chunk);
        state = parsed.state;
        events.push(...parsed.events);
    });
    return { events, state };
}

test('서버 형식(event:이름, data:JSON, 빈 줄)을 이벤트 하나로 읽는다', () => {
    const { events } = parseAll(['event:dashboard\ndata:{"hasKeys":"Y"}\n\n']);
    assert.deepEqual(events, [{ event: 'dashboard', data: '{"hasKeys":"Y"}' }]);
});

test('한 조각에 든 여러 이벤트를 순서대로 낸다', () => {
    const { events } = parseAll(['event:dashboard\ndata:{"a":1}\n\nevent:error\ndata:{"code":"X","message":"m"}\n\n']);
    assert.deepEqual(events, [
        { event: 'dashboard', data: '{"a":1}' },
        { event: 'error', data: '{"code":"X","message":"m"}' },
    ]);
});

test('빈 줄이 오기 전에는 이벤트를 내지 않는다', () => {
    const { events, state } = parseAll(['event:dashboard\ndata:{"a":1}\n']);
    assert.deepEqual(events, []);
    assert.equal(state.event, 'dashboard');
    assert.deepEqual(state.data, ['{"a":1}']);
});

test('어디서 잘린 조각이든 이어 붙여 같은 결과를 낸다', () => {
    const whole = 'event:dashboard\ndata:{"name":"가나다","n":12}\n\nevent:error\ndata:{"message":"m"}\n\n';
    const expected = parseAll([whole]).events;
    assert.equal(expected.length, 2);
    for (let cut = 1; cut < whole.length; cut += 1) {
        assert.deepEqual(parseAll([whole.slice(0, cut), whole.slice(cut)]).events, expected, `cut=${cut}`);
    }
    assert.deepEqual(parseAll([...whole]).events, expected);
});

test('여러 줄 data는 줄바꿈으로 잇는다', () => {
    const { events } = parseAll(['data:first\ndata:second\ndata:\n\n']);
    assert.deepEqual(events, [{ event: 'message', data: 'first\nsecond\n' }]);
});

test('주석 줄과 모르는 필드는 버리고 이벤트는 이어진다', () => {
    const { events } = parseAll([': keep-alive\n\n:ping\nid:7\nretry:3000\nevent:dashboard\n:mid\ndata:1\n\n']);
    assert.deepEqual(events, [{ event: 'dashboard', data: '1' }]);
});

test('data 없이 빈 줄이 오면 이벤트를 내지 않고 event 이름도 지운다', () => {
    const { events } = parseAll(['event:dashboard\n\ndata:1\n\n']);
    assert.deepEqual(events, [{ event: 'message', data: '1' }]);
});

test('콜론 뒤 공백 하나만 뗀다', () => {
    const { events } = parseAll(['event: dashboard\ndata:  two\n\n']);
    assert.deepEqual(events, [{ event: 'dashboard', data: ' two' }]);
});

test('콜론이 없는 줄은 값이 빈 필드다', () => {
    const { events } = parseAll(['data\ndata:x\n\n']);
    assert.deepEqual(events, [{ event: 'message', data: '\nx' }]);
});

test('CRLF와 CR 줄 끝을 받는다', () => {
    assert.deepEqual(parseAll(['event:dashboard\r\ndata:1\r\n\r\n']).events, [{ event: 'dashboard', data: '1' }]);
    assert.deepEqual(parseAll(['event:dashboard\rdata:1\r\rdata:2\r\r', '']).events.slice(0, 1), [{ event: 'dashboard', data: '1' }]);
});

test('CR과 LF 사이에서 잘려도 빈 줄을 두 번 세지 않는다', () => {
    const { events } = parseAll(['event:dashboard\r', '\ndata:1\r', '\n\r', '\nevent:error\r\ndata:2\r\n\r\n']);
    assert.deepEqual(events, [{ event: 'dashboard', data: '1' }, { event: 'error', data: '2' }]);
});

test('맨 앞 BOM은 버린다', () => {
    const { events } = parseAll(['\uFEFFevent:dashboard\ndata:1\n\n']);
    assert.deepEqual(events, [{ event: 'dashboard', data: '1' }]);
});

test('넘겨받은 상태를 바꾸지 않는다', () => {
    const before = { buffer: 'da', event: 'dashboard', data: ['x'], started: true };
    const copy = structuredClone(before);
    parseSseChunk(before, 'ta:y\n\n');
    assert.deepEqual(before, copy);
    assert.deepEqual(SSE_INITIAL_STATE, { buffer: '', event: '', data: [], started: false });
});

test('줄바꿈 없이 오는 글자가 상한을 넘으면 버퍼를 버리고 overflow를 알린다', () => {
    let state = SSE_INITIAL_STATE;
    let overflowAt = -1;
    for (let i = 0; i < 20 && overflowAt === -1; i += 1) {
        const parsed = parseSseChunk(state, 'x'.repeat(10), 64);
        assert.ok(parsed.state.buffer.length <= 64);
        state = parsed.state;
        if (parsed.overflow) overflowAt = i;
    }
    assert.equal(overflowAt, 6);
    assert.deepEqual(state, SSE_INITIAL_STATE);
});

test('빈 줄 없이 data 줄만 쌓여도 상한을 넘으면 overflow다', () => {
    let state = SSE_INITIAL_STATE;
    let overflow = false;
    for (let i = 0; i < 20 && !overflow; i += 1) {
        const parsed = parseSseChunk(state, 'data:123456\n', 64);
        state = parsed.state;
        overflow = parsed.overflow;
    }
    assert.equal(overflow, true);
    assert.deepEqual(state, SSE_INITIAL_STATE);
});

test('상한을 넘기 전에 완성된 이벤트는 돌려준다', () => {
    const parsed = parseSseChunk(SSE_INITIAL_STATE, 'event:dashboard\ndata:1\n\n' + 'y'.repeat(100), 64);
    assert.deepEqual(parsed.events, [{ event: 'dashboard', data: '1' }]);
    assert.equal(parsed.overflow, true);
});

test('상한 안의 이벤트는 overflow가 아니고, 이벤트가 끝나면 다시 처음부터 센다', () => {
    let state = SSE_INITIAL_STATE;
    for (let i = 0; i < 50; i += 1) {
        const parsed = parseSseChunk(state, `data:${'z'.repeat(40)}\n\n`, 64);
        assert.equal(parsed.overflow, false);
        assert.equal(parsed.events.length, 1);
        state = parsed.state;
    }
    assert.equal(SSE_MAX_PENDING_CHARS, 1024 * 1024);
});
