import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  ACCESS_DENIED_CODE, USED_FILTERS, appendGifticons, datePartsState, editedValues, expiryOf, findGifticon, gifticonFileName, mergeKept, readAgain, replaceGifticon, titleOf, unsavedMessage, usedNotice,
  usedText,
} from './gifticon.js';

const TODAY = '2026-12-26';
const row = (id, extra = {}) => ({ id, title: null, expireDate: null, usedYn: 'N', usedByName: null, usedDt: null, imageVersion: 1, ...extra });
const usedRow = (id, usedDt, extra = {}) => row(id, { usedYn: 'Y', usedByName: '지어낸 멤버', usedDt, ...extra });
const ids = (rows) => rows.map((g) => g.id).join('');

test('거르기는 안 쓴 것이 먼저이고 서버의 used 값을 쓴다', () => {
  assert.deepEqual(USED_FILTERS.map((f) => f.value), ['N', 'Y', 'all']);
});

test('이름이 없으면 "기프티콘"이다', () => {
  assert.equal(titleOf(row('a')), '기프티콘');
  assert.equal(titleOf(row('a', { title: '지어낸 커피' })), '지어낸 커피');
});

test('만료 표시: 7일 안이면 강조, 지났으면 기한 지남, 해가 다르면 해도 보인다', () => {
  const of = (expireDate, usedYn = 'N') => expiryOf({ expireDate, usedYn }, TODAY);
  assert.equal(of(null), null);
  assert.deepEqual([of('2026-12-31').state, of('2026-12-31').text], ['soon', '12월 31일까지 (5일 남음)']);
  assert.deepEqual([of(TODAY).state, of(TODAY).text], ['soon', '오늘까지']);
  assert.deepEqual([of('2027-01-02').state, of('2027-01-02').text], ['soon', '2027년 1월 2일까지 (7일 남음)']);
  assert.deepEqual([of('2027-01-03').state, of('2027-01-03').text], ['plain', '2027년 1월 3일까지']);
  assert.deepEqual([of('2026-12-25').state, of('2026-12-25').text, of('2026-12-25').until], ['past', '기한 지남', '12월 25일까지']);
  assert.deepEqual([of('2026-12-25', 'Y').state, of('2026-12-25', 'Y').text], ['plain', '12월 25일까지']);
});

test('쓴 사람과 시각. 이름이 없으면 시각만', () => {
  assert.match(usedText(usedRow('a', '2026-12-26T03:04:05')), /^지어낸 멤버님 · \d+월\u00a0\d+일/);
  assert.doesNotMatch(usedText(usedRow('a', '2026-12-26T03:04:05', { usedByName: null })), /님|·/);
});

test('사용 완료 안내: 다른 사람이 먼저 표시했으면 그 사람을 말한다', () => {
  assert.equal(usedNotice({ usedByName: '나' }, '나', true), '사용 완료로 표시했어요.');
  assert.equal(usedNotice({ usedByName: '너' }, '나', true), '방금 너님이 사용 완료로 표시했어요.');
  assert.equal(usedNotice({ usedByName: '너' }, '나', false), '방금 너님이 사용 완료로 표시했어요.');
  assert.equal(usedNotice({ usedByName: '너' }, '', true), '너님이 사용 완료로 표시했어요.');
  assert.equal(usedNotice({ usedByName: null }, '나', false), '방금 다른 멤버가 사용 완료로 표시했어요.');
});

test('쪽을 이어 붙일 때 이미 있는 것은 거르고, 바꾼 것은 그 자리에 둔다', () => {
  assert.equal(ids(appendGifticons([row('a'), usedRow('b', 't')], { gifticons: [row('b'), row('c')] })), 'abc');
  assert.equal(replaceGifticon([row('a'), row('b')], usedRow('a', 't'))[0].usedYn, 'Y');
});

/* lists: { N: [...], Y: [...] }. 두 줄씩 끊어 주고 부른 것을 적는다 */
function pager(lists, size = 2) {
  const calls = [];
  const readPage = async (used, cursor, limit) => {
    calls.push([used, cursor, limit]);
    const from = cursor ?? 0;
    const to = from + size;
    return { gifticons: lists[used].slice(from, to), nextCursor: to < lists[used].length ? to : null };
  };
  return { readPage, calls };
}

test('다시 읽기는 보던 만큼만 채우고 다음 cursor를 남긴다', async () => {
  const { readPage, calls } = pager({ N: ['a', 'b', 'c', 'd', 'e'].map((id) => row(id)) });
  const again = await readAgain(readPage, 'N', 3);
  assert.deepEqual([ids(again.items), again.cursor, calls.length], ['abcd', 4, 2]);
  assert.equal((await readAgain(readPage, 'N', 0)).items.length, 2);
});

