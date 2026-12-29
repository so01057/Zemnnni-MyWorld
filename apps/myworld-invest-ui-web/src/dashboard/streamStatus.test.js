import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
    IDLE_MIN_MS, IDLE_TICK_MS, IDLE_VERDICT, LATE_MIN_MS, STREAM_ANNOUNCEMENT, STREAM_SIGNAL, STREAM_STATUS,
    heldMarketOpen, idleVerdict, lateTimeText, nextStreamAnnouncement, nextStreamStatus, streamIdleTimeoutMs, streamLateAfterMs,
} from './streamStatus.js';

const { CONNECTED, LATE, RECONNECTING, DISCONNECTED } = STREAM_STATUS;
const { OPEN, LOST, STOP, FRESH } = STREAM_SIGNAL;

test('상태는 연결됨·값이 늦음·재연결 중·끊김 넷뿐이다', () => {
    assert.deepEqual(Object.values(STREAM_STATUS).sort(), ['connected', 'disconnected', 'late', 'reconnecting']);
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
    [OPEN, STREAM_SIGNAL.LATE, FRESH, LOST, STOP, 'unknown'].forEach((signal) => assert.equal(nextStreamStatus(DISCONNECTED, signal), DISCONNECTED));
});

test('값이 늦음은 연결됨에서만 되고, 대시보드를 받거나 새로 열리면 연결됨, 끊기면 재연결 중이다', () => {
    assert.equal(nextStreamStatus(CONNECTED, STREAM_SIGNAL.LATE), LATE);
    assert.equal(nextStreamStatus(RECONNECTING, STREAM_SIGNAL.LATE), RECONNECTING);
    assert.equal(nextStreamStatus(LATE, FRESH), CONNECTED);
    assert.equal(nextStreamStatus(LATE, OPEN), CONNECTED);
    assert.equal(nextStreamStatus(LATE, LOST), RECONNECTING);
    assert.equal(nextStreamStatus(RECONNECTING, FRESH), RECONNECTING);
});

test('모르는 일은 상태를 바꾸지 않는다', () => {
    assert.equal(nextStreamStatus(CONNECTED, 'unknown'), CONNECTED);
});

test('처음 붙는 동안과 처음 연결됐을 때는 알리지 않는다', () => {
    assert.equal(nextStreamAnnouncement('', RECONNECTING, RECONNECTING), '');
    assert.equal(nextStreamAnnouncement('', RECONNECTING, CONNECTED), '');
    /* 다시 로그인해 새로 붙는 길(알림 칸은 비어 있다) */
    assert.equal(nextStreamAnnouncement('', DISCONNECTED, RECONNECTING), '');
});

test('끊기면 끊겼다고, 그 뒤 다시 붙는 동안과 붙었을 때 이어서 알린다', () => {
    const off = nextStreamAnnouncement('', CONNECTED, DISCONNECTED);
    assert.equal(off, STREAM_ANNOUNCEMENT.DISCONNECTED);
    assert.equal(nextStreamAnnouncement('', RECONNECTING, DISCONNECTED), STREAM_ANNOUNCEMENT.DISCONNECTED);
    const retrying = nextStreamAnnouncement(off, DISCONNECTED, RECONNECTING);
    assert.equal(retrying, STREAM_ANNOUNCEMENT.RECONNECTING);
    assert.equal(nextStreamAnnouncement(retrying, RECONNECTING, CONNECTED), STREAM_ANNOUNCEMENT.RECONNECTED);
});

test('연결돼 있다가 끊겨 다시 붙는 중이면 알리고, 붙으면 다시 연결됐다고 알린다', () => {
    const retrying = nextStreamAnnouncement('', CONNECTED, RECONNECTING);
    assert.equal(retrying, STREAM_ANNOUNCEMENT.RECONNECTING);
    const back = nextStreamAnnouncement(retrying, RECONNECTING, CONNECTED);
    assert.equal(back, STREAM_ANNOUNCEMENT.RECONNECTED);
    assert.equal(nextStreamAnnouncement(back, CONNECTED, RECONNECTING), STREAM_ANNOUNCEMENT.RECONNECTING);
});

test('값이 늦어지면 한 번 알리고, 다시 오면 다시 받는다고, 그대로 끊기면 다시 연결하는 중이라고 알린다', () => {
    const late = nextStreamAnnouncement('', CONNECTED, LATE);
    assert.equal(late, '값이 늦어지고 있어요');
    assert.equal(nextStreamAnnouncement(late, LATE, LATE), late);
    assert.equal(nextStreamAnnouncement(late, LATE, CONNECTED), STREAM_ANNOUNCEMENT.FRESH);
    assert.equal(nextStreamAnnouncement(late, LATE, RECONNECTING), STREAM_ANNOUNCEMENT.RECONNECTING);
});

test('상태가 그대로면 알림 글도 그대로라 되풀이해 읽히지 않는다', () => {
    [CONNECTED, RECONNECTING, DISCONNECTED].forEach((status) => {
        assert.equal(nextStreamAnnouncement('앞의 글', status, status), '앞의 글');
    });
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

test('대시보드는 갱신 주기의 3배, 적어도 60초 동안 안 와야 늦은 것이다. 두 시장이 모두 닫히면 서버의 60초 회차로 센다', () => {
    const market = (KR, US) => ({ KR: { state: KR }, US: { state: US } });
    assert.equal(LATE_MIN_MS, 60000);
    assert.deepEqual([5, 10, 30, 60, 300].map((s) => streamLateAfterMs(s, null)), [60000, 60000, 90000, 180000, 900000]);
    assert.equal(streamLateAfterMs(5, market('OPEN', 'CLOSED')), 60000);
    assert.equal(streamLateAfterMs(5, market('CLOSED', 'CLOSED')), 180000);
    assert.equal(streamLateAfterMs(300, market('CLOSED', 'CLOSED')), 900000);
});

test('가진 종목이 있는 시장이 하나라도 열려 있어야 열린 것이다. 모르는 값과 없는 값은 닫힌 것으로 본다', () => {
    const held = (currencies, KR, US) => ({ positions: currencies.map((currency) => ({ currency })), marketState: { KR: { state: KR }, US: { state: US } } });
    assert.equal(heldMarketOpen(held(['KRW'], 'OPEN', 'CLOSED')), true);
    assert.equal(heldMarketOpen(held(['KRW'], 'CLOSED', 'OPEN')), false);
    assert.equal(heldMarketOpen(held(['KRW', 'USD'], 'CLOSED', 'OPEN')), true);
    assert.equal(heldMarketOpen(held([], 'OPEN', 'OPEN')), false);
    assert.equal(heldMarketOpen(held(['KRW', 'JPY'], '지어낸 값', 'OPEN')), false);
    for (const marketState of [undefined, null, {}]) assert.equal(heldMarketOpen({ positions: [{ currency: 'KRW' }], marketState }), false);
    assert.equal(heldMarketOpen(null), false);
});

test('시세가 얹힌 동안의 늦음 글은 잔고를 읽은 시각이라고 밝히고, 아니면 받은 글 그대로다', () => {
    const at = new Date(2026, 0, 5, 14, 5, 9);
    assert.equal(lateTimeText(at, '오후 02:05:09', true), '잔고 14:05');
    assert.equal(lateTimeText(at, '오후 02:05:09', false), '오후 02:05:09');
    assert.equal(lateTimeText(null, '', true), '');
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
