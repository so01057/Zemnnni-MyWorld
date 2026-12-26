import { test } from 'node:test';
import assert from 'node:assert/strict';
import { cleanPlace, placeQuery, placeResults, placeView, samePlace, searchFailure, searchOutcome, NO_QUERY_TEXT, SEARCH_FAILED_TEXT, SEARCH_UNAVAILABLE_TEXT,
  editManualPlace, emptyManualPlace, isManualPlace, joinLines, manualFromPlace, manualPlaceErrors, manualPlaceName, manualPlaceValue, parseShareText,
  manualNotice, nameEnterAction } from './place.js';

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
  assert.deepEqual(searchOutcome('noQuery'), { status: NO_QUERY_TEXT, warning: NO_QUERY_TEXT, focus: 'query' });
  assert.deepEqual(searchOutcome('failed'), { status: SEARCH_FAILED_TEXT, warning: SEARCH_FAILED_TEXT, focus: 'find' });
  assert.equal(searchOutcome('failed', { hasPlace: true }).focus, 'change');
  assert.equal(searchOutcome('results', { count: 0 }).focus, 'find');
  assert.equal(searchOutcome('results', { count: 0, hasPlace: true }).focus, 'change');
  assert.equal(searchOutcome('results', { count: 3 }).focus, 'result');
  assert.deepEqual(searchOutcome('unavailable'), { status: SEARCH_UNAVAILABLE_TEXT, warning: '', focus: 'address' });
  assert.equal(searchOutcome('unavailable', { hasPlace: true }).focus, 'clear');
});

test('검색 안내는 위치를 직접 적으라고 하지 않고 장소 없이도 저장된다고 말한다(T-40an)', () => {
  for (const text of [SEARCH_UNAVAILABLE_TEXT, SEARCH_FAILED_TEXT]) {
    assert.ok(text.includes('장소 없이도 저장돼요'), text);
    assert.ok(text.includes('직접 넣'), text);
    assert.ok(!text.includes('직접 적'), text);
  }
});

const SHARE = '[네이버 지도]\n지어낸 국수집\n지어낸시 지어낸로 1 2층\nhttps://example.com/fake-share';

test('공유 글 나누기: 머리줄을 버리고 이름·주소·https 링크', () => {
  assert.deepEqual(parseShareText(SHARE), { name: '지어낸 국수집', address: '지어낸시 지어낸로 1 2층', link: 'https://example.com/fake-share', split: true });
  assert.deepEqual(parseShareText('[네이버지도]\r\n지어낸 국수집\r\n지어낸시 지어낸로 1\r\n'), { name: '지어낸 국수집', address: '지어낸시 지어낸로 1', link: '', split: true });
});

test('공유 글 나누기: 줄이 모자라거나 다른 글이면 null, 줄을 이어 쓴다', () => {
  assert.equal(parseShareText('[네이버 지도]\n지어낸 국수집'), null);
  assert.equal(parseShareText('[네이버 지도]\n지어낸 국수집\nhttps://example.com/x'), null);
  assert.equal(parseShareText('[네이버 지도]\n지어낸 국수집\n지어낸로 1\nhttp://example.com/x'), null);
  assert.equal(parseShareText('지어낸시 지어낸로 1\n2층'), null);
  assert.equal(joinLines('지어낸시 지어낸로 1\r\n\n 2층 '), '지어낸시 지어낸로 1 2층');
});

test('직접 넣기 이름은 고치기 전까지 가게 이름을 따라간다', () => {
  const manual = emptyManualPlace();
  assert.equal(manualPlaceName(manual, '지어낸 국수'), '지어낸 국수');
  assert.equal(manualPlaceName(manual, '지어낸 만두'), '지어낸 만두');
  assert.equal(manualPlaceName(editManualPlace(manual, { name: '지어낸 분점' }), '지어낸 만두'), '지어낸 분점');
});

test('직접 넣기 검사: 빈 주소, 200자·100자 넘음(코드 포인트)', () => {
  const at = (change, store = '지어낸 국수') => manualPlaceErrors({ ...emptyManualPlace(), ...change }, store);
  assert.deepEqual(at({ address: '  ' }), { placeAddress: '주소를 적어 주세요.' });
  assert.deepEqual(at({ address: '😀'.repeat(200) }), {});
  assert.equal(at({ address: '가'.repeat(201) }).placeAddress, '주소는 200자까지예요.');
  assert.equal(at({ address: '주소' }, '').placeName, '가게 이름을 적어 주세요.');
  assert.equal(at({ address: '주소', name: '가'.repeat(101) }).placeName, '가게 이름은 100자까지예요.');
});

test('직접 넣은 장소: roadAddress에 주소, 나머지는 빈 글자. 좌표가 모두 비면 직접 넣은 것', () => {
  const value = manualPlaceValue({ ...emptyManualPlace(), address: ' 지어낸로 1\t2층 ' }, ' 지어낸 국수 ');
  assert.deepEqual(value, { name: '지어낸 국수', category: '', address: '', roadAddress: '지어낸로 1 2층', mapx: '', mapy: '', link: '' });
  assert.equal(isManualPlace(value), true);
  assert.equal(isManualPlace(place), false);
  assert.equal(isManualPlace(null), false);
});

test('저장 전 글 표시와 링크: 글이 있으면 pending, 주소를 지우면 링크도 뺀다', () => {
  const typed = editManualPlace(emptyManualPlace(), parseShareText(SHARE));
  assert.equal(typed.pending, true);
  const cleared = editManualPlace(typed, { address: '', name: null });
  assert.deepEqual([cleared.pending, cleared.link], [false, '']);
  assert.equal(editManualPlace(manualFromPlace({ name: 'a', roadAddress: 'b' }, 'a'), { address: '' }).pending, true);
});

test('고치기는 칸을 채운다. 이름이 가게 이름과 같으면 계속 따라간다', () => {
  const value = manualPlaceValue({ ...emptyManualPlace(), address: '지어낸로 1', link: 'https://example.com/x' }, '지어낸 국수');
  assert.deepEqual(manualFromPlace(value, '지어낸 국수'), { name: null, address: '지어낸로 1', link: 'https://example.com/x', split: false, editing: true, pending: true });
  assert.equal(manualFromPlace(value, '다른 이름').name, '지어낸 국수');
});

test('공유 글 안내: 나눔과 링크를 함께 보이고, 이름·주소를 고치면 나눔 안내는 사라진다', () => {
  const shared = editManualPlace(emptyManualPlace(), parseShareText(SHARE));
  assert.equal(manualNotice(shared), '이름과 주소를 나눠 넣었어요. 지도 링크도 함께 담았어요.');
  const unlinked = editManualPlace(shared, { link: '' });
  assert.equal(manualNotice(unlinked), '이름과 주소를 나눠 넣었어요.');
  assert.deepEqual([unlinked.address, unlinked.pending], [shared.address, true]);
  assert.equal(manualNotice(editManualPlace(shared, { address: '지어낸로 2' })), '지도 링크도 함께 담았어요.');
  assert.equal(manualNotice(emptyManualPlace()), '');
});

test('이름 칸의 Enter: 주소가 비었으면 주소 칸으로, 있으면 넣기', () => {
  assert.equal(nameEnterAction(emptyManualPlace()), 'address');
  assert.equal(nameEnterAction({ ...emptyManualPlace(), address: '  ' }), 'address');
  assert.equal(nameEnterAction({ ...emptyManualPlace(), address: '지어낸로 1' }), 'submit');
});
