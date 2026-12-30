import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  NAME_OFF_TEXT, NOT_FOUND_NO_ADDRESS_TEXT, NOT_FOUND_TEXT, SEARCH_FAILED_TEXT, SEARCH_LIMIT_TEXT, SEARCH_UNAVAILABLE_TEXT, addressPlace, addressResults, cleanPlace, findPlaces,
  isAddressPlace, isManualPlace, isRenamable, looksLikeAddress, namingError, namingName, noQueryText, placeMapHref, placeQuery, placeResults, placeToSave, placeView, queryLabel, renaming, samePlace, searchHint, searchOutcome,
} from './place.js';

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
  assert.equal((await findPlaces('가'.repeat(51), long)).text, NOT_FOUND_TEXT);
  assert.deepEqual(ways(long), ['address']);
});

test('찾기: 이름으로도 주소로도 없으면 도로명과 번호까지 넣어 다시 찾으라고 한다', async () => {
  for (const query of ['지어낸 국수집', '지어낸로 1']) {
    const found = await findPlaces(query, server({}));
    assert.deepEqual(found, { kind: 'empty', text: NOT_FOUND_TEXT, off: {} }, query);
  }
  assert.equal(NOT_FOUND_TEXT, '찾지 못했어요. 도로명과 번호까지 넣어 다시 찾아 보세요.');
});

