import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  createBody, formAfterSave, createReviewLoader, draftPath, firstErrorField, focusDirAfterMove, formFromReview, isAdminRoute, isLocked, lockedNotice, movePhotoTo, movedPhotoIds, resolveConceptId, parseRoute, patchBody, pollStep, photoMovedText, photoUrl, precheckPhoto, validateForm,
} from './review.js';
import { editHead, headSlot } from './vlog.js';
import { addressPlace, manualAfterPlaceChange, manualFromPlace, placeSaveNotice } from './place.js';

const review = {
  storeName: '가상 식당', category: '맛집', location: '', sponsoredYn: 'Y', sponsorText: null,
  points: ['메뉴: 지어낸 국수', '가격: 9,000원'], conceptId: 'c1', conceptName: '털털한',
  menus: [{ name: '지어낸 국수', price: '9,000원' }, { name: '지어낸 만두', price: null }], place: null,
};
const place = { name: '지어낸 국수집', category: '음식점', address: '지어낸동 1', roadAddress: '지어낸로 1', mapx: '1', mapy: '2', link: 'https://example.com/p' };
const concepts = [{ id: 'c1', name: '털털한' }, { id: 'c2', name: '단정한' }];

test('서버 리뷰를 폼으로 옮기면 빈 값은 빈 글, 포인트가 없으면 빈 줄 하나', () => {
  const form = formFromReview(review);
  assert.equal(form.sponsorCode, '');
  assert.equal(form.location, '');
  assert.deepEqual(form.points, ['메뉴: 지어낸 국수', '가격: 9,000원']);
  assert.equal(form.conceptId, 'c1');
  assert.deepEqual(formFromReview(null).points, ['']);
  assert.equal('sponsoredYn' in formFromReview(review), false);
  assert.equal(formFromReview({}).conceptId, '');
});

test('만들기 본문은 points·conceptId만 보내고 memo·location은 없다', () => {
  const body = createBody({ ...formFromReview(review), storeName: '  가상 식당 ', location: ' 지어낸 동 1번지 ', points: [' 하나 ', '', '둘\n셋'] });
  assert.equal(body.storeName, '가상 식당');
  assert.equal('location' in body, false);
  assert.deepEqual(body.points, ['하나', '둘', '셋']);
  assert.equal(body.conceptId, 'c1');
  assert.equal('memo' in body, false);
  assert.equal('conceptId' in createBody({ ...formFromReview(null), storeName: 'a', points: ['b'] }), false);
});

test('PATCH 본문은 바뀐 칸만, 포인트는 정리한 값이 바뀌면 통째로', () => {
  const form = formFromReview(review);
  assert.equal(patchBody(review, form), null);
  assert.equal(patchBody(review, { ...form, points: [...form.points, '  '] }), null);
  assert.deepEqual(patchBody(review, { ...form, points: ['메뉴: 지어낸 국수'] }), { points: ['메뉴: 지어낸 국수'] });
  assert.deepEqual(patchBody(review, { ...form, conceptId: 'c2' }), { conceptId: 'c2' });
  /* 위치는 새로 적어 보내지 않는다(칸이 없다) */
  assert.equal(patchBody(review, { ...form, location: '지어낸 역 앞' }), null);
  assert.equal('memo' in (patchBody(review, { ...form, storeName: '바뀜' }) ?? {}), false);
});

test('예전 위치는 지웠을 때만 빈 글자로 보낸다(T-40an)', () => {
  const old = { ...review, location: '지어낸시 지어낸구 지어낸로 1' };
  const form = formFromReview(old);
  assert.equal(form.location, '지어낸시 지어낸구 지어낸로 1');
  assert.equal(patchBody(old, form), null);
  assert.deepEqual(patchBody(old, { ...form, location: '' }), { location: '' });
  assert.equal(patchBody(review, { ...formFromReview(review), location: '' }), null);
});

