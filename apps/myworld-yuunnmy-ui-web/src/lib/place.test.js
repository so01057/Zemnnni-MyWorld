import { test } from 'node:test';
import assert from 'node:assert/strict';
import { cleanPlace, placeQuery, placeResults, placeView, samePlace, searchFailure, searchOutcome, NO_QUERY_TEXT, SEARCH_FAILED_TEXT, SEARCH_UNAVAILABLE_TEXT,
  editManualPlace, emptyManualPlace, isManualPlace, joinLines, manualFromPlace, manualPlaceErrors, manualPlaceName, manualPlaceValue, parseShareText,
  manualNotice, nameEnterAction, hasManualText, manualLink, manualAfterPlaceChange, isUnsplitShare, placeSaveNotice, followStoreName, undoManualPlace } from './place.js';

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

const SHARE = '[네이버 지도]\n지어낸 국수집\n지어낸시 지어낸로 1 2층\nhttps://naver.me/fake-share';

test('공유 글 나누기: 머리줄을 버리고 이름·주소·https 링크', () => {
  assert.deepEqual(parseShareText(SHARE), { name: '지어낸 국수집', address: '지어낸시 지어낸로 1 2층', link: 'https://naver.me/fake-share', split: true });
  assert.deepEqual(parseShareText('[네이버지도]\r\n지어낸 국수집\r\n지어낸시 지어낸로 1\r\n'), { name: '지어낸 국수집', address: '지어낸시 지어낸로 1', link: '', split: true });
});

