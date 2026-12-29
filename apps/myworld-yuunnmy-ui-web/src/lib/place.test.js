import { test } from 'node:test';
import assert from 'node:assert/strict';
import { cleanPlace, placeQuery, placeResults, placeView, samePlace, searchOutcome, noQueryText, dropsSpot, isLostPlace, settledManual, ADDRESS_OFF_TEXT, NAME_OFF_TEXT, NO_ADDRESS_TEXT, NO_NAME_TEXT, TRY_ADDRESS_TEXT,
  queryLabel, searchHint, addressBase, addressPlace, addressResults, findPlaces, isAddressPlace, isEditablePlace, looksLikeAddress, manualFromAddress, placeMapHref, placeToSave, usesManualText, SEARCH_FAILED_TEXT, SEARCH_UNAVAILABLE_TEXT,
  editManualPlace, emptyManualPlace, isManualPlace, joinLines, manualFromPlace, manualPlaceErrors, manualPlaceName, manualPlaceValue, parseShareText,
  manualNotice, nameEnterAction, hasManualText, manualLink, manualAfterPlaceChange, spotDroppingText, spotLostText, isUnsplitShare, placeSaveNotice, followStoreName, undoManualPlace } from './place.js';

const place = {
  name: '지어낸 국수집', category: '음식점>국수', address: '지어낸시 지어낸동 1-1', roadAddress: '지어낸시 지어낸로 1',
  mapx: '1270000000', mapy: '375000000', link: 'https://example.com/fake-place',
};

test('검색 칸의 글은 한 줄로 정리하고, 비었거나 100자를 넘으면 null', () => {
  assert.equal(placeQuery('  지어낸   국수집 '), '지어낸 국수집');
  assert.equal(placeQuery(''), null);
  assert.equal(placeQuery('가'.repeat(101)), null);
  assert.equal(placeQuery('😀'.repeat(100)), '😀'.repeat(100));
});

const FOUND = { address: '지어낸시 지어낸동 1-1', roadAddress: '지어낸시 지어낸로 1', building: '지어낸빌딩', mapx: '127.0000001', mapy: '37.5000001' };
const off = (code, status = 503) => Object.assign(new Error(code), { code, status });
/* 지어낸 서버. 값이 오류면 던진다. 부른 차례를 calls에 남긴다 */
function server({ name = [], address = [] }) {
  const calls = [];
  const answer = (way, value) => async (query) => {
    calls.push([way, query]);
    if (value instanceof Error) throw value;
    return value;
  };
  return { calls, places: answer('name', name), placesByAddress: answer('address', address) };
}
const ways = (s) => s.calls.map(([way]) => way);

test('이름과 주소 가르기', () => {
  for (const text of ['지어낸로 12', '지어낸시 지어낸구 새빛로12길 5', '지어낸동 12-3', '지어낸읍 지어낸리 산 1', '지어낸로 3길 카페']) assert.equal(looksLikeAddress(text), true, text);
  for (const text of ['지어낸 국수집', '지어낸 국수 2호점', '1999 카페', '지어낸로 국수']) assert.equal(looksLikeAddress(text), false, text);
});

test('찾기: 이름은 가게 검색, 주소는 주소 검색만 부른다', async () => {
  const byName = server({ name: [place] });
  assert.deepEqual(await findPlaces('지어낸 국수집', byName), { kind: 'results', way: 'name', results: [place], off: {} });
  assert.deepEqual(byName.calls, [['name', '지어낸 국수집']]);
  const byAddress = server({ address: [FOUND] });
  assert.deepEqual(await findPlaces('지어낸로 1', byAddress), { kind: 'results', way: 'address', results: [FOUND], off: {} });
  assert.deepEqual(byAddress.calls, [['address', '지어낸로 1']]);
});

test('찾기: 잘못 갈라 결과가 없으면 다른 쪽을 한 번 더 부른다', async () => {
  const store = server({ name: [place] });
  assert.equal((await findPlaces('지어낸로 3길 카페', store)).way, 'name');
  assert.deepEqual(ways(store), ['address', 'name']);
  const road = server({ address: [FOUND] });
  assert.equal((await findPlaces('지어낸시 지어낸빌딩', road)).way, 'address');
  assert.deepEqual(ways(road), ['name', 'address']);
  /* 50자를 넘는 글은 가게 이름일 수 없다 */
  const long = server({});
  assert.equal((await findPlaces('가'.repeat(51), long)).text, NO_ADDRESS_TEXT);
  assert.deepEqual(ways(long), ['address']);
});

