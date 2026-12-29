import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  canResend, candidateBody, candidateChanges, checkAudioFile, draftOf, endsRetry, errorText, isLeft, isOff, mergeList, rowText, saveErrorText, sendErrorText,
  sureItems, textLength, unsureParts, whenText,
} from './extraction.js';

const item = (id, extra = {}) => ({
  id, status: 'OPEN', title: '지어낸 모임', memo: null, startDt: '2027-01-15T14:00:00', endDt: '2027-01-15T15:30:00', allDayYn: 'N',
  calendarId: 'fake-a', color: null, unsureFields: [], sourceLine: null, eventId: null, ...extra,
});
const ready = (id, items) => ({ id, status: 'READY', items });

test('카드의 날짜: 하루 종일이면 날짜만, 여러 날이면 두 날짜를 보인다', () => {
  assert.equal(whenText(item('a')), '2027년 1월 15일 (금) 오후 2시 ~ 오후 3시 30분');
  assert.equal(whenText(item('a', { endDt: '2027-01-16T01:00:00' })), '2027년 1월 15일 (금) 오후 2시 ~ 2027년 1월 16일 (토) 오전 1시');
  assert.equal(whenText(item('a', { endDt: '2027-01-15T14:00:00' })), '2027년 1월 15일 (금) 오후 2시');
  assert.equal(whenText(item('a', { allDayYn: 'Y', startDt: '2027-01-15T00:00:00', endDt: '2027-01-15T23:59:00' })), '2027년 1월 15일 (금)');
  assert.equal(whenText(item('a', { allDayYn: 'Y', startDt: '2027-01-15T00:00:00', endDt: '2027-01-17T23:59:00' })), '2027년 1월 15일 (금) ~ 2027년 1월 17일 (일)');
  assert.equal(whenText(item('a', { startDt: null, endDt: null })), '날짜 없음');
});

test('확인 필요는 칸이 속한 줄에 붙고, 있는 카드는 모두 저장에서 빠진다', () => {
  assert.deepEqual(unsureParts(item('a', { unsureFields: ['endDt', 'calendarId'] })), { title: false, when: true, memo: false, calendar: true });
  const x = ready('x', [item('a'), item('b', { unsureFields: ['title'] }), item('c', { status: 'SAVED' }), item('d', { calendarId: null })]);
  assert.deepEqual(sureItems(x).map((i) => i.id), ['a', 'd']);
});

test('남은 것: 뽑는 중, 실패, 열린 후보가 있는 것만 센다', () => {
  assert.equal(isLeft({ status: 'PENDING', items: [] }), true);
  assert.equal(isLeft({ status: 'FAILED', items: [] }), true);
  assert.equal(isLeft(ready('x', [item('a'), item('b', { status: 'SAVED' })])), true);
  assert.equal(isLeft(ready('x', [item('a', { status: 'SAVED' })])), false);
  assert.equal(isLeft(ready('x', [])), false);
  assert.equal(rowText(ready('x', [item('a'), item('b', { status: 'DISCARDED' })])), '확인할 일정 1개');
});

test('목록을 다시 읽어도 0개로 끝난 것과 아직 뽑는 중으로 아는 것은 남는다', () => {
  const nothing = ready('none', []);
  const pending = { id: 'p', status: 'PENDING', items: [] };
  const old = ready('old', [item('a')]);
  const fresh = ready('fresh', [item('b')]);
  assert.deepEqual(mergeList([nothing, pending, old], [fresh]).map((x) => x.id), ['none', 'p', 'fresh']);
  assert.deepEqual(mergeList([pending], [{ ...fresh, id: 'p' }]).map((x) => x.status), ['READY']);
  assert.deepEqual(mergeList(null, [fresh]), [fresh]);
});

