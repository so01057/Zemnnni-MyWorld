import { test } from 'node:test';
import assert from 'node:assert/strict';
import { editManualPlace, emptyManualPlace, manualLink, undoManualPlace } from './place.js';
import { POST_REVIEW, POST_VLOG, isEmptySlot, moveSlot, newSlot, placesErrors, placesToSave, postTypeLabel, slotField, slotsAfterSave, switchPostType } from './vlog.js';
import { errorText } from './messages.js';
import { createBody, firstErrorField, formAfterSave, formFromReview, formWhenSame, isTouched, keepUnsent, keptPlaceText, lockedNotice, patchBody, settleUndo, validateForm } from './review.js';

/* 이름·주소는 지어낸 값 */
const place = (name, roadAddress, link = '') => ({ name, category: '', address: '', roadAddress, mapx: '', mapy: '', link });
const typed = (name, address) => newSlot({ mode: 'manual', manualPlace: { ...emptyManualPlace(), name, address } });
const vlogForm = (places, more) => ({ ...formFromReview(null), postType: POST_VLOG, storeName: '지어낸 산책', points: ['지어낸 일'], conceptId: 'c1', places, ...more });
const share = (name) => ({ name, address: '지어낸로 5', link: 'https://naver.me/fake-share', split: true });

test('vlog 만들기 본문: 장소 0·1·3곳, 맛집 리뷰의 칸은 보내지 않는다', () => {
  const extra = { category: '맛집', place: place('가상 국수집', '지어낸로 9') };
  const none = createBody(vlogForm([newSlot()], extra));
  assert.deepEqual([none.postType, none.storeName, 'places' in none, 'place' in none, 'category' in none], [POST_VLOG, '지어낸 산책', false, false, false]);
  assert.deepEqual(none.menus, []);
  assert.deepEqual(createBody(vlogForm([typed('가상 책방', '지어낸로 1')], extra)).places, [place('가상 책방', '지어낸로 1')]);
  const three = [newSlot({ place: place('가상 책방', '지어낸로 1') }), typed('가상 카페', '지어낸로 2'), typed('가상 공원', '지어낸로 3')];
  assert.deepEqual(createBody(vlogForm(three)).places.map((p) => p.name), ['가상 책방', '가상 카페', '가상 공원']);
});

test('맛집 리뷰 만들기 본문에는 vlog의 칸이 없다', () => {
  const body = createBody({ ...vlogForm([typed('가상 책방', '지어낸로 1')]), postType: POST_REVIEW });
  assert.deepEqual(['postType' in body, 'places' in body, 'category' in body], [false, false, true]);
});

test('vlog 검사: 메뉴는 없어도 되고, 장소 칸의 오류와 같은 장소 둘을 알린다', () => {
  assert.deepEqual(validateForm(vlogForm([])), {});
  assert.equal(validateForm(vlogForm([], { storeName: ' ' })).storeName, '주제를 적어 주세요.');
  const half = typed('가상 책방', '');
  const errors = validateForm(vlogForm([typed('가상 카페', '지어낸로 2'), half]));
  assert.equal(errors[slotField(half, 'placeAddress')], '주소를 적어 주세요.');
  assert.equal(firstErrorField(errors, POST_VLOG), slotField(half, 'placeAddress'));
  assert.match(placesErrors([typed('가상 책방', '지어낸로 1'), typed('가상 책방', '지어낸로 1')]).places, /1번째와 2번째/);
  assert.deepEqual(placesErrors([typed('가상 책방', '지어낸로 1'), typed('가상 책방', '지어낸로 2')]), {});
});

test('글 종류를 오가도 두 종류의 칸이 모두 남는다', () => {
  const review = { ...formFromReview(null), storeName: '가상 국수집', category: '맛집', place: place('가상 국수집', '지어낸로 9'), menus: [{ name: '가상 국수', price: '' }] };
  const vlog = switchPostType(review, POST_VLOG, 'search').form;
  assert.deepEqual(placesToSave(vlog.places).map((p) => p.name), ['가상 국수집']);
  const more = { ...vlog, places: [...vlog.places, typed('가상 카페', '지어낸로 2')] };
  const back = switchPostType(more, POST_REVIEW, 'search').form;
  assert.deepEqual([back.place, back.menus, back.category], [review.place, review.menus, '맛집']);
  assert.equal(switchPostType(back, POST_VLOG, 'search').form.places, more.places);
});