test('공유 글 나누기: 줄이 모자라거나 다른 글이면 null, 줄을 이어 쓴다', () => {
  assert.equal(parseShareText('[네이버 지도]\n지어낸 국수집'), null);
  assert.equal(parseShareText('[네이버 지도]\n지어낸 국수집\nhttps://example.com/x'), null);
  for (const third of ['02-000-0000', '영업시간 11:00', 'https://naver.me/fake-share', '매일 문 열어요']) {
    assert.equal(parseShareText(`[네이버 지도]\n지어낸 국수집\n${third}`), null, third);
  }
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

test('저장 전 글 표시와 링크: 글이 있으면 있음, 주소를 지우면 링크도 뺀다', () => {
  const typed = editManualPlace(emptyManualPlace(), parseShareText(SHARE));
  assert.equal(hasManualText(typed), true);
  const cleared = editManualPlace(typed, { address: '', name: null });
  assert.deepEqual([hasManualText(cleared), manualLink(cleared)], [false, '']);
  assert.equal(hasManualText(editManualPlace(manualFromPlace({ name: 'a', roadAddress: 'b' }, 'a'), { address: '' })), true);
});

test('고치기는 칸을 채운다. 이름이 가게 이름과 같으면 계속 따라간다', () => {
  const value = manualPlaceValue({ ...emptyManualPlace(), address: '지어낸로 1', link: 'https://example.com/x', linkFor: '지어낸로 1' }, '지어낸 국수');
  assert.deepEqual(manualFromPlace(value, '지어낸 국수'), { name: null, address: '지어낸로 1', link: 'https://example.com/x', linkFor: '지어낸로 1', linkName: '지어낸 국수', split: false, editing: true, dropped: false, undo: null });
  assert.equal(manualFromPlace(value, '다른 이름').name, '지어낸 국수');
});

test('공유 글 안내: 나눔과 링크를 함께 보이고, 이름·주소를 고치면 나눔 안내는 사라진다', () => {
  const shared = editManualPlace(emptyManualPlace(), parseShareText(SHARE));
  assert.equal(manualNotice(shared), '이름과 주소를 나눠 넣었어요. 지도 링크도 함께 담았어요.');
  const unlinked = editManualPlace(shared, { link: '' });
  assert.equal(manualNotice(unlinked), '이름과 주소를 나눠 넣었어요.');
  assert.deepEqual([unlinked.address, hasManualText(unlinked)], [shared.address, true]);
  assert.equal(manualNotice(editManualPlace(shared, { address: `${shared.address}, 2호` })), '지도 링크도 함께 담았어요.');
  assert.equal(manualNotice(emptyManualPlace()), '');
});

test('이름 칸의 Enter: 주소가 비었으면 주소 칸으로, 있으면 넣기', () => {
  assert.equal(nameEnterAction(emptyManualPlace()), 'address');
  assert.equal(nameEnterAction({ ...emptyManualPlace(), address: '  ' }), 'address');
  assert.equal(nameEnterAction({ ...emptyManualPlace(), address: '지어낸로 1' }), 'submit');
});

test('지도 링크: 층·호를 이어 적으면 두고, 다른 주소로 바꾸면 뺀다', () => {
  const shared = editManualPlace(emptyManualPlace(), parseShareText(SHARE));
  const link = 'https://naver.me/fake-share';
  for (const more of [', 301호', ' 3층', '(별관)']) assert.equal(manualLink(editManualPlace(shared, { address: shared.address + more })), link, more);
  for (const address of ['지어낸시 다른로 9', `${shared.address}4`, '지어낸시 지어낸로']) {
    const changed = editManualPlace(shared, { address });
    assert.equal(manualLink(changed), '', address);
    assert.equal(manualPlaceValue(changed, '지어낸 국수').link, '');
  }
  const saved = manualPlaceValue(shared, '지어낸 국수');
  const editing = manualFromPlace(saved, '지어낸 국수');
  assert.equal(manualLink(editManualPlace(editing, { address: `${saved.roadAddress}, 2호` })), link);
  assert.equal(manualLink(editManualPlace(editing, { address: '지어낸시 다른로 9' })), '');
});

test('공유 글 링크는 https이고 naver.me·naver.com(하위 포함)만 담는다', () => {
  const at = (url) => parseShareText(`[네이버 지도]\n지어낸 국수집\n지어낸시 지어낸로 1\n${url}`).link;
  for (const ok of ['https://naver.me/fake', 'https://map.naver.com/fake', 'https://naver.com/fake']) assert.equal(at(ok), ok);
  for (const no of ['http://naver.me/fake', 'https://example.com/fake', 'https://fakenaver.com/x', 'https://naver.com.example.com/x', 'https://naver.com@example.com/x']) {
    assert.equal(at(no), '', no);
  }
});

test('지우기: 고치기를 연 채 지우면 칸을 비우고, 그 밖에는 적은 글을 남긴다', () => {
  const editing = manualFromPlace({ name: 'a', roadAddress: 'b' }, 'a');
  assert.deepEqual(manualAfterPlaceChange(editing, { cleared: true }), emptyManualPlace());
  const typed = editManualPlace(emptyManualPlace(), { address: '지어낸로 1' });
  assert.equal(manualAfterPlaceChange(typed, { cleared: true }).address, '지어낸로 1');
  assert.equal(manualAfterPlaceChange(editing, { cleared: false }).editing, false);
});

test('나누지 못한 공유 글: 머리말이나 링크가 주소에 남으면 알리고, 평범한 주소나 나눈 주소는 아니다', () => {
  const twoNames = '[네이버 지도]\n지어낸 국수집\n별관\n지어낸시 지어낸로 1\nhttps://naver.me/fake-share';
  assert.equal(parseShareText(twoNames), null);
  for (const text of [joinLines(twoNames), '[네이버지도] 지어낸 국수집 02-000-0000', '지어낸시 지어낸로 1 https://naver.me/fake-share']) {
    assert.equal(isUnsplitShare(text), true, text);
  }
  for (const text of ['', '지어낸시 지어낸로 1, 2층', joinLines('지어낸시 지어낸로 1\n2층'), '지어낸로 1 [별관]', parseShareText(SHARE).address]) {
    assert.equal(isUnsplitShare(text), false, text);
  }
});

test('저장 안내: 검색 길에서는 저장될 글을, 직접 넣기 길에서는 카드와 글 중 어느 쪽인지 보인다', () => {
  const at = (chosen, manualPlace, mode) => placeSaveNotice({ place: chosen, manualPlace, storeName: '지어낸 국수' }, mode);
  const typed = editManualPlace(emptyManualPlace(), { address: '지어낸로 1' });
  assert.equal(at(null, typed, 'search'), '저장하면 직접 넣기에 적은 장소가 들어가요: 지어낸 국수, 지어낸로 1');
  assert.match(at(null, editManualPlace(emptyManualPlace(), parseShareText(SHARE)), 'search'), /지어낸 국수집, .*\(지도 링크 포함\)$/);
  assert.match(at(null, editManualPlace(emptyManualPlace(), { name: '지어낸 분점' }), 'search'), /적다 만 글/);
  assert.equal(at(place, typed, 'search'), '');
  assert.equal(at(null, emptyManualPlace(), 'search'), '');
  assert.equal(at(null, typed, 'manual'), '');
  assert.equal(at(place, typed, 'manual'), '저장하면 위 장소 대신 아래에 적은 주소가 들어가요.');
  assert.match(at(place, emptyManualPlace(), 'manual'), /^저장하면 위 장소가 들어가요\./);
  assert.match(at(place, editManualPlace(typed, { address: '', name: '지어낸 분점' }), 'manual'), /바르게 채워/);
  const saved = manualPlaceValue(typed, '지어낸 국수');
  assert.equal(at(saved, emptyManualPlace(), 'manual'), '');
  assert.equal(at(saved, manualFromPlace(saved, '지어낸 국수'), 'manual'), '저장하면 위 장소 대신 아래에 적은 주소가 들어가요.');
});

test('검색 길에서 지우기: 적은 글은 남지만 저장에 쓰지 않고, 칸을 고치면 다시 쓴다', () => {
  const typed = editManualPlace(emptyManualPlace(), { address: '지어낸로 1' });
  const dropped = manualAfterPlaceChange(typed, { cleared: true, mode: 'search' });
  assert.deepEqual([dropped.address, dropped.dropped], ['지어낸로 1', true]);
  assert.equal(editManualPlace(dropped, { name: null }).dropped, true);
  assert.equal(editManualPlace(dropped, { address: '지어낸로 2' }).dropped, false);
  assert.equal(manualAfterPlaceChange(typed, { cleared: true, mode: 'manual' }).dropped, false);
  assert.deepEqual(manualAfterPlaceChange(emptyManualPlace(), { cleared: true, mode: 'search' }), emptyManualPlace());
});

/* ── 되돌리기(T-128b) ── */
const LINK = 'https://naver.me/fake-share';
const pasted = () => editManualPlace(emptyManualPlace(), parseShareText(SHARE), '');

test('이름을 바꾸면 지도 링크를 빼고, 되돌리면 새 이름은 두고 링크만 돌아온다', () => {
  const shared = pasted();
  assert.equal(shared.undo, null);
  const renamed = editManualPlace(shared, { name: '지어낸 다른 가게' }, '');
  assert.equal(manualLink(renamed, ''), '');
  assert.equal(manualPlaceValue(renamed, '').link, '');
  assert.equal(manualNotice(renamed, ''), '이름을 바꿔 지도 링크를 뺐어요.');
  const undone = undoManualPlace(renamed, '');
  assert.deepEqual([undone.name, undone.address, manualLink(undone, ''), undone.undo], ['지어낸 다른 가게', shared.address, LINK, null]);
});

test('이름을 원래대로 적거나 띄어쓰기·대소문자만 바꾸면 링크가 남는다', () => {
  const shared = editManualPlace(pasted(), { name: 'Fake Noodle' }, '');
  const linked = undoManualPlace(shared, '');
  for (const name of ['fakenoodle', 'FAKE  NOODLE']) {
    const same = editManualPlace(linked, { name }, '');
    assert.deepEqual([manualLink(same, ''), same.undo], [LINK, null], name);
  }
  const back = editManualPlace(editManualPlace(linked, { name: '다른 이름' }, ''), { name: 'Fake Noodle' }, '');
  assert.deepEqual([manualLink(back, ''), back.undo], [LINK, null]);
});

test('이름을 이어 고치는 동안 되돌리기가 남고, 주소를 고치면 사라진다', () => {
  const typing = editManualPlace(editManualPlace(pasted(), { name: '가' }, ''), { name: '가나' }, '');
  assert.deepEqual(typing.undo, { kind: 'name' });
  assert.equal(editManualPlace(typing, { address: '지어낸로 9' }, '').undo, null);
});

test('따라가던 가게 이름이 바뀌어도 링크를 빼고 되돌리기를 둔다', () => {
  const from = manualFromPlace({ name: '지어낸 국수', roadAddress: '지어낸로 1', link: LINK }, '지어낸 국수');
  assert.equal(from.name, null);
  const after = followStoreName(from, '지어낸 국수', '지어낸 만두');
  assert.deepEqual([manualLink(after, '지어낸 만두'), after.undo], ['', { kind: 'name' }]);
  assert.equal(manualLink(undoManualPlace(after, '지어낸 만두'), '지어낸 만두'), LINK);
});

test('적은 칸에 붙인 공유 글은 붙이기 전으로 되돌리고, 빈 칸이면 되돌리기가 없다', () => {
  assert.equal(pasted().undo, null);
  const before = editManualPlace(emptyManualPlace(), { name: '먼저 적은 이름', address: '지어낸로 9' }, '');
  const after = editManualPlace(before, parseShareText(SHARE), '');
  assert.equal(after.undo.kind, 'share');
  const undone = undoManualPlace(after, '');
  assert.deepEqual([undone.name, undone.address, undone.link, undone.split, undone.undo], ['먼저 적은 이름', '지어낸로 9', '', false, null]);
});