test('여기서 쓴 것은 새로 읽어도 보던 자리에 남고, 다른 멤버가 쓴 것은 빠진다', () => {
  const before = [row('a'), usedRow('b', 't'), row('c'), usedRow('d', 't')];
  assert.equal(ids(mergeKept(before, [row('a'), row('e')], new Set(['b', 'd']))), 'abde');
  assert.equal(ids(mergeKept([usedRow('b', 't'), row('a')], [row('a')], new Set(['b']))), 'ba');
  const fresh = mergeKept([usedRow('b', 't')], [row('b')], new Set(['b']));
  assert.deepEqual([ids(fresh), fresh[0].usedYn], ['b', 'N']);
});

test('한 줄 찾기: 안 쓴 것이던 줄은 안 쓴 목록 전부와 쓴 목록의 첫 쪽에서 찾는다', async () => {
  const lists = { N: ['a', 'b', 'c'].map((id) => row(id)), Y: [usedRow('z', '9'), usedRow('y', '8'), usedRow('x', '7')] };
  assert.equal((await findGifticon(pager(lists).readPage, row('c'))).id, 'c');
  assert.equal((await findGifticon(pager(lists).readPage, row('z'))).usedYn, 'Y');
  const gone = pager(lists);
  assert.equal(await findGifticon(gone.readPage, row('q')), null);
  assert.deepEqual(gone.calls.map((c) => c[0]), ['N', 'N', 'Y']);
});

test('한 줄 찾기: 쓴 것이던 줄은 쓴 시각을 지나칠 때까지만 읽고, 되돌린 것이면 안 쓴 목록에서 찾는다', async () => {
  const lists = { N: [row('a')], Y: [usedRow('z', '9'), usedRow('y', '8'), usedRow('x', '7'), usedRow('w', '6'), usedRow('v', '5')] };
  assert.equal((await findGifticon(pager(lists).readPage, usedRow('x', '7'))).id, 'x');
  const restored = pager(lists);
  assert.equal((await findGifticon(restored.readPage, usedRow('a', '8'))).usedYn, 'N');
  assert.deepEqual(restored.calls.map((c) => c[0]), ['Y', 'Y', 'N']);
});

test('고치기는 손댄 칸만 바꾸고 나머지는 방금 읽은 줄의 값을 보낸다', () => {
  const now = row('a', { title: '지어낸 새 이름', expireDate: '2099-12-31' });
  assert.deepEqual(editedValues(now, { title: '내가 쓴 이름' }), { title: '내가 쓴 이름', expireDate: '2099-12-31' });
  assert.deepEqual(editedValues(now, { expireDate: null }), { title: '지어낸 새 이름', expireDate: null });
  assert.deepEqual(editedValues(now, { title: null }), { title: null, expireDate: '2099-12-31' });
  assert.deepEqual(editedValues(now, {}), { title: '지어낸 새 이름', expireDate: '2099-12-31' });
});

test('만료일 조각: 비었는지, 다 채웠는지, 덜 적었거나 없는 날짜인지', () => {
  assert.equal(datePartsState(['', '', '']), 'empty');
  assert.equal(datePartsState(['2026', '12', '31']), 'full');
  assert.equal(datePartsState(['2026', '1', '']), 'partial');
  assert.equal(datePartsState(['2026', '02', '30']), 'partial');
  assert.equal(datePartsState(['2026', '13', '01']), 'partial');
});

test('내려받는 파일 이름에는 기프티콘 이름을 넣지 않는다', () => {
  assert.equal(gifticonFileName(row('a', { title: '비밀', expireDate: '2026-12-31' }), 'image/png'), 'gifticon-2026-12-31.png');
  assert.equal(gifticonFileName(row('a'), ''), 'gifticon.jpg');
});

test('저장 직전에 읽지 못하면 저장되지 않았다는 것을 알리고, 캘린더에서 빠졌으면 까닭을 붙인다', () => {
  assert.equal(unsavedMessage(new TypeError('fake')), '저장하지 못했어요. 잠시 뒤 다시 시도해 주세요.');
  assert.equal(unsavedMessage({ code: 'COMMON500', detail: null }), '저장하지 못했어요. 잠시 뒤 다시 시도해 주세요.');
  assert.equal(unsavedMessage({ code: ACCESS_DENIED_CODE, detail: '지어낸 까닭입니다.' }), '저장하지 못했어요. 지어낸 까닭입니다.');
});