test('입력 검사: 가게 이름, 포인트, 컨셉. 위치는 보지 않는다', () => {
  const form = formFromReview(review);
  assert.deepEqual(validateForm(form, { concepts }), {});
  assert.ok(validateForm({ ...form, storeName: '   ' }).storeName);
  assert.ok(validateForm({ ...form, storeName: 'a'.repeat(101) }).storeName);
  assert.ok(validateForm({ ...form, category: 'a'.repeat(51) }).category);
  assert.equal(validateForm({ ...form, location: 'a'.repeat(101) }).location, undefined);
  assert.ok(validateForm({ ...form, points: ['', ' '] }).points);
  assert.ok(validateForm({ ...form, points: ['a'.repeat(201)] })['points.0']);
  /* 고를 컨셉이 있으면 그중 하나여야 한다(보관된 예전 컨셉이면 다시 고른다). 목록이 비면 막지 않는다 */
  assert.ok(validateForm({ ...form, conceptId: '' }, { concepts }).conceptId);
  assert.ok(validateForm({ ...form, conceptId: 'old' }, { concepts }).conceptId);
  assert.equal(validateForm({ ...form, conceptId: '' }, { concepts: [] }).conceptId, undefined);
});

test('메뉴·장소: 만들기 본문에 정리한 menus, 고른 place만', () => {
  const form = formFromReview(review);
  assert.deepEqual(form.menus, [{ name: '지어낸 국수', price: '9,000원' }, { name: '지어낸 만두', price: '' }]);
  assert.deepEqual(form.places, []);
  const body = createBody({ ...form, menus: [...form.menus, { name: '', price: '' }] });
  assert.deepEqual(body.menus, [{ name: '지어낸 국수', price: '9,000원' }, { name: '지어낸 만두', price: null }]);
  assert.equal('place' in body, false);
  assert.deepEqual(createBody(editHead(form, { place })).place, place);
});

test('메뉴·장소 PATCH: 바뀐 메뉴는 통째로, 장소를 고르면 값, 지우면 null', () => {
  const form = formFromReview(review);
  assert.deepEqual(patchBody(review, { ...form, menus: [{ name: '지어낸 국수', price: '' }] }), { menus: [{ name: '지어낸 국수', price: null }] });
  assert.deepEqual(patchBody(review, editHead(form, { place })), { place });
  const withPlace = { ...review, place };
  assert.equal(patchBody(withPlace, formFromReview(withPlace)), null);
  assert.deepEqual(patchBody(withPlace, editHead(formFromReview(withPlace), { place: null })), { place: null });
});

test('메뉴 검사: 비면 막고, 가격만 있는 줄은 그 줄 이름 칸', () => {
  const form = formFromReview(review);
  assert.ok(validateForm({ ...form, menus: [{ name: ' ', price: '' }] }).menus);
  assert.ok(validateForm({ ...form, menus: [{ name: '', price: '1,000원' }] })['menus.0']);
  assert.equal(firstErrorField({ menus: 'x', points: 'y' }), 'menus');
  assert.equal(firstErrorField({ 'menuPrice.0': 'x', 'menus.2': 'y', points: 'z' }), 'menuPrice-0');
  assert.equal(firstErrorField({ 'menuPrice.1': 'x', 'menus.1': 'y' }), 'menus-1');
  assert.equal(firstErrorField({ 'menus.1': 'x', storeName: 'y' }), 'storeName');
});

test('첫 오류 칸은 화면 위에서부터', () => {
  assert.equal(firstErrorField({ conceptId: 'x', storeName: 'y' }), 'storeName');
  assert.equal(firstErrorField({ conceptId: 'x', 'points.3': 'y', 'points.1': 'z' }), 'points-1');
  assert.equal(firstErrorField({ points: 'x', 'points.2': 'y' }), 'points');
  assert.equal(firstErrorField({}), null);
});

test('사진 순서 바꾸기는 전체 id 순서를 돌려주고 끝에서는 null', () => {
  const photos = [{ photoId: 'a' }, { photoId: 'b' }, { photoId: 'c' }];
  assert.deepEqual(movedPhotoIds(photos, 0, 1), ['b', 'a', 'c']);
  assert.deepEqual(movedPhotoIds(photos, 2, -1), ['a', 'c', 'b']);
  assert.equal(movedPhotoIds(photos, 0, -1), null);
  assert.equal(movedPhotoIds(photos, 2, 1), null);
});

test('끌어 놓기: from 자리 사진을 to 자리로', () => {
  const photos = [{ photoId: 'a' }, { photoId: 'b' }, { photoId: 'c' }, { photoId: 'd' }];
  assert.deepEqual(movePhotoTo(photos, 0, 2), ['b', 'c', 'a', 'd']);
  assert.deepEqual(movePhotoTo(photos, 3, 0), ['d', 'a', 'b', 'c']);
  assert.equal(movePhotoTo(photos, 1, 1), null);
  assert.equal(movePhotoTo(photos, 1, 4), null);
});

