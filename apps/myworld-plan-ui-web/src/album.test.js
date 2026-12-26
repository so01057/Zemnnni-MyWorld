import { test } from 'node:test';
import assert from 'node:assert/strict';
import { isGone, shownCalendarId } from './album.js';
import {
  LAST_CALENDAR_KEY, MAX_SELECTED, albumUploader, appendPage, deleteNotice, downloadName, groupByMonth, initialCalendarId, needsMoreToCheck,
  nextAfterDelete, photoCaption, photoName, photoPath, readLastCalendar, rememberCalendar, removePhotos, splitMissing, swipeStep, toggleSelected,
} from './album.js';

const photo = (id, photoDate, more = {}) => ({ id, photoDate, uploaderId: 'U1', imageVersion: 1, ...more });
const PHOTOS = [photo('A', '2026-12-25'), photo('B', '2026-12-25'), photo('C', '2026-12-03'), photo('D', '2026-11-30')];

test('다음 쪽을 뒤에 붙이고 이미 있는 사진은 다시 넣지 않는다', () => {
  const page = { photos: [photo('D', '2026-11-30'), photo('E', '2026-11-02')] };
  assert.deepEqual(appendPage(PHOTOS, page).map((p) => p.id), ['A', 'B', 'C', 'D', 'E']);
});

test('달마다 묶고, 날짜가 바뀌는 첫 사진에만 날짜를 단다. 장수는 다 받기 전에도 전체 장수다', () => {
  const groups = groupByMonth(PHOTOS, [{ month: '2026-12', count: 3 }, { month: '2026-11', count: 40 }]);
  assert.deepEqual(groups.map((g) => [g.title, g.count]), [['2026년 12월', 3], ['2026년 11월', 40]]);
  assert.deepEqual(groups[0].cells.map((c) => c.dayLabel), ['25일', null, '3일']);
  assert.deepEqual(groups[1].cells.map((c) => c.dayLabel), ['30일']);
  assert.equal(groupByMonth(PHOTOS, [])[0].count, 3);
});

test('다른 달의 같은 일(日)도 날짜가 바뀐 것이다', () => {
  const groups = groupByMonth([photo('A', '2026-12-05'), photo('B', '2026-11-05')], []);
  assert.equal(groups[1].cells[0].dayLabel, '5일');
});

test('지운 뒤 목록과 달 장수가 함께 줄고, 0장이 된 달은 빠진다', () => {
  const after = removePhotos(PHOTOS, [{ month: '2026-12', count: 3 }, { month: '2026-11', count: 1 }], ['B', 'D']);
  assert.deepEqual(after.photos.map((p) => p.id), ['A', 'C']);
  assert.deepEqual(after.months, [{ month: '2026-12', count: 2 }]);
});

test('고르기를 뒤집고, 한 번에 지울 수 있는 장수를 넘기면 그대로 둔다', () => {
  const one = toggleSelected(new Set(), 'A');
  assert.deepEqual([...one], ['A']);
  assert.equal(toggleSelected(one, 'A').size, 0);
  const full = new Set(Array.from({ length: MAX_SELECTED }, (_, i) => `P${i}`));
  assert.equal(toggleSelected(full, 'X'), full);
  assert.equal(toggleSelected(full, 'P0').size, MAX_SELECTED - 1);
});

test('고른 사진이 남았는지: 모두 찾거나, 그 날짜를 지나거나, 끝이면 그만 읽는다', () => {
  const target = [photo('X', '2026-12-03')];
  assert.equal(needsMoreToCheck({ photos: PHOTOS.slice(0, 2), cursor: 'c' }, target, 0), true);
  assert.equal(needsMoreToCheck({ photos: PHOTOS.slice(0, 3), cursor: 'c' }, target, 0), true, '같은 날짜가 다음 쪽에 이어질 수 있다');
  assert.equal(needsMoreToCheck({ photos: PHOTOS, cursor: 'c' }, target, 0), false);
  assert.equal(needsMoreToCheck({ photos: PHOTOS.slice(0, 2), cursor: null }, target, 0), false);
  assert.equal(needsMoreToCheck({ photos: PHOTOS.slice(0, 1), cursor: 'c' }, [PHOTOS[0]], 0), false);
  assert.equal(needsMoreToCheck({ photos: PHOTOS.slice(0, 1), cursor: 'c' }, [PHOTOS[0]], 3), true, '보던 만큼은 채운다');
});

test('PLAN045 뒤: 모두 없어졌으면 오류가 아니고, 남았으면 몇 장인지와 다시 눌러야 함을 알린다', () => {
  assert.deepEqual(splitMissing(['A', 'X', 'C'], PHOTOS), { remaining: ['A', 'C'], gone: ['X'] });
  assert.deepEqual(deleteNotice({ kind: 'missing', remaining: [], gone: ['X'] }), { warn: false, text: '이미 지워진 사진이에요.' });
  const some = deleteNotice({ kind: 'missing', remaining: ['A', 'C'], gone: ['X'] });
  assert.equal(some.warn, true);
  assert.match(some.text, /이미 지워진 사진이 있어서/);
  assert.match(some.text, /남은 2장/);
  assert.deepEqual(deleteNotice({ kind: 'deleted', count: 3 }), { warn: false, text: '사진 3장을 지웠어요.' });
  assert.deepEqual(deleteNotice({ kind: 'failed', message: '서버에 연결할 수 없습니다.' }), { warn: true, text: '서버에 연결할 수 없습니다.' });
});

