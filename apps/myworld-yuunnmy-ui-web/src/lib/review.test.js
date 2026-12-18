import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  createBody, createReviewLoader, draftPath, focusDirAfterMove, formFromReview, movedPhotoIds, parseRoute, patchBody, pollStep, photoUrl, precheckPhoto, validateForm,
} from './review.js';

const review = {
  storeName: '가상 식당', category: '맛집', sponsoredYn: 'Y', sponsorText: null,
  memo: { menu: '국수', price: '9000원', taste: '', good: '', bad: '', waiting: '', etc: '' },
};

test('서버 리뷰를 폼으로 옮기면 빈 값은 빈 글', () => {
  const form = formFromReview(review);
  assert.equal(form.sponsorText, '');
  assert.equal(form.memo.taste, '');
  assert.deepEqual(formFromReview(null).memo.etc, '');
  assert.equal(formFromReview({}).sponsoredYn, 'N');
});

test('만들기 본문은 폼 전체, 가게 이름 앞뒤 공백은 뗀다', () => {
  const body = createBody({ ...formFromReview(review), storeName: '  가상 식당 ' });
  assert.equal(body.storeName, '가상 식당');
  assert.equal(body.memo.menu, '국수');
});

test('PATCH 본문은 바뀐 칸만, 메모는 한 칸이라도 바뀌면 통째로', () => {
  const form = formFromReview(review);
  assert.equal(patchBody(review, form), null);
  assert.deepEqual(patchBody(review, { ...form, sponsoredYn: 'N' }), { sponsoredYn: 'N' });
  const memoChanged = patchBody(review, { ...form, memo: { ...form.memo, taste: '담백함' } });
  assert.deepEqual(Object.keys(memoChanged), ['memo']);
  assert.equal(memoChanged.memo.menu, '국수');
  assert.equal(memoChanged.memo.taste, '담백함');
});

test('입력 길이 검사', () => {
  const form = formFromReview(review);
  assert.deepEqual(validateForm(form), {});
  assert.ok(validateForm({ ...form, storeName: '   ' }).storeName);
  assert.ok(validateForm({ ...form, storeName: 'a'.repeat(101) }).storeName);
  assert.ok(validateForm({ ...form, category: 'a'.repeat(51) }).category);
  assert.ok(validateForm({ ...form, sponsorText: 'a'.repeat(301) }).sponsorText);
  assert.ok(validateForm({ ...form, memo: { ...form.memo, etc: 'a'.repeat(2001) } })['memo.etc']);
});

test('사진 순서 바꾸기는 전체 id 순서를 돌려주고 끝에서는 null', () => {
  const photos = [{ photoId: 'a' }, { photoId: 'b' }, { photoId: 'c' }];
  assert.deepEqual(movedPhotoIds(photos, 0, 1), ['b', 'a', 'c']);
  assert.deepEqual(movedPhotoIds(photos, 2, -1), ['a', 'c', 'b']);
  assert.equal(movedPhotoIds(photos, 0, -1), null);
  assert.equal(movedPhotoIds(photos, 2, 1), null);
});

test('사진을 맨 끝·맨 위로 옮기면 포커스는 반대 방향 버튼으로 간다', () => {
  assert.equal(focusDirAfterMove(3, 0, 1), 1);
  assert.equal(focusDirAfterMove(3, 1, 1), -1);
  assert.equal(focusDirAfterMove(3, 1, -1), 1);
  assert.equal(focusDirAfterMove(3, 2, -1), -1);
  assert.equal(focusDirAfterMove(2, 0, 1), -1);
});

test('올리기 전 검사: 20MB 넘으면 REVIEW014, 모르는 형식은 REVIEW013, type이 비면 서버에 맡긴다', () => {
  assert.equal(precheckPhoto({ size: 21 * 1024 * 1024, type: 'image/jpeg' }), 'REVIEW014');
  assert.equal(precheckPhoto({ size: 10, type: 'image/gif' }), 'REVIEW013');
  assert.equal(precheckPhoto({ size: 10, type: 'image/HEIC' }), null);
  assert.equal(precheckPhoto({ size: 10, type: '' }), null);
});