test('고친·보관된 컨셉 버전은 같은 이름의 지금 컨셉으로, 없으면 다시 고르기', () => {
  const list = [{ id: 'v2', name: '털털한' }, { id: 'd1', name: '단정한' }];
  assert.equal(resolveConceptId('v2', '털털한', list), 'v2');
  assert.equal(resolveConceptId('v1', '털털한', list), 'v2');
  assert.equal(resolveConceptId('v1', '사라진', list), '');
  assert.equal(resolveConceptId('', null, list), '');
  assert.equal(resolveConceptId(null, null, []), '');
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
  assert.equal(precheckPhoto({ size: 10, type: 'image/heif' }), null);
});

test('초안 기다리기 판단', () => {
  assert.equal(pollStep({ startVersion: 1, review: { draftingYn: 'Y' } }), 'wait');
  assert.equal(pollStep({ startVersion: 1, review: { draftingYn: 'N', draftError: '실패' } }), 'failed');
  assert.equal(pollStep({ startVersion: 1, review: { draftingYn: 'N', latestDraftVersion: 2 } }), 'done');
  assert.equal(pollStep({ startVersion: 1, review: { draftingYn: 'N', latestDraftVersion: 1 } }), 'idle');
  assert.equal(pollStep({ startVersion: null, review: { draftingYn: 'N', latestDraftVersion: 1 } }), 'done');
});