test('올린 사람: 멤버 이름, 나갔으면 "나간 멤버"이고 id는 어디에도 보이지 않는다', () => {
  const members = [{ userId: 'U1', displayName: '지민' }];
  assert.equal(albumUploader(members, 'U1'), '지민');
  assert.equal(albumUploader(members, 'GONE1234'), '나간 멤버');
  assert.equal(albumUploader(null, 'U1'), '');
  const left = photo('A', '2026-12-25', { uploaderId: 'GONE1234', createDt: '2026-12-25T03:04:05' });
  const name = photoName(left, albumUploader(members, left.uploaderId));
  const caption = photoCaption(left, albumUploader(members, left.uploaderId));
  assert.equal(name, '2026년 12월 25일 사진, 올린 사람 나간 멤버');
  assert.match(caption, /^나간 멤버 · 2026년 12월 25일 · .+에 올림$/);
  assert.doesNotMatch(name + caption, /1234/);
  assert.doesNotMatch(caption.split(' · ').at(-1).replace(/에 올림$/, ''), / /);
  assert.equal(photoName(left, ''), '2026년 12월 25일 사진');
});

test('이미지 주소와 내려받는 파일 이름', () => {
  assert.equal(photoPath('C1', photo('A', '2026-12-25', { imageVersion: 3 }), 'thumbnail'), '/api/v1/plan/calendars/C1/photos/A/thumbnail?v=3');
  assert.equal(downloadName(PHOTOS[0], 'image/png'), 'photo-2026-12-25.png');
  assert.equal(downloadName(PHOTOS[0], ''), 'photo-2026-12-25.jpg');
});

test('처음 보일 캘린더: 마지막으로 쓴 것, 없으면 달력에 보이는 첫 캘린더', () => {
  const calendars = [{ id: 'A' }, { id: 'B' }, { id: 'C' }];
  assert.equal(initialCalendarId(calendars, 'C', ['B']), 'C');
  assert.equal(initialCalendarId(calendars, 'GONE', ['B', 'C']), 'B');
  assert.equal(initialCalendarId(calendars, null, []), 'A');
  assert.equal(initialCalendarId([], 'A', []), null);
});

test('마지막으로 쓴 캘린더를 남기고 읽는다. 저장소가 막혀도 던지지 않는다', () => {
  const kept = new Map();
  const storage = { getItem: (k) => kept.get(k) ?? null, setItem: (k, v) => kept.set(k, v) };
  rememberCalendar(storage, undefined);
  assert.equal(readLastCalendar(storage), null);
  rememberCalendar(storage, 'B');
  assert.equal(kept.get(LAST_CALENDAR_KEY), 'B');
  assert.equal(readLastCalendar(storage), 'B');
  assert.equal(readLastCalendar({ getItem() { throw new Error('blocked'); } }), null);
});

test('밀어 넘기기: 왼쪽이면 다음, 오른쪽이면 앞, 짧거나 세로면 그대로', () => {
  const from = { x: 200, y: 200 };
  assert.equal(swipeStep(from, { x: 120, y: 210 }), 1);
  assert.equal(swipeStep(from, { x: 280, y: 190 }), -1);
  assert.equal(swipeStep(from, { x: 170, y: 200 }), 0);
  assert.equal(swipeStep(from, { x: 140, y: 320 }), 0);
});

test('크게 보던 사진을 지우면 같은 자리의 다음 사진, 끝이었으면 앞 사진', () => {
  const left = PHOTOS.slice(0, 3);
  assert.equal(nextAfterDelete(left, 1), 'B');
  assert.equal(nextAfterDelete(left, 3), 'C');
  assert.equal(nextAfterDelete([], 0), null);
});

test('캘린더 목록을 다시 읽어도 보던 캘린더를 그대로 두고, 없어졌을 때만 다시 고른다', () => {
  const a = { id: 'a' }, b = { id: 'b' }, c = { id: 'c' };
  assert.equal(shownCalendarId(null, false, [a, b], 'b', ['a']), 'b');
  assert.equal(shownCalendarId('b', false, [c, a, b], null, ['c']), 'b');
  assert.equal(shownCalendarId('b', false, [a, c], 'b', ['c']), 'c');
  assert.equal(shownCalendarId('b', false, [], 'b', []), null);
});

test('창이 떠 있는 동안에는 캘린더가 없어져도 바꾸지 않는다', () => {
  assert.equal(shownCalendarId('b', true, [{ id: 'a' }], 'a', ['a']), 'b');
  assert.equal(shownCalendarId('b', true, [], null, []), 'b');
});

test('isGone: 순서와 이름이 바뀌거나 새 캘린더가 앞에 와도 그대로이고, 목록에서 빠졌을 때만 없어진 것이다', () => {
  assert.equal(isGone([{ id: 'a' }, { id: 'b' }], 'a'), false);
  assert.equal(isGone([{ id: 'c' }, { id: 'b' }, { id: 'a', calendarName: '새 이름' }], 'a'), false);
  assert.equal(isGone([{ id: 'c' }, { id: 'b' }], 'a'), true);
  assert.equal(isGone([], 'a'), true);
  assert.equal(isGone([{ id: 'a' }], ''), false); /* 고른 적이 없으면 없어진 것도 아니다 */
});
