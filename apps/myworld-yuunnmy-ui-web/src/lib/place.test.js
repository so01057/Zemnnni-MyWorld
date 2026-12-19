import { test } from 'node:test';
import assert from 'node:assert/strict';
import { cleanPlace, placeQuery, placeResults, placeView, samePlace, searchFailure, searchOutcome, NO_QUERY_TEXT, SEARCH_FAILED_TEXT, SEARCH_UNAVAILABLE_TEXT } from './place.js';

const place = {
  name: '지어낸 국수집', category: '음식점>국수', address: '지어낸시 지어낸동 1-1', roadAddress: '지어낸시 지어낸로 1',
  mapx: '1270000000', mapy: '375000000', link: 'https://example.com/fake-place',
};

test('검색어는 가게 이름(공백 정리), 비었거나 50자를 넘으면 null', () => {
  assert.equal(placeQuery('  지어낸   국수집 '), '지어낸 국수집');
  assert.equal(placeQuery(''), null);
  assert.equal(placeQuery('가'.repeat(51)), null);
  assert.equal(placeQuery('😀'.repeat(50)), '😀'.repeat(50));
});

test('검색 실패 갈래: 503 REVIEW030만 숨김, 나머지는 안내', () => {
  assert.equal(searchFailure({ code: 'REVIEW030', status: 503 }), 'unavailable');
  assert.equal(searchFailure({ code: 'REVIEW031', status: 502 }), 'failed');
  assert.equal(searchFailure({ code: 'REVIEW032', status: 429 }), 'failed');
  assert.equal(searchFailure(new TypeError('network')), 'failed');
});

test('보낼 값은 알려진 칸만, 이름이 없으면 null', () => {
  assert.deepEqual(cleanPlace({ ...place, description: 'x', telephone: '000' }), place);
  assert.equal(cleanPlace({ name: ' ' }), null);
  assert.equal(cleanPlace(null), null);
  assert.equal(cleanPlace({ name: 'a' }).link, '');
  assert.equal(samePlace(null, undefined), true);
  assert.equal(samePlace(place, { ...place, link: '' }), false);
});

test('결과는 5개까지, 이름 없는 것은 뺀다', () => {
  const list = [...Array.from({ length: 6 }, (_, i) => ({ ...place, name: `가게${i}` })), { name: '' }];
  assert.equal(placeResults(list).length, 5);
  assert.deepEqual(placeResults({ not: 'array' }), []);
});

test('카드 값: 도로명 주소 먼저, 링크는 http·https만, 태그는 글 그대로', () => {
  assert.deepEqual(placeView(place), { name: '지어낸 국수집', category: '음식점>국수', address: '지어낸시 지어낸로 1', href: 'https://example.com/fake-place' });
  assert.equal(placeView({ ...place, roadAddress: '' }).address, '지어낸시 지어낸동 1-1');
  assert.equal(placeView({ ...place, link: 'javascript:alert(1)' }).href, null);
  assert.equal(placeView({ ...place, name: '<b>국수</b>' }).name, '<b>국수</b>');
  assert.equal(placeView({ type: 'place', name: '가게', address: '주소', link: '' }).address, '주소');
  assert.equal(placeView(null), null);
});

test('찾기 뒤 알림 글과 포커스: 실패·이름 없음은 알림 칸으로 읽히고, 포커스는 남은 버튼이나 다음 칸으로', () => {
  assert.deepEqual(searchOutcome('noQuery'), { status: NO_QUERY_TEXT, warning: NO_QUERY_TEXT, focus: 'storeName' });
  assert.deepEqual(searchOutcome('failed'), { status: SEARCH_FAILED_TEXT, warning: SEARCH_FAILED_TEXT, focus: 'find' });
  assert.equal(searchOutcome('failed', { hasPlace: true }).focus, 'change');
  assert.equal(searchOutcome('results', { count: 0 }).focus, 'find');
  assert.equal(searchOutcome('results', { count: 0, hasPlace: true }).focus, 'change');
  assert.equal(searchOutcome('results', { count: 3 }).focus, 'result');
  assert.deepEqual(searchOutcome('unavailable'), { status: SEARCH_UNAVAILABLE_TEXT, warning: '', focus: 'next' });
  assert.equal(searchOutcome('unavailable', { hasPlace: true }).focus, 'clear');
});

test('검색 안내는 위치를 직접 적으라고 하지 않고 장소 없이도 저장된다고 말한다(T-40an)', () => {
  for (const text of [SEARCH_UNAVAILABLE_TEXT, SEARCH_FAILED_TEXT]) {
    assert.ok(text.includes('지도 장소 없이도 저장돼요'), text);
    assert.ok(!text.includes('직접 적'), text);
  }
});