test('주소 읽기', () => {
  assert.deepEqual(parseRoute('/'), { name: 'list' });
  assert.deepEqual(parseRoute('/reviews/new'), { name: 'new' });
  assert.deepEqual(parseRoute('/autopost'), { name: 'autopost' });
  assert.deepEqual(parseRoute('/autopost/x'), { name: 'list' });
  assert.deepEqual(parseRoute('/reviews/01ABC'), { name: 'review', id: '01ABC' });
  assert.deepEqual(parseRoute('/reviews/01ABC/drafts/3'), { name: 'draft', id: '01ABC', version: 3 });
  assert.deepEqual(parseRoute('/reviews/01ABC/drafts/x'), { name: 'list' });
  assert.deepEqual(parseRoute('/nope'), { name: 'list' });
  assert.deepEqual(parseRoute('/admin/access'), { name: 'adminAccess' });
  assert.deepEqual(parseRoute('/admin/access/'), { name: 'adminAccess' });
  assert.deepEqual(parseRoute('/admin'), { name: 'list' });
  assert.deepEqual(parseRoute('/admin/access/x'), { name: 'list' });
  assert.deepEqual(parseRoute('/admin/concepts'), { name: 'adminConcepts' });
  assert.deepEqual(parseRoute('/admin/style-guide'), { name: 'adminStyleGuide' });
  assert.deepEqual(parseRoute('/reviews/%E0%A4%A'), { name: 'list' });
  assert.equal(isAdminRoute('adminConcepts'), true);
  assert.equal(isAdminRoute('review'), false);
  /* 협찬처 관리 화면은 없앴다(T-40bo): 목록으로 */
  assert.deepEqual(parseRoute('/admin/sponsors'), { name: 'list' });
  assert.deepEqual(parseRoute('/admin/sponsor-templates'), { name: 'adminSponsorTemplates' });
  assert.equal(isAdminRoute('adminSponsorTemplates'), true);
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

test('순서를 바꾸면 aria-live로 몇 번째에서 몇 번째로 옮겼는지 읽힌다', () => {
  assert.equal(photoMovedText(1, 0, '02_fake.jpg'), '2번째 사진(02_fake.jpg)을 1번째로 옮겼어요.');
  assert.equal(photoMovedText(0, 2), '1번째 사진을 3번째로 옮겼어요.');
});

test('협찬 코드(T-40bo·T-40bh): 늘 담고, 바뀌면 PATCH(비우면 null), sponsoredYn은 보내지 않으며 8000자를 넘으면 막는다', () => {
  const code = '<a href="https://sponsor.example.test/c/fake"><img src="https://sponsor.example.test/t.php?code=FAKE1"></a>';
  const coded = { ...review, sponsoredYn: 'Y', sponsorCode: code, sponsorId: 's1', sponsorText: '지어낸 문구' };
  const plain = { ...review, sponsoredYn: 'N', sponsorCode: null };
  assert.equal(formFromReview(coded).sponsorCode, code);
  assert.equal(formFromReview(plain).sponsorCode, '');
  assert.equal(formFromReview(null).sponsorCode, '');
  /* 협찬처·협찬 문구는 폼에도 본문에도 없다 */
  for (const key of ['sponsorId', 'sponsorText', 'sponsoredYn']) assert.equal(key in formFromReview(coded), false);
  const created = createBody({ ...formFromReview(coded), sponsorCode: `  ${code}\n` });
  assert.equal(created.sponsorCode, code);
  assert.equal('sponsoredYn' in created, false);
  assert.equal('sponsorId' in created, false);
  assert.equal('sponsorText' in created, false);
  const none = createBody({ ...formFromReview(plain), sponsorCode: '  ' });
  assert.equal('sponsorCode' in none, false);
  assert.equal('sponsoredYn' in none, false);
  const form = formFromReview(coded);
  assert.equal(patchBody(coded, form), null);
  assert.equal(patchBody(coded, { ...form, sponsorCode: `${code}\n` }), null);
  assert.deepEqual(patchBody(coded, { ...form, sponsorCode: '<img src="https://sponsor.example.test/2.gif">' }), { sponsorCode: '<img src="https://sponsor.example.test/2.gif">' });
  assert.deepEqual(patchBody(coded, { ...form, sponsorCode: '' }), { sponsorCode: null });
  assert.deepEqual(patchBody(plain, { ...formFromReview(plain), sponsorMode: 'paste', sponsorCode: code }), { sponsorCode: code });
  /* 예전 협찬 리뷰(코드 없이 sponsoredYn Y)는 코드를 건드리지 않으면 아무것도 보내지 않는다 */
  assert.equal(patchBody({ ...review, sponsoredYn: 'Y', sponsorId: 's1' }, formFromReview({ ...review, sponsoredYn: 'Y', sponsorId: 's1' })), null);
  assert.equal(validateForm({ ...form, sponsorCode: 'a'.repeat(8000) }).sponsorCode, undefined);
  assert.match(validateForm({ ...form, sponsorCode: 'a'.repeat(8001) }).sponsorCode, /8000자/);
  assert.equal(firstErrorField({ menus: 'x', sponsorCode: 'y' }), 'sponsorCode');
});

test('협찬 템플릿(T-40de): 폼 ↔ 본문, 확정 전 PATCH는 바뀐 칸만, 코드 값 오류로 포커스', () => {
  const merged = '<a href="https://sponsor.example.test/c/FAKE1"><img src="https://img.example.test/t.php?code=FAKE1"></a>';
  const byTemplate = { ...review, sponsorCode: merged, sponsorTemplateId: 't1', sponsorCodeValue: 'FAKE1', sponsorTemplateName: '지어낸 체험단' };
  const form = formFromReview(byTemplate);
  assert.deepEqual([form.sponsorMode, form.sponsorTemplateId], ['template', 't1']);
  assert.equal(patchBody(byTemplate, form), null);
  assert.deepEqual(patchBody(byTemplate, { ...form, sponsorTemplateId: 't2' }), { sponsorTemplateId: 't2' });
  /* 옛 리뷰에서 다른 칸만 고치면 협찬 칸은 담지 않는다 */
  assert.deepEqual(patchBody(byTemplate, { ...form, extraRequest: '지어낸 요청' }), { extraRequest: '지어낸 요청' });
  assert.deepEqual(patchBody(byTemplate, { ...form, sponsorMode: 'none' }), { sponsorCode: null });
  assert.deepEqual(patchBody(byTemplate, { ...form, category: '바뀐 맛집' }), { category: '바뀐 맛집' });
  const created = createBody({ ...formFromReview(null), storeName: '지어낸 국수', menus: [{ name: '지어낸 국수', price: '' }], sponsorMode: 'template', sponsorTemplateId: 't1' });
  assert.equal(created.sponsorTemplateId, 't1');
  assert.equal('sponsorCodeValue' in created, false);
  assert.equal('sponsorCode' in created, false);
  assert.equal(firstErrorField({ menus: 'x', sponsorTemplateId: 'y' }), 'sponsorTemplateId');
  assert.equal(firstErrorField({ sponsorCode: 'y', sponsorTemplateId: 'z' }), 'sponsorTemplateId');
  assert.equal(firstErrorField({ category: 'x', sponsorTemplateId: 'y' }), 'category');
});

test('확정 뒤 상태(CONFIRMED·SAVED·PUBLISHED)는 모두 잠기고 안내가 있다', () => {
  for (const s of ['CONFIRMED', 'SAVED', 'PUBLISHED']) assert.equal(isLocked(s), true, s);
  for (const s of ['UPLOADED', 'DRAFTED', undefined, null]) assert.equal(isLocked(s), false, String(s));
  assert.equal(lockedNotice('SAVED'), '이미 블로그에 넣은 리뷰예요. 고칠 수 없어요.');
  assert.equal(lockedNotice('PUBLISHED'), '이미 블로그에 넣은 리뷰예요. 고칠 수 없어요.');
  assert.ok(lockedNotice('CONFIRMED').startsWith('확정한 리뷰'));
  assert.equal(lockedNotice('DRAFTED'), '');
});

test('작가에게 추가 요청(T-40bi): 폼으로 옮기고, 만들 때 담고, 바뀌면 PATCH(비우면 null), 1000자를 넘으면 막는다', () => {
  const asked = { ...review, extraRequest: '지어낸 요청 한 줄\n지어낸 요청 두 줄' };
  assert.equal(formFromReview(review).extraRequest, '');
  assert.equal(formFromReview(asked).extraRequest, '지어낸 요청 한 줄\n지어낸 요청 두 줄');
  const created = createBody({ ...formFromReview(review), extraRequest: '  지어낸 요청\r\n둘째 줄 \n' });
  assert.equal(created.extraRequest, '지어낸 요청\n둘째 줄');
  assert.equal('extraRequest' in createBody({ ...formFromReview(review), extraRequest: '   ' }), false);
  const form = formFromReview(asked);
  assert.equal(patchBody(asked, form), null);
  assert.equal(patchBody(asked, { ...form, extraRequest: `${form.extraRequest}  ` }), null);
  assert.deepEqual(patchBody(asked, { ...form, extraRequest: '바뀐 지어낸 요청' }), { extraRequest: '바뀐 지어낸 요청' });
  assert.deepEqual(patchBody(asked, { ...form, extraRequest: ' ' }), { extraRequest: null });
  assert.equal(validateForm({ ...form, extraRequest: '가'.repeat(1000) }).extraRequest, undefined);
  assert.match(validateForm({ ...form, extraRequest: '가'.repeat(1001) }).extraRequest, /1000자/);
  assert.equal(firstErrorField({ extraRequest: 'x', conceptId: 'y' }), 'conceptId');
  assert.equal(firstErrorField({ extraRequest: 'x' }), 'extraRequest');
});

const PLACELESS = { storeName: '지어낸 국수', category: '', menus: [{ name: '지어낸 국수', price: '' }], points: ['지어낸 포인트'], conceptId: '', place: null };
const PICKED = { name: '지어낸 검색 가게', category: '음식점', address: '', roadAddress: '지어낸로 9', mapx: '1', mapy: '1', link: '' };
const byHand = (form) => editHead(form, { mode: 'manual' });
const noticeOf = (form) => ({ ...headSlot(form), storeName: form.storeName });
const withText = (original, address = '지어낸로 1') => {
  const form = formFromReview(original);
  return editHead(form, { manualPlace: { ...headSlot(form).manualPlace, address } });
};

test('저장: 검색 길에서 고른 카드가 있으면 카드를 저장하고 적다 만 글은 남긴다', () => {
  const original = { ...PLACELESS, place: PICKED };
  const form = withText(original, '지어');
  assert.equal(patchBody(original, form), null);
  assert.equal(createBody(form).place.name, PICKED.name);
  assert.equal(validateForm(form).placeAddress, undefined);
  assert.equal(headSlot(formAfterSave(original, form)).manualPlace.address, '지어');
});

test('저장: 직접 넣기 길에 글이 있으면 그 글을 장소로 보내고, 틀리면 그 칸 오류', () => {
  const original = { ...PLACELESS, place: PICKED };
  const form = withText(original);
  assert.equal(patchBody(original, byHand(form)).place.roadAddress, '지어낸로 1');
  assert.equal(createBody(byHand(form)).place.name, '지어낸 국수');
  assert.equal(headSlot(formAfterSave(original, byHand(form))).manualPlace.address, '');
  const empty = editHead(form, { manualPlace: { ...headSlot(form).manualPlace, address: '', name: '지어낸 분점' } });
  const errors = validateForm(byHand(empty));
  assert.equal(errors.placeAddress, '주소를 적어 주세요.');
  assert.equal(firstErrorField(errors), 'placeAddress');
});

test('저장: 검색 길이어도 고른 장소가 없으면 적은 글을 버리지 않는다', () => {
  const form = withText(PLACELESS);
  assert.equal(patchBody(PLACELESS, form).place.roadAddress, '지어낸로 1');
  assert.equal(validateForm(withText(PLACELESS, 'x'.repeat(201))).placeAddress, '주소는 200자까지예요.');
  assert.equal(patchBody(PLACELESS, formFromReview(PLACELESS)), null);
});

test('저장 순서: 직접 넣기에 적음 → 검색에서 고름 → 지우기 → 저장이면 장소 없이 저장되고 안내도 없다', () => {
  const original = { ...PLACELESS, place: PICKED };
  const picked = withText(original);
  const form = editHead(picked, { place: null, manualPlace: manualAfterPlaceChange(headSlot(picked).manualPlace, { cleared: true, mode: 'search' }) });
  assert.equal(placeSaveNotice(noticeOf(form), 'search'), '');
  assert.deepEqual(patchBody(original, form), { place: null });
  assert.equal('place' in createBody(form), false);
  assert.equal(validateForm(form).placeAddress, undefined);
  /* 저장 뒤에도 글은 칸에 남고 다시 저장해도 들어가지 않는다. 직접 넣기 길을 열어 글이 보이면 그 글이 저장된다 */
  const after = formAfterSave(PLACELESS, form);
  assert.equal(headSlot(after).manualPlace.address, '지어낸로 1');
  assert.equal(patchBody(PLACELESS, after), null);
  assert.equal(patchBody(PLACELESS, byHand(after)).place.roadAddress, '지어낸로 1');
});

test('저장 순서: 직접 넣기에 적음 → 검색 길로 감 → 저장이면 안내한 그 글이 저장된다', () => {
  const form = withText(PLACELESS);
  const { place } = patchBody(PLACELESS, form);
  assert.equal(place.roadAddress, '지어낸로 1');
  assert.ok(placeSaveNotice(noticeOf(form), 'search').endsWith(`${place.name}, ${place.roadAddress}`));
});

test('주소로 찾은 장소: 좌표까지 저장하고, 다시 열어 그대로 두면 보낼 것이 없고, 층·호만 고치면 좌표가 남는다(T-140b)', () => {
  const found = { address: '지어낸시 지어낸동 1-1', roadAddress: '지어낸시 지어낸로 1', building: '지어낸빌딩', mapx: '127.0000001', mapy: '37.5000001' };
  const form = editHead(formFromReview(PLACELESS), { place: addressPlace(found, PLACELESS.storeName) });
  const sent = patchBody(PLACELESS, form).place;
  assert.deepEqual(sent, { name: '지어낸 국수', category: '', address: found.address, roadAddress: found.roadAddress, mapx: found.mapx, mapy: found.mapy, link: '' });
  assert.deepEqual(createBody(form).place, sent);
  /* 저장 뒤 다시 열기 */
  const saved = { ...PLACELESS, place: sent };
  const reopened = formFromReview(saved);
  assert.deepEqual(headSlot(reopened).place, sent);
  const editing = (address, place = sent) => editHead(formFromReview({ ...saved, place }), { mode: 'manual', manualPlace: { ...manualFromPlace(place, PLACELESS.storeName), address } });
  assert.equal(patchBody(saved, editing(sent.roadAddress)), null);
  const floor = patchBody(saved, editing('지어낸시 지어낸로 1, 2층')).place;
  assert.deepEqual([floor.roadAddress, floor.mapx, floor.mapy], ['지어낸시 지어낸로 1, 2층', found.mapx, found.mapy]);
  /* 층을 적어 저장한 것을 다시 열어 층만 바꾼다 */
  const again = patchBody({ ...saved, place: floor }, editing('지어낸시 지어낸로 1, 3층', floor)).place;
  assert.deepEqual([again.roadAddress, again.mapx, again.mapy], ['지어낸시 지어낸로 1, 3층', found.mapx, found.mapy]);
  const moved = patchBody(saved, editing('지어낸시 다른로 9')).place;
  assert.deepEqual([moved.roadAddress, moved.address, moved.mapx, moved.mapy], ['지어낸시 다른로 9', '', '', '']);
});