test('고친 칸만 보낸다. 날짜 칸의 분까지 값과 서버의 초까지 값은 같은 것으로 본다', () => {
  const initial = draftOf(item('a', { memo: '지어낸 메모' }), 'fake-a');
  assert.equal(candidateChanges(initial, { ...initial, startDt: '2027-01-15T14:00' }), null);
  assert.deepEqual(candidateChanges(initial, { ...initial, title: ' 고친 제목 ', memo: '', endDt: '2027-01-15T16:00' }), { title: '고친 제목', memo: null, endDt: '2027-01-15T16:00:00' });
  assert.equal(candidateChanges(initial, { ...initial, title: '  ' }), null, '비운 제목은 서버가 받지 않는다');
  assert.deepEqual(candidateBody(draftOf(item('a'), null)), {
    title: '지어낸 모임', memo: null, calendarId: null, color: null, allDayYn: 'N', startDt: '2027-01-15T14:00:00', endDt: '2027-01-15T15:30:00',
  });
});

test('오류 글: 화면이 아는 코드는 화면의 글, 모르는 코드는 서버의 글, 끊김은 모른다는 글', () => {
  assert.equal(errorText({ status: 429, code: 'PLAN058', detail: '서버 글' }), '오늘은 더 뽑을 수 없어요. 내일 다시 해 주세요.');
  for (const code of ['PLAN063', 'PLAN067']) assert.equal(errorText({ status: 400, code }), '음성은 3분, 10MB까지 보낼 수 있어요.');
  assert.match(errorText({ status: 400, code: 'PLAN062' }), /WebM, Ogg, MP4/);
  assert.match(errorText({ status: 400, code: 'PLAN064' }), /^지금은 음성을 받을 수 없어요/);
  assert.equal(errorText({ status: 400, code: 'PLAN048', detail: '지어낸 까닭' }), '지어낸 까닭');
  assert.equal(saveErrorText(new TypeError('Failed to fetch')), '저장됐는지 알 수 없어요. 달력에서 확인해 주세요.');
  assert.match(sendErrorText({ status: 502 }), /^보냈는지 알 수 없어요/);
  assert.match(sendErrorText({ status: 404, code: 'PLAN059' }), /다시 보내면 새로 찾아요/);
});

test('다시 보내기는 다시 보내 볼 만할 때만, 다시 시도는 한도와 횟수를 넘으면 없앤다', () => {
  const worth = [{}, { status: 502 }, { status: 503, code: 'PLAN055' }, { status: 409, code: 'PLAN057' }, { status: 404, code: 'PLAN059' }, { status: 429 }];
  const useless = [{ status: 429, code: 'PLAN058' }, { status: 400, code: 'PLAN062' }, { status: 413, code: 'PLAN067' }];
  assert.deepEqual(worth.map(canResend), worth.map(() => true));
  assert.deepEqual(useless.map(canResend), useless.map(() => false));
  assert.deepEqual(['PLAN058', 'PLAN065', 'PLAN057'].map((code) => endsRetry({ code })), [true, true, false]);
});

test('404는 코드로 가른다: 기능이 꺼진 것과 뽑기 하나가 없는 것', () => {
  assert.equal(isOff({ status: 404, code: 'COMMON404' }), true);
  assert.equal(isOff({ status: 404 }), true);
  assert.equal(isOff({ status: 404, code: 'PLAN059' }), false);
});

test('음성 파일은 크기와 아는 형식만 보고, 글은 글자 수로 센다', () => {
  assert.equal(checkAudioFile({ size: 1, type: 'audio/webm' }), null);
  assert.equal(checkAudioFile({ size: 1, type: 'video/mp4' }), null);
  assert.equal(checkAudioFile({ size: 1, type: '' }), null);
  assert.match(checkAudioFile({ size: 1, type: 'image/png' }), /음성만/);
  assert.match(checkAudioFile({ size: 10 * 1024 * 1024 + 1, type: 'audio/webm' }), /10MB/);
  assert.equal(textLength(' 가나😀 '), 3);
});