test('글 종류를 바꾼 PATCH는 그 종류의 장소를 함께 보내고, 같으면 보내지 않는다', () => {
  const saved = { postType: POST_VLOG, storeName: '지어낸 산책', points: ['지어낸 일'], conceptId: 'c1', menus: [], places: [place('가상 책방', '지어낸로 1'), place('가상 카페', '지어낸로 2')] };
  const form = formFromReview(saved);
  assert.equal(patchBody(saved, form), null);
  assert.deepEqual(patchBody(saved, { ...form, places: moveSlot(form.places, 1, -1) }).places.map((p) => p.name), ['가상 카페', '가상 책방']);
  assert.deepEqual(patchBody(saved, { ...form, places: [] }), { places: [] });
  const turned = patchBody({ ...saved, postType: POST_REVIEW, places: [], place: null }, { ...form, places: [] });
  assert.deepEqual([turned.postType, turned.places], [POST_VLOG, []]);
});

test('저장 뒤: 적은 장소는 카드가 되고 빈 칸은 빠지며, 맛집 리뷰의 칸은 남는다', () => {
  const form = vlogForm([newSlot(), typed('가상 책방', '지어낸로 1')], { category: '맛집' });
  const after = formAfterSave({ postType: POST_VLOG, storeName: '지어낸 산책', places: [place('가상 책방', '지어낸로 1')] }, form, 'search');
  assert.deepEqual([after.places.length, after.places[0].place.name, after.places[0].manualPlace.address, after.category], [1, '가상 책방', '', '맛집']);
  assert.equal(slotsAfterSave([newSlot()]).length, 0);
  assert.equal(keepUnsent(formFromReview(null), form).places, form.places);
});

test('한 장소의 되돌리기는 다른 장소를 건드리지 않고, 다른 칸을 고치면 사라진다', () => {
  const [a, b] = [typed('가상 책방', '지어낸로 1'), typed('가상 카페', '지어낸로 2')];
  const base = vlogForm([a, b]);
  const edit = (form, key, change) => settleUndo(form, { ...form, places: form.places.map((s) => (s.key === key ? { ...s, manualPlace: change(s.manualPlace) } : s)) });
  const shared = edit(base, b.key, (m) => editManualPlace(m, share('가상 공원'), ''));
  assert.equal(shared.places[1].manualPlace.undo.kind, 'share');
  const undone = edit(shared, b.key, (m) => undoManualPlace(m, ''));
  assert.equal(undone.places[0], a);
  assert.deepEqual([undone.places[1].manualPlace.name, undone.places[1].manualPlace.address], ['가상 카페', '지어낸로 2']);
  /* 이름 바꾸기도 장소마다 따로 */
  const renamed = edit(shared, b.key, (m) => editManualPlace(m, { name: '다른 이름' }, ''));
  assert.deepEqual([manualLink(renamed.places[1].manualPlace, ''), renamed.places[1].manualPlace.undo.kind, renamed.places[0]], ['', 'name', a]);
  assert.equal(edit(shared, a.key, (m) => editManualPlace(m, { address: '지어낸로 7' }, '')).places[1].manualPlace.undo, null);
  assert.equal(settleUndo(shared, { ...shared, storeName: '다른 주제' }).places[1].manualPlace.undo, null);
});

test('저장된 글과 같은 글이 칸에 있으면 그대로라고 알리고 카드를 되돌린다(장소마다)', () => {
  const [one, two] = [place('가상 책방', '지어낸로 1'), place('가상 카페', '지어낸로 2')];
  const saved = { postType: POST_VLOG, storeName: '지어낸 산책', points: ['지어낸 일'], conceptId: 'c1', places: [one, two] };
  const form = formFromReview(saved);
  assert.equal(keptPlaceText(saved, form, 'search'), '');
  const slot = { ...form.places[0], place: { ...place('고른 다른 곳', '지어낸로 8'), mapx: '1270000000', mapy: '375000000' }, mode: 'manual', manualPlace: { ...emptyManualPlace(), name: one.name, address: one.roadAddress } };
  const mixed = { ...form, places: [slot, form.places[1]] };
  assert.equal(patchBody(saved, mixed), null);
  assert.equal(keptPlaceText(saved, mixed, 'search'), '장소는 저장된 그대로예요: 가상 책방, 지어낸로 1');
  assert.deepEqual(formAfterSave(saved, mixed, 'search').places.map((s) => s.place.name), ['가상 책방', '가상 카페']);
});

