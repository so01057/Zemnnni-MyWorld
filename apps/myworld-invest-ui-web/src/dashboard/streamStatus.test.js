import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
    IDLE_MIN_MS, IDLE_TICK_MS, IDLE_VERDICT, STREAM_SIGNAL, STREAM_STATUS,
    idleVerdict, nextStreamStatus, streamIdleTimeoutMs,
} from './streamStatus.js';

const { CONNECTED, RECONNECTING, DISCONNECTED } = STREAM_STATUS;
const { OPEN, LOST, STOP } = STREAM_SIGNAL;

test('상태는 연결됨·재연결 중·끊김 셋뿐이다', () => {
    assert.deepEqual(Object.values(STREAM_STATUS).sort(), ['connected', 'disconnected', 'reconnecting']);
});

test('열리면 연결됨, 끊겨서 다시 붙을 예정이면 재연결 중이다', () => {
    assert.equal(nextStreamStatus(RECONNECTING, OPEN), CONNECTED);
    assert.equal(nextStreamStatus(CONNECTED, LOST), RECONNECTING);
    assert.equal(nextStreamStatus(RECONNECTING, LOST), RECONNECTING);
});

test('재연결을 멈추면 어느 상태에서든 끊김이다', () => {
    assert.equal(nextStreamStatus(RECONNECTING, STOP), DISCONNECTED);
    assert.equal(nextStreamStatus(CONNECTED, STOP), DISCONNECTED);
});

test('끊김 뒤에 온 일은 표시를 되살리지 않는다', () => {
    [OPEN, LOST, STOP, 'unknown'].forEach((signal) => assert.equal(nextStreamStatus(DISCONNECTED, signal), DISCONNECTED));
});

test('모르는 일은 상태를 바꾸지 않는다', () => {
    assert.equal(nextStreamStatus(CONNECTED, 'unknown'), CONNECTED);
});

test('무응답 시간 제한은 갱신 주기의 3배이고 30초보다 짧지 않다', () => {
    assert.deepEqual([5, 10, 30, 60, 300].map(streamIdleTimeoutMs), [30000, 30000, 90000, 180000, 900000]);
    assert.equal(IDLE_MIN_MS, 30000);
});

test('서버가 받는 범위(5~300초) 밖이나 숫자가 아닌 주기는 서버처럼 맞춘다', () => {
    assert.equal(streamIdleTimeoutMs(1), 30000);
    assert.equal(streamIdleTimeoutMs(9999), 900000);
    assert.equal(streamIdleTimeoutMs(NaN), 30000);
    assert.equal(streamIdleTimeoutMs(undefined), 30000);
});

const base = { timeoutMs: 30000, tickMs: IDLE_TICK_MS };

test('제때 살폈고 시간 제한 안이면 그대로 둔다', () => {
    assert.equal(idleVerdict({ ...base, now: 29999, lastByteAt: 0, lastTickAt: 25000 }), IDLE_VERDICT.OK);
});

test('제때 살폈는데 시간 제한이 지났으면 끊는다', () => {
    assert.equal(idleVerdict({ ...base, now: 30000, lastByteAt: 0, lastTickAt: 25000 }), IDLE_VERDICT.CUT);
});

test('살핌이 한 간격 넘게 늦었으면(숨은 탭·잠든 기기) 끊지 않고 다시 잰다', () => {
    assert.equal(idleVerdict({ ...base, now: 600000, lastByteAt: 0, lastTickAt: 5000 }), IDLE_VERDICT.REARM);
    /* 숨은 탭의 1초 단위 정렬 정도로 늦은 것은 제때로 본다 */
    assert.equal(idleVerdict({ ...base, now: 31000, lastByteAt: 0, lastTickAt: 25000 }), IDLE_VERDICT.CUT);
});