test('초안 기다리기 판단', () => {
  const base = { startedAt: 0, startVersion: 1, maxMs: 1000 };
  assert.equal(pollStep({ ...base, now: 500, review: { draftingYn: 'Y' } }), 'wait');
  assert.equal(pollStep({ ...base, now: 1000, review: { draftingYn: 'Y' } }), 'timeout');
  assert.equal(pollStep({ ...base, now: 10, review: { draftingYn: 'N', draftError: '실패' } }), 'failed');
  assert.equal(pollStep({ ...base, now: 10, review: { draftingYn: 'N', latestDraftVersion: 2 } }), 'done');
  assert.equal(pollStep({ ...base, now: 10, review: { draftingYn: 'N', latestDraftVersion: 1 } }), 'idle');
  assert.equal(pollStep({ ...base, startVersion: null, now: 10, review: { draftingYn: 'N', latestDraftVersion: 1 } }), 'done');
});

test('주소 읽기', () => {
  assert.deepEqual(parseRoute('/'), { name: 'list' });
  assert.deepEqual(parseRoute('/reviews/new'), { name: 'new' });
  assert.deepEqual(parseRoute('/reviews/01ABC'), { name: 'review', id: '01ABC' });
  assert.deepEqual(parseRoute('/reviews/01ABC/drafts/3'), { name: 'draft', id: '01ABC', version: 3 });
  assert.deepEqual(parseRoute('/reviews/01ABC/drafts/x'), { name: 'list' });
  assert.deepEqual(parseRoute('/nope'), { name: 'list' });
  assert.deepEqual(parseRoute('/admin/access'), { name: 'adminAccess' });
  assert.deepEqual(parseRoute('/admin/access/'), { name: 'adminAccess' });
  assert.deepEqual(parseRoute('/admin'), { name: 'list' });
  assert.deepEqual(parseRoute('/admin/access/x'), { name: 'list' });
  assert.equal(draftPath('a b', 2), '/reviews/a%20b/drafts/2');
});

test('사진을 바꾼 뒤 다시 읽기는 저장하지 않은 폼을 덮지 않는다', async () => {
  const server = { ...review, photos: [{ photoId: 'p1' }] };
  let form = { ...formFromReview(review), storeName: '고치는 중' };
  let current = null;
  let drafts = null;
  const loader = createReviewLoader({
    reviews: { get: async () => server, drafts: async () => [] },
    reviewId: 'r1',
    setReview: (r) => { current = r; },
    setForm: (f) => { form = f; },
    setDrafts: (d) => { drafts = d; },
  });
  await loader.reloadReview();
  assert.equal(form.storeName, '고치는 중');
  assert.deepEqual(current.photos, [{ photoId: 'p1' }]);
  assert.equal(drafts, null);
  await loader.load();
  assert.equal(form.storeName, '가상 식당');
  assert.deepEqual(drafts, []);
});

test('사진 주소에 크기를 붙인다(쿼리가 있으면 &로)', () => {
  assert.equal(photoUrl('/api/v1/yuunnmy/review/reviews/R1/photos/P1', 'thumb'), '/api/v1/yuunnmy/review/reviews/R1/photos/P1?size=thumb');
  assert.equal(photoUrl('/api/v1/yuunnmy/review/reviews/R1/photos/P1', 'preview'), '/api/v1/yuunnmy/review/reviews/R1/photos/P1?size=preview');
  assert.equal(photoUrl('http://gw/api/x/photos/P1?v=2', 'thumb'), 'http://gw/api/x/photos/P1?v=2&size=thumb');
  assert.equal(photoUrl('http://gw/api/x/photos/P1?v=2', 'preview'), 'http://gw/api/x/photos/P1?v=2&size=preview');
  assert.equal(photoUrl('/x?', 'preview'), '/x?size=preview');
  assert.equal(photoUrl('/x?size=thumb', 'thumb'), '/x?size=thumb');
  assert.equal(photoUrl('/x?v=1&size=thumb', 'thumb'), '/x?v=1&size=thumb');
  assert.equal(photoUrl('/x#a', 'preview'), '/x?size=preview#a');
  assert.equal(photoUrl('', 'thumb'), '');
  assert.equal(photoUrl(null, 'preview'), null);
});

test('모르는 사진 크기는 원본으로 빠지지 않게 바로 실패한다', () => {
  assert.throws(() => photoUrl('/x', 'original'), /알 수 없는 사진 크기/);
  assert.throws(() => photoUrl('/x'), /알 수 없는 사진 크기/);
});