test('맛집 리뷰도 저장된 글과 같으면 고른 카드를 대신 저장하지 않는다', () => {
  const saved = { storeName: '가상 국수집', menus: [{ name: '가상 국수' }], points: ['맛'], conceptId: 'c1', place: place('가상 국수집', '지어낸로 1') };
  const form = { ...formFromReview(saved), place: { ...place('고른 본점', '지어낸로 8'), mapx: '1270000000', mapy: '375000000' }, manualPlace: { ...emptyManualPlace(), address: '지어낸로 1' } };
  assert.equal(patchBody(saved, form, 'manual'), null);
  assert.equal(keptPlaceText(saved, form, 'manual'), '장소는 저장된 그대로예요: 가상 국수집, 지어낸로 1');
  assert.equal(formAfterSave(saved, form, 'manual').place.name, '가상 국수집');
});

test('빈 칸과 글 종류만 바꾼 새 글은 적은 것으로 치지 않는다', () => {
  assert.equal(isEmptySlot(newSlot()), true);
  assert.equal(isTouched({ ...formFromReview(null), postType: POST_VLOG, places: [newSlot()] }), false);
  assert.equal(isTouched(vlogForm([])), true);
  assert.deepEqual([postTypeLabel({ postType: POST_VLOG }), postTypeLabel({})], ['vlog', '맛집 리뷰']);
});

test('vlog의 오류와 안내는 "포인트" 대신 카드 이름으로 부르고, 맛집 리뷰는 그대로다', () => {
  const empty = vlogForm([], { points: [''] });
  assert.equal(validateForm(empty).points, '그날 있었던 일을 한 줄 이상 적어 주세요.');
  assert.equal(validateForm({ ...empty, points: Array(16).fill('지어낸 일') }).points, '그날 있었던 일은 15줄까지예요.');
  assert.equal(validateForm({ ...empty, postType: POST_REVIEW }).points, '포인트를 한 줄 이상 적어 주세요.');
  assert.equal(lockedNotice('CONFIRMED', true), '확정한 vlog예요. 메뉴·그날 있었던 일·사진·초안을 더 고칠 수 없어요.');
  assert.equal(lockedNotice('CONFIRMED'), '확정한 리뷰예요. 메뉴·포인트·사진·초안을 더 고칠 수 없어요.');
});

/* 서버(reviews/posttype.go applyPostType)의 규칙: 저장된 장소가 둘 이상이면 종류를 바꾸지 않는다 */
const serverPatch = (saved, body) => {
  if (body.postType && body.postType !== saved.postType && saved.places.length > 1) throw Object.assign(new Error('409'), { code: 'REVIEW047' });
  const next = { ...saved, ...body };
  return next.postType === POST_VLOG ? { ...next, place: null } : { ...next, places: [] };
};

test('저장된 장소가 둘인데 하나를 지우고 바로 맛집 리뷰로 바꾸면 할 일을 알리고, 그대로 따라 하면 바뀐다', () => {
  const [one, two] = [place('가상 책방', '지어낸로 1'), place('가상 카페', '지어낸로 2')];
  let saved = { postType: POST_VLOG, storeName: '지어낸 산책', points: ['지어낸 일'], conceptId: 'c1', menus: [{ name: '가상 국수' }], places: [one, two], place: null };
  /* 이 화면에서 만든 글은 만들기 전에 맛집 리뷰를 본 채로 이어진다 */
  const fresh = switchPostType(formFromReview(null), POST_VLOG, 'search').form;
  for (const start of [formFromReview(saved), formAfterSave(saved, { ...fresh, places: formFromReview(saved).places }, 'search')]) {
    let server = saved;
    /* 두 곳인 채 맛집 리뷰를 한 번 보고 와도 같다 */
    let form = switchPostType(switchPostType(start, POST_REVIEW, 'search').form, POST_VLOG, 'search').form;
    form = { ...form, places: form.places.slice(1) };
    form = switchPostType(form, POST_REVIEW, 'search').form;
    let refused = null;
    try { serverPatch(server, patchBody(server, form, 'search')); } catch (e) { refused = e; }
    assert.equal(errorText(refused), '저장된 장소가 여러 곳이라 바꿀 수 없어요. vlog인 채로 장소를 한 곳으로 줄여 저장한 뒤 바꿔 주세요.');

    form = switchPostType(form, POST_VLOG, 'search').form;
    const body = patchBody(server, form, 'search');
    assert.deepEqual(body, { places: [two] });
    server = serverPatch(server, body);
    form = formAfterSave(server, form, 'search');
    form = switchPostType(form, POST_REVIEW, 'search').form;
    assert.deepEqual(patchBody(server, form, 'search').place, two);
    server = serverPatch(server, patchBody(server, form, 'search'));
    assert.deepEqual([server.postType, server.place, server.places], [POST_REVIEW, two, []]);
  }
});