test('찾기: 503은 키가 없는 쪽만 끄고 다른 쪽은 그대로 된다', async () => {
  const noMap = server({ name: [place], address: off('REVIEW048') });
  const first = await findPlaces('지어낸로 3길 카페', noMap);
  assert.deepEqual([first.way, first.off], ['name', { address: true }]);
  await findPlaces('지어낸로 1', noMap, first.off);
  assert.deepEqual(ways(noMap), ['address', 'name', 'name']);
  assert.deepEqual([(await findPlaces('지어낸로 1', server({}), { address: true })).text, (await findPlaces('지어낸 국수집', server({}), { address: true })).text], [NOT_FOUND_NO_ADDRESS_TEXT, NOT_FOUND_NO_ADDRESS_TEXT]);
  assert.doesNotMatch(NOT_FOUND_NO_ADDRESS_TEXT, /도로명/);

  const noSearch = await findPlaces('지어낸로 1', server({ name: off('REVIEW030'), address: [FOUND] }), { name: true });
  assert.equal(noSearch.way, 'address');
  const byName = await findPlaces('지어낸 국수집', server({ name: off('REVIEW030') }));
  assert.deepEqual([byName.kind, byName.text, byName.off], ['empty', NOT_FOUND_TEXT, { name: true }]);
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
      const want = err.code === 'REVIEW032' ? SEARCH_LIMIT_TEXT : SEARCH_FAILED_TEXT;
      assert.deepEqual([warning, status], [want, want]);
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

test('찾기 뒤 알림 글과 포커스: 결과가 없으면 검색 칸, 실패는 찾기 버튼, 검색 칸이 사라지면 그 까닭으로', () => {
  const blank = '가게 이름이나 주소를 적어 주세요(100자까지).';
  assert.deepEqual(searchOutcome({ kind: 'noQuery', off: {} }), { status: blank, warning: blank, focus: 'query' });
  assert.deepEqual(searchOutcome({ kind: 'failed', text: SEARCH_FAILED_TEXT }), { status: SEARCH_FAILED_TEXT, warning: SEARCH_FAILED_TEXT, focus: 'find' });
  assert.deepEqual(searchOutcome({ kind: 'empty', text: NOT_FOUND_TEXT }), { status: NOT_FOUND_TEXT, warning: '', focus: 'query' });
  assert.deepEqual(searchOutcome({ kind: 'results', way: 'name', results: [place] }), { status: '네이버에서 가게 1곳을 찾았어요.', warning: '', focus: 'result' });
  assert.equal(searchOutcome({ kind: 'results', way: 'address', results: [FOUND, FOUND] }).status, '네이버에서 주소 2개를 찾았어요.');
  assert.deepEqual(searchOutcome({ kind: 'unavailable' }), { status: '', warning: '', focus: 'reason' });
});

test('검색을 쓸 수 없는 까닭은 저마다 다르고 모두 장소 없이도 초안을 만들 수 있다고 말한다', () => {
  const texts = [SEARCH_UNAVAILABLE_TEXT, SEARCH_FAILED_TEXT, SEARCH_LIMIT_TEXT];
  assert.equal(new Set(texts).size, 3);
  for (const text of texts) assert.ok(text.endsWith('장소 없이도 초안을 만들 수 있어요.'), text);
  for (const text of [...texts, NOT_FOUND_TEXT, NOT_FOUND_NO_ADDRESS_TEXT, NAME_OFF_TEXT]) assert.doesNotMatch(text, /직접/);
});

const OLD_MANUAL = { name: '지어낸 옛 가게', category: '', address: '', roadAddress: '지어낸시 지어낸로 9, 2층', mapx: '', mapy: '', link: 'https://naver.me/fake-share' };

test('고른 주소: 이름은 받은 이름이고 건물 이름은 쓰지 않는다', () => {
  const picked = addressPlace(FOUND, ' 지어낸 국수 ');
  assert.deepEqual(picked, { name: '지어낸 국수', category: '', address: FOUND.address, roadAddress: FOUND.roadAddress, mapx: FOUND.mapx, mapy: FOUND.mapy, link: '' });
  assert.deepEqual(cleanPlace(picked), picked);
});

test('이름을 고칠 수 있는 카드는 주소로 찾은 것과 예전에 직접 넣은 것이다', () => {
  const picked = addressPlace(FOUND, '지어낸 국수');
  assert.deepEqual([picked, OLD_MANUAL, place, null].map((it) => [isAddressPlace(it), isManualPlace(it), isRenamable(it)]), [[true, false, true], [false, true, true], [false, false, false], [false, false, false]]);
});

test('고치기는 이름만 바꾼다. 주소, 좌표, 링크는 남는다', () => {
  for (const before of [addressPlace(FOUND, '지어낸 국수'), OLD_MANUAL]) {
    const naming = { ...renaming(before), name: ' 지어낸\n새 이름 ' };
    assert.deepEqual(placeToSave({ place: before, naming, storeName: '지어낸 다른 가게' }), { ...before, name: '지어낸 새 이름' });
    assert.deepEqual(placeToSave({ place: before, naming: null, storeName: '지어낸 다른 가게' }), before, '적고 있지 않으면 그대로다');
  }
});

test('이름 없이 고른 주소: 이름을 적어야 좌표까지 들어가고, 그 전에는 전에 고른 장소를 둔다', () => {
  const naming = { name: '', place: addressPlace(FOUND, '') };
  assert.equal(namingError(naming, ''), '장소 이름을 적어 주세요.');
  assert.equal(placeToSave({ place: null, naming, storeName: '' }), null);
  assert.equal(placeToSave({ place, naming, storeName: '' }), place);
  assert.deepEqual(placeToSave({ place, naming: { ...naming, name: '지어낸 책방' }, storeName: '' }), addressPlace(FOUND, '지어낸 책방'));
});

test('적기 전의 이름은 가게 이름을 따라간다. 100자까지다(코드 포인트)', () => {
  const naming = { name: null, place: addressPlace(FOUND, '') };
  assert.deepEqual([namingName(naming, '지어낸 국수'), namingName(naming, undefined), namingName({ ...naming, name: '' }, '지어낸 국수')], ['지어낸 국수', '', '']);
  assert.equal(placeToSave({ place: null, naming, storeName: '지어낸 국수' }).name, '지어낸 국수');
  assert.equal(namingError({ ...naming, name: '😀'.repeat(100) }, ''), '');
  assert.equal(namingError({ ...naming, name: '😀'.repeat(101) }, ''), '장소 이름은 100자까지예요.');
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