test('찾기: 결과가 없으면 이름은 주소로 찾아 보라고, 주소는 번호까지 적으라고 하며 직접 넣기 단추를 둔다', async () => {
  const pick = ({ kind, text, manual }) => [kind, text, manual];
  assert.deepEqual(pick(await findPlaces('지어낸 국수집', server({}))), ['empty', TRY_ADDRESS_TEXT, false]);
  assert.deepEqual(pick(await findPlaces('지어낸로 1', server({}))), ['empty', NO_ADDRESS_TEXT, true]);
});

test('찾기: 503은 키가 없는 쪽만 끄고 다른 쪽은 그대로 된다', async () => {
  const noMap = server({ name: [place], address: off('REVIEW048') });
  const first = await findPlaces('지어낸로 3길 카페', noMap);
  assert.deepEqual([first.way, first.off], ['name', { address: true }]);
  await findPlaces('지어낸로 1', noMap, first.off);
  assert.deepEqual(ways(noMap), ['address', 'name', 'name']);
  assert.deepEqual([(await findPlaces('지어낸로 1', server({}), { address: true })).text, (await findPlaces('지어낸 국수집', server({}), { address: true })).text], [ADDRESS_OFF_TEXT, NO_NAME_TEXT]);

  const noSearch = await findPlaces('지어낸로 1', server({ name: off('REVIEW030'), address: [FOUND] }), { name: true });
  assert.equal(noSearch.way, 'address');
  const byName = await findPlaces('지어낸 국수집', server({ name: off('REVIEW030') }));
  assert.deepEqual([byName.kind, byName.text, byName.manual, byName.off], ['empty', NAME_OFF_TEXT, true, { name: true }]);
  const none = await findPlaces('지어낸 국수집', server({ name: off('REVIEW030'), address: off('REVIEW048') }));
  assert.deepEqual(none, { kind: 'unavailable', off: { name: true, address: true } });
});

test('검색 칸 이름: 켜진 쪽만 적는다', () => {
  assert.deepEqual([{}, { name: true }, { address: true }].map(queryLabel), ['가게 이름이나 주소', '주소', '가게 이름']);
});

test('찾기 안내: 꺼진 쪽 검색은 말하지 않는다', () => {
  for (const listed of [false, true]) {
    assert.match(searchHint({}, listed), /지점.*주소로/);
    assert.doesNotMatch(searchHint({ address: true }, listed), /주소/);
    assert.doesNotMatch(searchHint({ name: true }, listed), /가게 이름|지점/);
  }
});

test('찾기: 502·429·네트워크는 실패이고 다른 쪽을 부르지 않는다. 앞이 0개이고 두 번째가 실패해도 실패다', async () => {
  for (const err of [off('REVIEW031', 502), off('REVIEW032', 429), new TypeError('network')]) {
    const s = server({ address: err });
    assert.equal((await findPlaces('지어낸로 1', s)).kind, 'failed');
    assert.deepEqual(ways(s), ['address']);
    assert.equal((await findPlaces('지어낸 국수집', server({ name: err }))).kind, 'failed');
    for (const [query, second] of [['지어낸로 1', server({ name: err })], ['지어낸 국수집', server({ address: err })]]) {
      const found = await findPlaces(query, second);
      assert.deepEqual([found.kind, second.calls.length], ['failed', 2], query);
      const { warning, status } = searchOutcome(found);
      assert.deepEqual([warning, status], [SEARCH_FAILED_TEXT, SEARCH_FAILED_TEXT]);
      assert.match(warning, /잠시 뒤 다시/);
    }
  }
  /* 그사이 닫거나 골랐으면 더 부르지 않는다 */
  const s = server({});
  await findPlaces('지어낸 국수집', s, {}, () => s.calls.length === 0);
  assert.deepEqual(ways(s), ['name']);
});