test('간 곳을 줄인 뒤 맛집 리뷰로 가면 빈 장소만 채우고, 적어 둔 장소는 덮지 않는다', () => {
  const two = formFromReview({ postType: POST_VLOG, places: [place('가상 책방', '지어낸로 1'), place('가상 카페', '지어낸로 2')] });
  const seen = switchPostType(two, POST_REVIEW, 'search').form;
  assert.equal(seen.place, null);
  const one = (form) => { const back = switchPostType(form, POST_VLOG, 'search').form; return switchPostType({ ...back, places: back.places.slice(0, 1) }, POST_REVIEW, 'search').form; };
  assert.equal(one(seen).place.name, '가상 책방');
  assert.equal(one({ ...seen, place: place('고른 가게', '지어낸로 8') }).place.name, '고른 가게');
});

test('바뀐 것이 없으면 빈 장소 칸과 저장된 것과 같은 직접 넣기 칸을 접는다', () => {
  const saved = { postType: POST_VLOG, storeName: '지어낸 산책', points: ['지어낸 일'], conceptId: 'c1', places: [place('가상 책방', '지어낸로 1'), place('가상 카페', '지어낸로 2')] };
  const form = formFromReview(saved);
  const opened = { ...form.places[1], mode: 'manual', manualPlace: { ...emptyManualPlace(), name: '가상 카페', address: '지어낸로 2', editing: true } };
  const messy = { ...form, category: '맛집', places: [form.places[0], newSlot(), opened] };
  assert.equal(patchBody(saved, messy, 'search'), null);
  const after = formWhenSame(saved, messy, 'search');
  assert.deepEqual(after.places.map((s) => [s.place.name, s.manualPlace.address, s.manualPlace.editing]), [['가상 책방', '', false], ['가상 카페', '', false]]);
  assert.equal(after.places[0].key, form.places[0].key);
  assert.notEqual(after.places[1].key, opened.key, '접힌 칸은 새로 그린다');
  assert.equal(after.category, '맛집');
  /* 맛집 리뷰는 전과 같이 칸을 그대로 둔다 */
  const store = { storeName: '가상 국수집', place: place('가상 국수집', '지어낸로 1') };
  const editing = { ...formFromReview(store), manualPlace: { ...emptyManualPlace(), address: '지어낸로 1', editing: true } };
  assert.equal(formWhenSame(store, editing, 'manual').manualPlace.editing, true);
});

test('빈 장소 칸을 더해도 다른 장소의 되돌리기는 남고, 옮기거나 지워도 남는다', () => {
  const [a, b] = [typed('가상 책방', '지어낸로 1'), typed('가상 카페', '지어낸로 2')];
  const pasted = { ...b, manualPlace: editManualPlace(b.manualPlace, share('가상 공원'), '') };
  const form = vlogForm([a, pasted]);
  const kinds = (next) => settleUndo(form, { ...form, places: next }).places.map((s) => s.manualPlace.undo?.kind ?? null);
  assert.deepEqual(kinds([...form.places, newSlot()]), [null, 'share', null]);
  assert.deepEqual(kinds([pasted, a]), ['share', null]);
  assert.deepEqual(kinds([pasted]), ['share']);
});
