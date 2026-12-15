import { test } from 'node:test';
import assert from 'node:assert/strict';
import { failedBrokersOf, parseStreamError } from './streamEvents.js';

test('서버가 보낸 event:error는 code와 message를 그대로 돌려준다', () => {
    const event = { data: JSON.stringify({ code: 'ALL_BROKERS_FAILED', message: '등록된 증권사 계좌를 하나도 불러오지 못했습니다.' }) };
    assert.deepEqual(parseStreamError(event), { code: 'ALL_BROKERS_FAILED', message: '등록된 증권사 계좌를 하나도 불러오지 못했습니다.' });
});

test('연결 자체의 오류(data 없음)는 서버 오류가 아니다', () => {
    assert.equal(parseStreamError({}), null);
    assert.equal(parseStreamError({ data: '' }), null);
    assert.equal(parseStreamError(undefined), null);
});

test('JSON이 아니거나 message가 없는 data는 무시한다', () => {
    assert.equal(parseStreamError({ data: 'not json' }), null);
    assert.equal(parseStreamError({ data: JSON.stringify({ code: 'DASHBOARD_FAILED' }) }), null);
    assert.equal(parseStreamError({ data: 'null' }), null);
});

test('failedBrokers는 배열일 때만 그대로, 아니면 빈 배열', () => {
    const fails = [{ keyId: 'k1', accountNickname: '주계좌', brokerCode: 'KIS', reason: 'API_FAILED', message: 'x' }];
    assert.deepEqual(failedBrokersOf({ failedBrokers: fails }), fails);
    assert.deepEqual(failedBrokersOf({}), []);
    assert.deepEqual(failedBrokersOf(null), []);
});
