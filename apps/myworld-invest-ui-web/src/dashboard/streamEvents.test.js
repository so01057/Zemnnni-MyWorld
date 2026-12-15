import { test } from 'node:test';
import assert from 'node:assert/strict';
import { errorNoticeLayout, failedBrokersOf, parseStreamError } from './streamEvents.js';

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

const ALL_FAILED = { code: 'ALL_BROKERS_FAILED', message: '등록된 증권사 계좌를 하나도 불러오지 못했습니다.' };
const FAILED = [{ keyId: 'k1', brokerCode: 'KIS', accountNickname: '주계좌', reason: 'DECRYPT_FAILED', message: '키를 다시 등록해 주세요.' }];

test('모든 계좌 실패에 실패 목록이 있으면 배너 없이 문구를 목록 제목으로 올린다', () => {
    assert.deepEqual(errorNoticeLayout(ALL_FAILED, FAILED, true), { showBanner: false, noticeTitle: ALL_FAILED.message });
});

test('모든 계좌 실패라도 실패 목록이 비면 배너를 그린다', () => {
    assert.deepEqual(errorNoticeLayout(ALL_FAILED, [], true), { showBanner: true, noticeTitle: null });
});

test('다른 code의 오류는 배너를 그리고 목록은 기본 제목을 쓴다', () => {
    const err = { code: 'DASHBOARD_FAILED', message: '자산 정보를 불러오지 못했습니다.' };
    assert.deepEqual(errorNoticeLayout(err, FAILED, true), { showBanner: true, noticeTitle: null });
});

test('스트림 오류가 없으면 배너 없이 기본 제목을 쓴다', () => {
    assert.deepEqual(errorNoticeLayout(null, FAILED, true), { showBanner: false, noticeTitle: null });
});