test('주소 결과는 5개까지, 두 주소가 모두 빈 것은 뺀다', () => {
  assert.equal(addressResults([...Array(6).fill(FOUND), {}]).length, 5);
  assert.deepEqual(addressResults([{ building: '지어낸빌딩' }, null]), []);
  assert.deepEqual(addressResults({}), []);
  assert.deepEqual(addressResults([{ roadAddress: ' 지어낸로 1 ' }]), [{ address: '', roadAddress: '지어낸로 1', building: '', mapx: '', mapy: '' }]);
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

test('찾기 뒤 알림 글과 포커스: 결과가 없으면 검색 칸, 실패는 남은 버튼, 검색 길이 사라지면 다음 칸으로', () => {
  const blank = '가게 이름이나 주소를 적어 주세요(100자까지).';
  assert.deepEqual(searchOutcome({ kind: 'noQuery', off: {} }), { status: blank, warning: blank, focus: 'query' });
  assert.deepEqual(searchOutcome({ kind: 'failed' }), { status: SEARCH_FAILED_TEXT, warning: SEARCH_FAILED_TEXT, focus: 'find' });
  assert.equal(searchOutcome({ kind: 'failed' }, true).focus, 'change');
  assert.deepEqual(searchOutcome({ kind: 'empty', text: TRY_ADDRESS_TEXT }), { status: TRY_ADDRESS_TEXT, warning: '', focus: 'query' });
  assert.deepEqual(searchOutcome({ kind: 'results', way: 'name', results: [place] }), { status: '네이버에서 가게 1곳을 찾았어요.', warning: '', focus: 'result' });
  assert.equal(searchOutcome({ kind: 'results', way: 'address', results: [FOUND, FOUND] }).status, '네이버에서 주소 2개를 찾았어요.');
  assert.deepEqual(searchOutcome({ kind: 'unavailable' }), { status: SEARCH_UNAVAILABLE_TEXT, warning: '', focus: 'address' });
  assert.equal(searchOutcome({ kind: 'unavailable' }, true).focus, 'clear');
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
  assert.deepEqual(manualFromPlace(value, '지어낸 국수'), { name: null, address: '지어낸로 1', link: 'https://example.com/x', linkFor: '지어낸로 1', linkName: '지어낸 국수', split: false, editing: true, dropped: false, found: null, undo: null });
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
  /* 고치다가 다른 장소를 고르면 고치던 이름과 주소는 버린다. 좌표가 빠졌다는 표시도 함께 */
  const renamed = editManualPlace(manualFromPlace(addressPlace(FOUND, '지어낸 국수'), ''), { name: '고치던 이름', address: '지어낸로 9' }, '');
  assert.deepEqual(manualAfterPlaceChange(renamed, { cleared: false, mode: 'search' }), emptyManualPlace());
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

test('저장 안내: 고치다가 다시 찾기만 하고 고르지 않으면 위 장소가 들어간다고 알린다', () => {
  const before = addressPlace(FOUND, '지어낸 국수');
  const at = (change) => placeSaveNotice({ place: before, manualPlace: editManualPlace(manualFromPlace(before, '지어낸 국수'), change, '지어낸 국수'), storeName: '지어낸 국수' }, 'search');
  const notice = '저장하면 위 장소가 들어가요. 고치던 내용은 저장되지 않아요.';
  assert.deepEqual([at({ address: '지어낸로 9' }), at({ name: '고치던 이름' })], [notice, notice]);
  assert.deepEqual([at({}), at({ address: ` ${FOUND.roadAddress} ` })], ['', '']);
  assert.equal(placeSaveNotice({ place: before, manualPlace: emptyManualPlace(), storeName: '지어낸 국수' }, 'search'), '');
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

test('고른 주소: 이름은 받은 이름이고 건물 이름은 쓰지 않는다. 좌표가 있어도 고칠 수 있는 카드다', () => {
  const picked = addressPlace(FOUND, ' 지어낸 국수 ');
  assert.deepEqual(picked, { name: '지어낸 국수', category: '', address: FOUND.address, roadAddress: FOUND.roadAddress, mapx: FOUND.mapx, mapy: FOUND.mapy, link: '' });
  assert.deepEqual([isAddressPlace(picked), isManualPlace(picked), isEditablePlace(picked)], [true, false, true]);
  assert.deepEqual([isAddressPlace(place), isEditablePlace(place)], [false, false]);
  assert.equal(isEditablePlace(null), false);
  /* 고치기 없이 볼 때 남은 글은 저장에 쓰지 않는다 */
  assert.equal(usesManualText({ place: picked, manualPlace: { ...emptyManualPlace(), address: '지어낸로 9' } }, 'manual'), false);
});

test('vlog에서 이름 없이 고른 주소: 이름만 비어 있고, 적으면 좌표까지 들어간다', () => {
  const manual = manualFromAddress(FOUND, false);
  assert.deepEqual(Object.keys(manualPlaceErrors(manual, '', '장소 이름')), ['placeName']);
  assert.equal(placeToSave({ place: null, manualPlace: manual, storeName: '' }, 'manual'), null);
  const named = editManualPlace(manual, { name: '지어낸 책방' }, '');
  assert.deepEqual(manualPlaceValue(named, ''), addressPlace(FOUND, '지어낸 책방'));
});

test('좌표: 도로명이나 지번으로 시작하는 동안만 두고, 다른 주소가 되면 지번과 함께 비운다. 원래대로 적으면 돌아온다', () => {
  const manual = manualFromPlace(addressPlace(FOUND, '지어낸 국수'), '');
  const at = (address) => manualPlaceValue(editManualPlace(manual, { address }, ''), '');
  for (const address of ['지어낸시 지어낸로 1', '지어낸시 지어낸로 1 2층', '지어낸시 지어낸로 1, 201호', '지어낸시  지어낸로 1 (지어낸동)', '지어낸시 지어낸동 1-1 3층']) {
    assert.deepEqual([at(address).mapx, at(address).mapy, at(address).address], [FOUND.mapx, FOUND.mapy, FOUND.address], address);
  }
  for (const address of ['지어낸시 지어낸로 12', '지어낸시 지어낸로 1-2', '지어낸시 지어낸로 2, 2층', '지어낸시 지어낸동 1-12', '다른시 지어낸로 1', '지어낸시']) {
    assert.deepEqual([at(address).mapx, at(address).mapy, at(address).address, at(address).roadAddress], ['', '', '', address], address);
  }
  const back = editManualPlace(editManualPlace(manual, { address: '다른로 9' }, ''), { address: FOUND.roadAddress }, '');
  assert.equal(manualPlaceValue(back, '').mapx, FOUND.mapx);
  /* 이름만 바꾸면 자리는 그대로 */
  assert.equal(manualPlaceValue(editManualPlace(manual, { name: '다른 가게' }, ''), '').mapx, FOUND.mapx);
  /* 지번만 있는 결과를 그대로 두면 바뀐 것이 없다 */
  const jibun = addressPlace({ ...FOUND, roadAddress: '' }, '지어낸 국수');
  assert.equal(samePlace(manualPlaceValue(manualFromPlace(jibun, ''), ''), jibun), true);
});

/* 번호 뒤에 이어 적어도 자리가 같은 말. 도로명과 지번에 똑같이 쓴다 */
const DETAILS = ['', ' 2층', ', 2층', ' 지하 1층', ' 지하1층', ' 지하', ' B1층', ' 201호', ', 3층 301호', ' 3층, 301호', ' 3층301호', ' 101동 202호', ' 101동202호', ' 제2동 제101호', ' 가동 2호', ', 가동 301호', ' A동',
  ' (새빛동)', '(새빛동) 2층', ' (새빛동, 가상빌딩)', ' (나래로1가)', ' (새빛1동)', ' (가상리)', ' 가상빌딩', ', 가상빌딩', ' 가상 타워 별관', ' Fake Tower', ' 가상빌딩 2층', ' 가상빌딩 지하 1층 (새빛동)', ' 가상아파트 101동 202호 (새빛동, 가상단지)',
  ' 2F', ' 2f', ', 12F', ' B1', ' b1', ' B1F', ' b1f', ' 지하1층', ' 2F 201호', ' B1 2F', ' 101동202호', ' 가람대앞빌딩', ' 101동 B1', ' 상가동', ', 상가동 1층', ' 상가동1층', ' 상가동 101호'];
/* 다른 번호이거나 헷갈리는 말 */
const NOT_DETAILS = [' 번지 2호', ' 번지의 2', ' 번지의 2호', ' 번지 -2', ' 번지 5', ' 번지', ' 의 2', ' 의 2호', ' 산 5', ' 산 5호', ' 새빛동 5', ' 새빛동 산 5', ' 새빛동 5호', ' 새빛동', ', 새빛동 31', ' / 2', ' ~ 1', ' －1', ' － 1', ' －１', ' １', ' ㅡ 1', ' ㅡ 1호', ' .1', ' .1호',
  ' 다시 1', ' 다시 1호', ' 에서 112', ' 에서 2호', ' 번길 2호', ' 삼번길 2호', ' 새빛길 2호', ', 가상대로 9', ' -1', ' - 1', ' –1', ', -1', ' 번길 5', '번길 5', ' 9길 5', ' 길 5', '-1', '1', ' 5', ', 5', ' 2층 5', ' 101동 301', ' 301, 302호', ' 1~2층', ' 101-2호', ' 가상빌딩 5', ' 가상2차', ' (5)', ' (새빛동 5)', ' (새빛동', ' 및 2호', ' 맞은편', ' ①',
  ' B112F', ' B12F', ' 1F2F', ' B1B2', ' 2F201호', ' 101동B1', ' 뒷편', ' 앞건물', ' 뒷건물', ' 앞집', ' 옆집', ' 뒷집', ' 건너', ' 반대편', ' 주변', ' 앞쪽', ' 뒤쪽', ' 옆쪽', ' (앞건물)',
  ' 옆건물', ' 옆 건물', ' 바로옆', ' 뒤편', ' 뒤편에', ' 부근', ' 일대', ' 2F 31', ' B1 112', ' B1F 31', ' 상가동 31', ' 상가동31', ' 2F-1', ' B1-2', ' 112F', ' B112', ' F2', ' 2 F',
  /* 번호에 바로 붙인 층·호는 다른 번호다("1102층", "1101호") */
  '2층', '1호', '2F'];

test('좌표: 번호 뒤에 허용한 꼴만 이어지면 두고, 그 밖에는 모두 비운다(도로명과 지번)', () => {
  const rows = [['roadAddress', '가상대로 110'], ['roadAddress', '가상대로 110-3'], ['roadAddress', '가상대로 110 번길 5'], ['roadAddress', '새빛로12길 7'], ['address', '가상동 31'], ['address', '가상동 31-2'], ['address', '가상리 산 5'], ['address', '나래로1가 31']];
  for (const [field, base] of rows) {
    const from = `지어낸시 ${base}`;
    /* 이어 적은 채 저장했다가 다시 열어도 같다 */
    for (const saved of ['', ', 2층', ' 가상빌딩 101동 202호 (새빛동)']) {
      const found = { ...FOUND, roadAddress: '', address: '', [field]: from + saved };
      const manual = manualFromPlace(addressPlace(found, '지어낸 국수'), '');
      const at = (rest) => {
        const { address, mapx, mapy } = manualPlaceValue(editManualPlace(manual, { address: from + rest }, ''), '');
        return [address, mapx, mapy];
      };
      for (const rest of DETAILS) assert.deepEqual(at(rest), [found.address, found.mapx, found.mapy], `${from}${saved} → ${rest}`);
      for (const rest of NOT_DETAILS) assert.deepEqual(at(rest), ['', '', ''], `${from}${saved} → ${rest}`);
    }
  }
});

test('좌표: 번호 뒤가 허용하지 않는 꼴인 결과는 글이 같을 때만 둔다', () => {
  const manual = manualFromPlace(addressPlace({ ...FOUND, roadAddress: '지어낸시 가상대로 110 가상2차' }, '지어낸 국수'), '');
  const at = (address) => manualPlaceValue(editManualPlace(manual, { address }, ''), '').mapx;
  assert.deepEqual([at('지어낸시  가상대로 110 가상2차'), at('지어낸시 가상대로 110 가상2차 2층'), at('지어낸시 가상대로 110')], [FOUND.mapx, '', '']);
});

test('지도 링크: 길 이름과 번호만 든 괄호와 " - " 뒤의 층·호·동은 같은 건물로 보고, 좌표는 그대로 엄격하다', () => {
  const shared = editManualPlace(emptyManualPlace(), parseShareText(SHARE.replace(' 2층', '')));
  const at = (more) => manualLink(editManualPlace(shared, { address: shared.address + more }));
  for (const more of [' (가상로 5)', '(가상로 5)', ' (새빛로12길 7-2)', ' - 2층', ' - 2층 201호', ' - 101동 2F']) assert.equal(at(more), 'https://naver.me/fake-share', more);
  for (const more of [' -1', ' - 12', ' - 2호 5', ' -12층', ' - 2층 112', ' (다른시 새빛로 9)', ' ((가상로 5))', ' (가상로 5), 2층', ', 2층 (새빛로12길 7)', ' 번길 5', ' (별관) 9길 5']) assert.equal(at(more), '', more);
  const manual = manualFromPlace(addressPlace(FOUND, '지어낸 국수'), '');
  for (const more of [' - 2층', ' (가상로 5)']) assert.equal(manualPlaceValue(editManualPlace(manual, { address: FOUND.roadAddress + more }, ''), '').mapx, '', more);
});

test('지도 링크는 좌표와 달리 숫자가 든 건물 이름이나 단위 없는 호수를 이어 적어도 둔다', () => {
  const shared = editManualPlace(emptyManualPlace(), parseShareText(SHARE));
  const at = (more) => manualLink(editManualPlace(shared, { address: shared.address + more }));
  for (const more of [' 가상2차', ', 3층 301', ' 가상단지 5', ' 새빛동']) assert.equal(at(more), 'https://naver.me/fake-share', more);
  for (const more of [' -1', ' 번길 5', ' 9길 5', ', 새빛로 9']) assert.equal(at(more), '', more);
});

/* PR #477 검증의 표. 처음 주소(도로명 또는 지번), 좌표가 비는 주소, 남는 주소 */
test('좌표: 번호 없는 결과에 번지를 적거나 번호를 이어 적으면 비우고, 층·호와 괄호 동 이름은 남긴다', () => {
  const numbered = {
    moved: ['110 -1', '110 - 1', '110 –1', '110, -1', '110 번길 5', '110번길 5', '110 9길 5', '110 길 5', '110, 새빛로 9', '110-1', '1101', '11', '120', '지하 110', '110 101동 301', ''],
    kept: ['110', '110 2층', '110, 3층 301호', '110 지하 1층', '110 (새빛동)', '110 (새빛동, 가상빌딩)', '110(새빛동) 2층', '110, 가동 301호', '110 101동 301호'],
  };
  const rows = [
    ['roadAddress', '새빛동', { moved: ['새빛동 31', '새빛동 산 5', '새빛동, 가상대로 9', '새빛동 31-2, 2층'], kept: ['새빛동', ' 새빛동 '] }],
    ['roadAddress', '나래로1가', { moved: ['나래로1가 31', '나래로1가 31-2, 2층'], kept: ['나래로1가'] }],
    ['roadAddress', '새빛대로', { moved: ['새빛대로 110', '새빛대로 9길 5', '새빛대로 9길 5, 2층'], kept: ['새빛대로'] }],
    ['roadAddress', '가상대로 110', { moved: numbered.moved.map((t) => `가상대로 ${t}`), kept: numbered.kept.map((t) => `가상대로 ${t}`) }],
    ['roadAddress', '가상대로 110 번길 5', { moved: ['가상대로 110 번길 7', '가상대로 110', '가상대로 110 2층'], kept: ['가상대로 110 번길 5', '가상대로 110 번길 5, 2층'] }],
    ['address', '가상동 31', { moved: ['가상동 31 -2', '가상동 31 - 2', '가상동 31-2', '가상동 310', '가상동 산 31', '가상동 31 번지 2호', '가상동 31 번지의 2', '가상동 31 번지 -2', '가상동 31 의 2', '가상동 31 산 5', '가상동 31 새빛동 5', '가상동'], kept: ['가상동 31', '가상동 31, 2층', '가상동 31 201호'] }],
    ['address', '가상리 산 5', { moved: ['가상리 산 5 의 1', '가상리 산 5 -1', '가상리 5', '가상리 산 51'], kept: ['가상리 산 5 1층'] }],
  ];
  for (const [field, base, { moved, kept }] of rows) {
    const found = { ...FOUND, roadAddress: '', address: '지어낸시 옛지번동 7', [field]: `지어낸시 ${base}` };
    const manual = manualFromPlace(addressPlace(found, '지어낸 국수'), '');
    const at = (text) => manualPlaceValue(editManualPlace(manual, { address: `지어낸시 ${text}` }, ''), '');
    for (const text of moved) {
      const { address, mapx, mapy } = at(text);
      assert.deepEqual([address, mapx, mapy], ['', '', ''], `${base} → ${text}`);
      assert.equal(isManualPlace(at(text)), true);
    }
    for (const text of kept) assert.deepEqual([at(text).address, at(text).mapx, at(text).mapy], [found.address, found.mapx, found.mapy], `${base} → ${text}`);
    assert.equal(manualPlaceValue(editManualPlace(manual, { address: `다른시 ${base}` }, ''), '').mapx, '', base);
  }
});

test('좌표: 층을 적어 저장한 장소를 다시 열어도 번호를 이어 적으면 비운다', () => {
  const saved = { ...addressPlace({ ...FOUND, roadAddress: '지어낸시 가상대로 110' }, '지어낸 국수'), roadAddress: '지어낸시 가상대로 110, 2층' };
  const at = (address) => manualPlaceValue(editManualPlace(manualFromPlace(saved, ''), { address }, ''), '').mapx;
  assert.deepEqual([at('지어낸시 가상대로 110, 3층'), at('지어낸시 가상대로 110 -1'), at('지어낸시 가상대로 110 번길 5')], [FOUND.mapx, '', '']);
});

test('주소의 번호까지', () => {
  const rows = [
    ['지어낸시 지어낸로 1, 2층', '지어낸시 지어낸로 1'], ['지어낸시 새빛로12길 5 201호', '지어낸시 새빛로12길 5'], ['지어낸시 새빛로 12-3 (지어낸동)', '지어낸시 새빛로 12-3'],
    ['지어낸시 지어낸동 1-1 가동 2호', '지어낸시 지어낸동 1-1'], ['지어낸시 지어낸로1가 12 3층', '지어낸시 지어낸로1가 12'], ['지어낸군 지어낸리 산 10-3 1층', '지어낸군 지어낸리 산 10-3'], ['지어낸시 가상동 31 번지 2호', ''], ['지어낸시 지어낸광장', ''], ['지어낸시 새빛동', ''], ['지어낸시 나래로1가', ''], ['지어낸시 새빛대로', ''],
    ['지어낸시 가상대로 110 번길 5, 2층', '지어낸시 가상대로 110 번길 5'],
  ];
  for (const [address, base] of rows) assert.equal(addressBase(address), base);
});

test('지도 링크: link가 없으면 주소로 찾는 네이버 지도, 있으면 그 링크, 쓸 수 없는 링크면 없음', () => {
  const picked = addressPlace(FOUND, '지어낸 국수');
  assert.equal(placeMapHref(picked), `https://map.naver.com/p/search/${encodeURIComponent('지어낸시 지어낸로 1')}`);
  assert.equal(placeMapHref({ name: 'a', roadAddress: '지어낸로 1/2?#&' }), 'https://map.naver.com/p/search/%EC%A7%80%EC%96%B4%EB%82%B8%EB%A1%9C%201%2F2%3F%23%26');
  assert.equal(placeMapHref(place), place.link);
  assert.equal(placeMapHref({ ...place, link: 'javascript:alert(1)' }), null);
  assert.equal(placeMapHref({ name: 'a' }), null);
  assert.equal(placeMapHref(null), null);
  assert.equal(picked.link, '');
});

test('빈 검색어 경고는 검색 칸 이름에 맞춘다', () => {
  assert.deepEqual([{}, { address: true }, { name: true }].map(noQueryText), ['가게 이름이나 주소를 적어 주세요(100자까지).', '가게 이름을 적어 주세요(100자까지).', '주소를 적어 주세요(100자까지).']);
});

/* 괄호를 사이에 두고 다른 번지를 적은 꼴. 괄호를 지우고 봐야 "110-1"이 보인다 */
test('지도 링크: 괄호 뒤에 "-1"을 적으면 도로명도 지번도 다른 주소로 보고 뺀다', () => {
  const link = 'https://naver.me/fake-share';
  const inside = ['새빛동', '가상빌딩', '2층', '새빛동, 가상빌딩', '가상로 5', ''];
  const dashes = ['-', '‐', '–', '—', '―', '−'];
  for (const address of ['지어낸시 가상대로 110', '지어낸시 새빛동 31', '지어낸시 새빛동 31-2']) {
    const shared = { ...emptyManualPlace(), address, link, linkFor: address };
    const at = (more) => manualLink(editManualPlace(shared, { address: address + more }));
    assert.equal(at(''), link);
    for (const text of inside) for (const dash of dashes) for (const open of ['', ' ']) for (const before of ['', ' ']) for (const after of ['', ' ']) {
      for (const tail of ['1', '12', '1 2층', '1, 201호']) {
        const more = `${open}(${text})${before}${dash}${after}${tail}`;
        assert.equal(at(more), '', address + more);
      }
    }
    for (const more of [' (새빛동)(가상빌딩)-1', ' (새빛동) (2층) - 1', ' 2층 (새빛동) 9길 5', ' (새빛동) 번길 5']) assert.equal(at(more), '', address + more);
    for (const more of [' (새빛동)', '(새빛동) 2층', ' (새빛동, 가상빌딩)', ' 2층 (새빛동)']) assert.equal(at(more), link, address + more);
  }
});

test('좌표 빠짐: 주소로 찾은 것을 다른 주소로 고친 동안만. 원래대로 적거나 층을 적거나 비우면, 처음부터 적은 것이면 아니다', () => {
  const found = manualFromPlace(addressPlace(FOUND, '지어낸 국수'), '');
  const at = (address) => dropsSpot(editManualPlace(found, { address }, ''));
  assert.deepEqual(['지어낸로 9', `${FOUND.roadAddress} 2F`, FOUND.roadAddress, '  '].map(at), [true, false, false, false]);
  assert.equal(dropsSpot(editManualPlace(emptyManualPlace(), { address: '지어낸로 9' }, '')), false);
});

test('좌표 빠짐 안내: 결과로 말하고, 주소 검색을 쓸 수 없으면 찾으라고 하지 않는다', () => {
  const result = '블로그에 지도 대신 주소만 들어갈 수 있어요.';
  const retry = '지도를 넣으려면 주소로 다시 찾아 주세요.';
  assert.equal(spotDroppingText(false), `주소가 바뀌어 지도 위치가 빠져요. ${result} ${retry}`);
  assert.equal(spotLostText(false), `지도 위치가 빠졌어요. ${result} ${retry}`);
  assert.equal(spotDroppingText(true), `주소가 바뀌어 지도 위치가 빠져요. ${result} 지금은 주소로 찾을 수 없어요.`);
  assert.equal(spotLostText(true), `지도 위치가 빠졌어요. ${result} 지금은 주소로 찾을 수 없어요.`);
});

test('좌표 빠짐: 넣은 뒤에도 남고, 좌표 없이 다시 고쳐도 남는다. 저장하지 않아 새로 읽으면 없다', () => {
  const before = addressPlace(FOUND, '지어낸 국수');
  const manual = editManualPlace(manualFromPlace(before, ''), { address: '지어낸로 9' }, '');
  const after = manualPlaceValue(manual, '');
  const settled = settledManual(manual, before, after);
  assert.equal(isLostPlace(after, settled), true);
  assert.deepEqual([isLostPlace(before, settled), isLostPlace(null, settled), isLostPlace(after, emptyManualPlace()), isLostPlace({ ...after, name: '다른 가게' }, settled)], [false, false, false, false]);
  const again = editManualPlace({ ...manualFromPlace(after, ''), lost: settled.lost }, { address: '지어낸로 10' }, '');
  const next = manualPlaceValue(again, '');
  assert.equal(isLostPlace(next, settledManual(again, after, next)), true);
  const typed = editManualPlace(emptyManualPlace(), { address: '지어낸로 9' }, '');
  assert.deepEqual(settledManual(typed, null, manualPlaceValue(typed, '지어낸 국수')), emptyManualPlace());
});
