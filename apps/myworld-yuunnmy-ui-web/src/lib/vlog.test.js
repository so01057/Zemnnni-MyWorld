import { test } from 'node:test';
import assert from 'node:assert/strict';
import { editManualPlace, emptyManualPlace, isLostPlace, manualFromPlace, manualLink, undoManualPlace } from './place.js';
import { POST_REVIEW, POST_VLOG, isEmptySlot, moveSlot, newSlot, placesErrors, placesToSave, postTypeLabel, slotField, slotsAfterSave, switchPostType as turn, afterHeadRemoved, editHead, hasUnpickedQuery, headSlot, otherPlaceCount, hasNoTime, photoTimeHint } from './vlog.js';
import { errorText } from './messages.js';
import { checkTurn, createBody, firstErrorField, formAfterSave, formFromReview, formWhenSame, isTouched, keepUnsent, keptPlaceText, lockedNotice, patchBody, placesNote, settleErrors, settleUndo, validateForm } from './review.js';
import { loadClash, loadSavedPlaces, mergeAnswer, sentFields, shownClash } from './merge.js';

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

test('글 종류를 오가도 장소는 한 목록이고 맛집 리뷰는 첫 번째 곳을 쓴다', () => {
  const review = editHead({ ...formFromReview(null), storeName: '가상 국수집', category: '맛집', menus: [{ name: '가상 국수', price: '' }] }, { place: place('가상 국수집', '지어낸로 9') });
  const vlog = turn(review, POST_VLOG);
  assert.deepEqual(placesToSave(vlog.places).map((p) => p.name), ['가상 국수집']);
  const more = { ...vlog, places: [...vlog.places, typed('가상 카페', '지어낸로 2')] };
  const back = turn(more, POST_REVIEW);
  assert.deepEqual([createBody(back).place, back.menus, back.category], [place('가상 국수집', '지어낸로 9'), review.menus, '맛집']);
  assert.deepEqual(turn(back, POST_VLOG).places.map((s) => s.key), more.places.map((s) => s.key));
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
  const after = formAfterSave({ postType: POST_VLOG, storeName: '지어낸 산책', places: [place('가상 책방', '지어낸로 1')] }, form);
  assert.deepEqual([after.places.length, after.places[0].place.name, after.places[0].manualPlace.address, after.category], [1, '가상 책방', '', '맛집']);
  assert.equal(slotsAfterSave([newSlot()]).length, 0);
  assert.deepEqual(keepUnsent(formFromReview(null), form).places.map((s) => s.key), [form.places[0].key]);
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
  assert.equal(keptPlaceText(saved, form), '');
  const slot = { ...form.places[0], place: { ...place('고른 다른 곳', '지어낸로 8'), category: '음식점', mapx: '1270000000', mapy: '375000000' }, mode: 'manual', manualPlace: { ...emptyManualPlace(), name: one.name, address: one.roadAddress } };
  const mixed = { ...form, places: [slot, form.places[1]] };
  assert.equal(patchBody(saved, mixed), null);
  assert.equal(keptPlaceText(saved, mixed), '장소는 저장된 그대로예요: 가상 책방, 지어낸로 1');
  assert.deepEqual(formAfterSave(saved, mixed).places.map((s) => s.place.name), ['가상 책방', '가상 카페']);
});

test('맛집 리뷰도 저장된 글과 같으면 고른 카드를 대신 저장하지 않는다', () => {
  const saved = { storeName: '가상 국수집', menus: [{ name: '가상 국수' }], points: ['맛'], conceptId: 'c1', place: place('가상 국수집', '지어낸로 1') };
  const form = editHead(formFromReview(saved), { mode: 'manual', place: { ...place('고른 본점', '지어낸로 8'), category: '음식점', mapx: '1270000000', mapy: '375000000' }, manualPlace: { ...emptyManualPlace(), address: '지어낸로 1' } });
  assert.equal(patchBody(saved, form), null);
  assert.equal(keptPlaceText(saved, form), '장소는 저장된 그대로예요: 가상 국수집, 지어낸로 1');
  assert.equal(headSlot(formAfterSave(saved, form)).place.name, '가상 국수집');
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
  const fresh = turn(formFromReview(null), POST_VLOG);
  for (const start of [formFromReview(saved), formAfterSave(saved, { ...fresh, places: formFromReview(saved).places })]) {
    let server = saved;
    /* 두 곳인 채 맛집 리뷰를 한 번 보고 와도 같다 */
    let form = turn(turn(start, POST_REVIEW), POST_VLOG);
    form = { ...form, places: form.places.slice(1) };
    form = turn(form, POST_REVIEW);
    let refused = null;
    try { serverPatch(server, patchBody(server, form)); } catch (e) { refused = e; }
    assert.equal(errorText(refused), '저장된 장소가 여러 곳이라 바꿀 수 없어요. vlog인 채로 장소를 한 곳으로 줄여 저장한 뒤 바꿔 주세요.');

    form = turn(form, POST_VLOG);
    const body = patchBody(server, form);
    assert.deepEqual(body, { places: [two] });
    server = serverPatch(server, body);
    form = formAfterSave(server, form);
    form = turn(form, POST_REVIEW);
    assert.deepEqual(patchBody(server, form).place, two);
    server = serverPatch(server, patchBody(server, form));
    assert.deepEqual([server.postType, server.place, server.places], [POST_REVIEW, two, []]);
  }
});

/* 맛집 리뷰의 "지우기"(ReviewPage removeHead): 다음 곳이 있으면 올라오고, 없으면 칸만 비운다 */
const removeInReview = (form) => (afterHeadRemoved(form.places).length ? { ...form, places: afterHeadRemoved(form.places) } : editHead(form, { place: null }));
const names = (slots) => slots.map((s) => s.place?.name ?? null);
const three = [place('가상 책방', '지어낸로 1'), place('가상 카페', '지어낸로 2'), place('가상 공원', '지어낸로 3')];
const vlogOf = (places) => formFromReview({ postType: POST_VLOG, storeName: '지어낸 산책', points: ['지어낸 일'], conceptId: 'c1', places });

test('맛집 리뷰에서 지우면 다음 곳이 올라오고 vlog에 다녀와도 같다. 다 지우면 vlog 목록도 빈다', () => {
  let form = turn(vlogOf(three), POST_REVIEW);
  assert.equal(headSlot(form).place.name, '가상 책방');
  form = removeInReview(form);
  assert.equal(headSlot(form).place.name, '가상 카페');
  form = turn(turn(form, POST_VLOG), POST_REVIEW);
  assert.equal(headSlot(form).place.name, '가상 카페');
  form = removeInReview(removeInReview(form));
  assert.equal(headSlot(form).place, null);
  assert.deepEqual(turn(form, POST_VLOG).places, []);
});

test('맛집 리뷰에서 첫 번째 곳을 다른 곳으로 바꾸면 목록의 첫 번째만 바뀐다', () => {
  const form = editHead(turn(vlogOf(three), POST_REVIEW), { place: place('가상 서점', '지어낸로 7') });
  assert.deepEqual(names(turn(form, POST_VLOG).places), ['가상 서점', '가상 카페', '가상 공원']);
});

test('처음부터 한 곳인 맛집 리뷰를 지우면 빈 칸이다', () => {
  const saved = { storeName: '가상 국수집', menus: [{ name: '가상 국수' }], points: ['맛'], conceptId: 'c1', place: three[0] };
  const form = removeInReview(formFromReview(saved));
  assert.deepEqual([afterHeadRemoved(formFromReview(saved).places), headSlot(form).place], [[], null]);
  assert.deepEqual(patchBody(saved, form), { place: null });
});

test('맛집 리뷰로 저장하면 서버에 남는 한 곳만 남고 vlog에서 되살아나지 않는다', () => {
  const saved = { postType: POST_REVIEW, storeName: '가상 국수집', menus: [{ name: '가상 국수' }], points: ['맛'], conceptId: 'c1', place: three[0] };
  const more = { ...turn(formFromReview(saved), POST_VLOG), places: [...formFromReview(saved).places, newSlot({ place: three[1] }), newSlot({ place: three[2] })] };
  const form = removeInReview(turn(more, POST_REVIEW));
  const server = { ...saved, ...patchBody(saved, form) };
  for (const after of [formAfterSave(server, form), keepUnsent(formFromReview(server), form)]) {
    assert.deepEqual(names(turn(after, POST_VLOG).places), ['가상 카페']);
  }
});

const savedReview = { postType: POST_REVIEW, storeName: '가상 국수집', menus: [{ name: '가상 국수' }], points: ['맛'], conceptId: 'c1', place: three[0] };
/* 맛집 리뷰로 저장한 곳이 하나인 글에 vlog에서 두 곳을 더하고 맛집 리뷰로 돌아온 폼 */
const twoMore = (saved) => {
  const vlog = turn(formFromReview(saved), POST_VLOG);
  return turn({ ...vlog, places: [...vlog.places, newSlot({ place: three[1] }), newSlot({ place: three[2] })] }, POST_REVIEW);
};

test('저장하면 사라지는 곳의 수를 알린다. 한 곳뿐이거나 vlog면 알리지 않는다', () => {
  const form = twoMore(savedReview);
  assert.equal(placesNote(savedReview, form), 'vlog에 적은 다른 장소 2곳은 맛집 리뷰로 저장하면 사라져요.');
  assert.equal(placesNote(null, form), placesNote(savedReview, form), '새 글도 같다');
  assert.equal(placesNote(savedReview, removeInReview(form)), 'vlog에 적은 다른 장소 1곳은 맛집 리뷰로 저장하면 사라져요.');
  assert.equal(placesNote(savedReview, removeInReview(removeInReview(form))), '');
  assert.equal(placesNote(savedReview, formFromReview(savedReview)), '');
  assert.equal(placesNote(savedReview, turn(form, POST_VLOG)), '');
  assert.equal(placesNote(savedReview, { ...form, places: [form.places[0], newSlot()] }), '', '빈 칸은 세지 않는다');
});

test('저장된 vlog의 장소가 둘 이상이면 서버가 거절하므로 사라진다고 하지 않고 할 일을 알린다', () => {
  const saved = { postType: POST_VLOG, storeName: '지어낸 산책', points: ['지어낸 일'], conceptId: 'c1', menus: [{ name: '가상 국수' }], places: three.slice(0, 2), place: null };
  const form = turn(formFromReview(saved), POST_REVIEW);
  for (const shown of [form, removeInReview(form)]) assert.equal(placesNote(saved, shown), errorText({ code: 'REVIEW047' }));
  assert.throws(() => serverPatch(saved, patchBody(saved, form)), { code: 'REVIEW047' });
  /* 저장된 곳이 하나면 화면에서 더한 곳은 거절 없이 버려진다 */
  const one = { ...saved, places: three.slice(0, 1) };
  const added = turn({ ...formFromReview(one), places: [...formFromReview(one).places, newSlot({ place: three[1] })] }, POST_REVIEW);
  assert.equal(placesNote(one, added), 'vlog에 적은 다른 장소 1곳은 맛집 리뷰로 저장하면 사라져요.');
  assert.deepEqual(serverPatch(one, patchBody(one, added)).place, three[0]);
});

test('바뀐 것이 없거나 저장이 실패하면 세 곳이 그대로고, 저장되면 한 곳이다', () => {
  const form = twoMore(savedReview);
  assert.equal(patchBody(savedReview, form), null);
  const same = formWhenSame(savedReview, form);
  assert.deepEqual(names(turn(same, POST_VLOG).places), ['가상 책방', '가상 카페', '가상 공원']);
  /* 칸의 글이 저장된 곳과 같아 카드를 되돌릴 때도 나머지는 남는다 */
  const kept = editHead(form, { mode: 'manual', place: { ...place('고른 본점', '지어낸로 8'), category: '음식점', mapx: '1270000000', mapy: '375000000' }, manualPlace: { ...emptyManualPlace(), name: three[0].name, address: three[0].roadAddress } });
  assert.notEqual(keptPlaceText(savedReview, kept), '');
  assert.deepEqual(names(turn(formWhenSame(savedReview, kept), POST_VLOG).places), ['가상 책방', '가상 카페', '가상 공원']);
  /* 저장이 실패하면 화면은 폼을 바꾸지 않는다(ReviewPage persist). 바뀐 칸이 있어 보냈다가 실패한 폼도 세 곳이다 */
  const changed = { ...form, category: '맛집' };
  assert.equal(names(turn(changed, POST_VLOG).places).length, 3);
  const server = { ...savedReview, ...patchBody(savedReview, changed) };
  assert.deepEqual(names(turn(formAfterSave(server, changed), POST_VLOG).places), ['가상 책방']);
});

test('장소 0·1·3곳: 종류를 오가며 바꾸기·지우기·저장을 섞어도 화면과 저장된 값이 같다', () => {
  for (const count of [0, 1, 3]) {
    let server = { postType: POST_VLOG, storeName: '지어낸 산책', points: ['지어낸 일'], conceptId: 'c1', menus: [{ name: '가상 국수' }], places: three.slice(0, count), place: null };
    let form = formFromReview(server);
    const save = () => {
      const body = patchBody(server, form);
      if (body) server = serverPatch(server, body);
      form = body ? formAfterSave(server, form) : formWhenSame(server, form);
      const shown = server.postType === POST_VLOG ? placesToSave(form.places) : [headSlot(form).place].filter(Boolean);
      assert.deepEqual(shown, server.postType === POST_VLOG ? server.places : [server.place].filter(Boolean), `${count}곳`);
    };
    /* vlog에서 첫 곳을 바꾸고 하나만 남겨 저장한 뒤 맛집 리뷰로 */
    form = { ...form, places: [newSlot({ place: place('가상 서점', '지어낸로 7') }), ...form.places.slice(1)] };
    save();
    form = { ...form, places: form.places.slice(0, 1) };
    save();
    form = turn(form, POST_REVIEW);
    assert.equal(headSlot(form).place.name, '가상 서점');
    save();
    form = removeInReview(form);
    form = turn(turn(form, POST_VLOG), POST_REVIEW);
    assert.equal(headSlot(form).place, null, '지운 곳은 다시 채우지 않는다');
    save();
    assert.deepEqual(turn(form, POST_VLOG).places, []);
  }
});

test('보이던 오류는 바르게 채우면 사라지고 새 오류는 더하지 않는다', () => {
  for (const postType of [POST_REVIEW, POST_VLOG]) {
    const empty = { ...formFromReview(null), postType, points: [''] };
    const found = validateForm(empty);
    const named = { ...empty, storeName: '지어낸 이름' };
    const left = settleErrors(found, empty, named);
    assert.equal('storeName' in left, false);
    assert.equal(left.points, found.points);
    assert.equal(settleErrors({}, named, empty).storeName, undefined);
    assert.equal(settleErrors(left, named, { ...named, category: 'x'.repeat(51) }), left);
  }
  const bad = editHead(formFromReview(null), { mode: 'manual', manualPlace: { ...emptyManualPlace(), address: 'x'.repeat(201) } });
  const fixed = editHead(bad, { manualPlace: { ...emptyManualPlace(), address: '지어낸로 1' } });
  assert.equal('placeAddress' in settleErrors(validateForm(bad), bad, fixed), false);
  /* 서버가 준 오류는 그 칸의 값이 바뀌면 지운다 */
  const form = { ...formFromReview(null), sponsorCode: '지어낸 코드' };
  const server = { sponsorCode: '지어낸 서버 안내' };
  assert.equal(settleErrors(server, form, { ...form, storeName: 'a' }), server);
  assert.deepEqual(settleErrors(server, form, { ...form, sponsorCode: '바꾼 코드' }), {});
});

test('바뀐 것이 없으면 빈 장소 칸과 저장된 것과 같은 직접 넣기 칸을 접는다', () => {
  const saved = { postType: POST_VLOG, storeName: '지어낸 산책', points: ['지어낸 일'], conceptId: 'c1', places: [place('가상 책방', '지어낸로 1'), place('가상 카페', '지어낸로 2')] };
  const form = formFromReview(saved);
  const opened = { ...form.places[1], mode: 'manual', manualPlace: { ...emptyManualPlace(), name: '가상 카페', address: '지어낸로 2', editing: true } };
  const messy = { ...form, category: '맛집', places: [form.places[0], newSlot(), opened] };
  assert.equal(patchBody(saved, messy), null);
  const after = formWhenSame(saved, messy);
  assert.deepEqual(after.places.map((s) => [s.place.name, s.manualPlace.address, s.manualPlace.editing]), [['가상 책방', '', false], ['가상 카페', '', false]]);
  assert.equal(after.places[0].key, form.places[0].key);
  assert.notEqual(after.places[1].key, opened.key, '접힌 칸은 새로 그린다');
  assert.equal(after.category, '맛집');
  const store = { storeName: '가상 국수집', place: place('가상 국수집', '지어낸로 1') };
  const editing = editHead(formFromReview(store), { mode: 'manual', manualPlace: { ...emptyManualPlace(), address: '지어낸로 1', editing: true } });
  assert.equal(headSlot(formWhenSame(store, editing)).manualPlace.editing, true);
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

test('다른 탭에서 장소를 줄였으면 이번에는 보내지 않고 사라질 곳을 알린 뒤, 다시 누르면 보낸다', async () => {
  const saved = { postType: POST_VLOG, storeName: '지어낸 산책', points: ['지어낸 일'], conceptId: 'c1', menus: [{ name: '가상 국수' }], places: three, place: null };
  /* 이 화면에서도 장소를 고쳐, 줄어든 뒤에도 화면의 곳들이 남는다 */
  const opened = formFromReview(saved);
  let form = turn({ ...opened, places: [opened.places[0], opened.places[2], opened.places[1]] }, POST_REVIEW);
  let known = saved;
  let reads = 0;
  const reread = (server) => async () => { reads += 1; form = mergeAnswer({ review: known, form }, server).form; known = server; return known; };
  assert.equal(placesNote(known, form), errorText({ code: 'REVIEW047' }));
  /* 그대로거나 두 곳이면 안내도 그대로 */
  assert.equal(await checkTurn(known, form, reread(saved)), 'refused');
  assert.equal(await checkTurn(known, form, reread({ ...saved, places: three.slice(0, 2) })), 'refused');
  assert.equal(placesNote(known, form), errorText({ code: 'REVIEW047' }));
  const server = { ...saved, points: ['다른 탭에서 고친 일'], places: three.slice(0, 1) };
  assert.equal(await checkTurn(known, form, reread(server)), 'changed');
  assert.equal(placesNote(known, form), 'vlog에 적은 다른 장소 2곳은 맛집 리뷰로 저장하면 사라져요.');
  assert.equal(await checkTurn(known, form, reread(server)), 'send');
  assert.equal(reads, 3, '보낼 수 있으면 다시 읽지 않는다');
  const body = patchBody(known, form);
  assert.deepEqual(serverPatch(server, body).place, three[0]);
  assert.equal('points' in body, false, '고치지 않은 칸은 보내지 않아 다른 탭에서 고친 글이 남는다');
});

test('다시 읽는 사이 다른 곳에서 초안이 생겼으면 장소 수와 상관없이 글 종류가 굳었다고 알린다', async () => {
  const saved = { postType: POST_VLOG, storeName: '지어낸 산책', points: ['지어낸 일'], places: three, place: null };
  const form = turn(formFromReview(saved), POST_REVIEW);
  const after = (server) => checkTurn(saved, form, async () => ({ ...saved, ...server }));
  assert.equal(await after({ draftingYn: 'Y' }), 'fixed');
  assert.equal(await after({ draftingYn: 'N', latestDraftVersion: 1 }), 'fixed');
  assert.equal(await after({ draftingYn: 'Y', places: three.slice(0, 1) }), 'fixed');
  assert.equal(await after({ draftingYn: 'N', latestDraftVersion: null }), 'refused');
  /* 종류까지 맛집 리뷰로 바뀐 뒤 초안이 생겼으면 화면과 같은 종류다 */
  assert.equal(await after({ postType: POST_REVIEW, places: null, place: three[0], latestDraftVersion: 1 }), 'changed');
});

test('다시 읽기에 실패하면 보내지 않고 그 오류를 그대로 넘긴다', async () => {
  const saved = { postType: POST_VLOG, storeName: '지어낸 산책', points: ['지어낸 일'], places: three };
  const form = turn(formFromReview(saved), POST_REVIEW);
  await assert.rejects(checkTurn(saved, form, async () => { throw new TypeError('끊김'); }), TypeError);
});

test('다른 탭에서 장소가 늘어 거절되면 다시 읽은 뒤 "바꿀 수 없어요"로 바뀐다', () => {
  const saved = { postType: POST_VLOG, storeName: '지어낸 산책', points: ['지어낸 일'], places: three.slice(0, 1), place: null };
  const form = turn({ ...formFromReview(saved), places: [...formFromReview(saved).places, newSlot({ place: three[1] })] }, POST_REVIEW);
  assert.equal(placesNote(saved, form), 'vlog에 적은 다른 장소 1곳은 맛집 리뷰로 저장하면 사라져요.');
  assert.throws(() => serverPatch({ ...saved, places: three }, patchBody(saved, form)), { code: 'REVIEW047' });
  assert.equal(placesNote({ ...saved, places: three }, form), errorText({ code: 'REVIEW047' }));
});

test('검색어만 적은 칸은 종류를 바꾸면 빠지고, 사라지는 장소의 수에는 들지 않는다', () => {
  const form = vlogForm([newSlot({ place: three[0] }), newSlot({ query: '지어낸 동네 카페' }), newSlot({ place: three[1] })]);
  assert.equal(hasUnpickedQuery(form.places), true);
  const review = turn(form, POST_REVIEW);
  assert.equal(otherPlaceCount(review.places), 1);
  assert.equal(hasUnpickedQuery(review.places), false);
  assert.equal(hasUnpickedQuery([newSlot({ query: '  ' }), newSlot(), newSlot({ place: three[0], query: '고른 뒤 남은 검색어' }), { ...typed('가상 책방', '지어낸로 1'), query: 'x' }]), false);
  /* 맛집 리뷰의 빈 장소 칸에 적은 검색어도 vlog로 가면 빠진다 */
  assert.equal(hasUnpickedQuery(editHead(formFromReview(null), { query: '지어낸 국수' }).places), true);
});

const PLACES_LOADED = 'loaded';
const PLACES_CLASH = 'clash';
/* ReviewPage의 저장 길(persist, takeReview, onSaveFailed)을 화면 없이 따라간다. server는 다른 탭과 함께 쓰는 저장된 글이다 */
const openTab = (server) => {
  const tab = { review: server.now, form: formFromReview(server.now), clash: [], news: null, rereads: 0 };
  const take = (now, sent = null) => {
    const got = mergeAnswer(tab, now, { sent, seen: !sent });
    const clashed = shownClash(got.clash, now, got.form).some((it) => it.field === 'places');
    Object.assign(tab, { review: now, form: got.form, clash: got.clash, news: clashed ? PLACES_CLASH : got.placesLoaded ? PLACES_LOADED : sent ? null : tab.news });
  };
  const reread = async () => {
    tab.rereads += 1;
    take(server.now);
    return tab.review;
  };
  tab.edit = (change) => { tab.form = { ...tab.form, places: change(tab.form.places) }; };
  tab.turn = (type) => { tab.form = turn(tab.form, type); };
  /* 'saved' | 'same' | 'held'(이번에는 저장하지 않았다) */
  tab.save = async () => {
    if (await checkTurn(tab.review, tab.form, reread) !== 'send') return 'held';
    const body = patchBody(tab.review, tab.form);
    if (body) {
      try { server.now = serverPatch(server.now, body); } catch { await reread(); return 'held'; }
      take(server.now, { form: tab.form, fields: sentFields(body) });
    } else tab.news = null;
    return body ? 'saved' : 'same';
  };
  return tab;
};
const vlogSaved = (places) => ({ postType: POST_VLOG, storeName: '지어낸 산책', points: ['지어낸 일'], conceptId: 'c1', menus: [{ name: '가상 국수' }], places, place: null });
const others = [place('가상 빵집', '지어낸로 11'), place('가상 극장', '지어낸로 12'), place('가상 시장', '지어낸로 13')];
const extra = place('가상 서점', '지어낸로 7');
const savedNames = (server) => (server.now.postType === POST_VLOG ? server.now.places : [server.now.place].filter(Boolean)).map((p) => p.name);
const shownNames = (tab) => placesToSave(tab.form.places).map((p) => p.name);

/* [이름, 이 탭이 읽은 곳, 다른 탭이 저장한 곳] */
const ELSEWHERE = [
  ['이 탭 1곳, 저장 2곳', three.slice(0, 1), three.slice(0, 2)],
  ['이 탭 3곳, 저장 1곳', three, three.slice(0, 1)],
  ['곳 수는 같고 내용만 다름', three.slice(0, 2), others.slice(0, 2)],
  ['순서만 다름', three.slice(0, 2), [three[1], three[0]]],
];

test('다른 탭이 장소를 바꿨고 이 화면은 고치지 않았으면 저장된 장소를 불러와, vlog로 돌아가 그대로 저장해도 남는다', async () => {
  for (const [name, mine, theirs] of ELSEWHERE) {
    const server = { now: vlogSaved(mine) };
    const tab = openTab(server);
    server.now = vlogSaved(theirs);
    tab.form = { ...tab.form, points: ['이 화면에서 고친 일'] };
    tab.turn(POST_REVIEW);
    assert.equal(await tab.save(), 'held', name);
    assert.deepEqual([tab.news, tab.form.postType, shownNames(tab)], [PLACES_LOADED, POST_REVIEW, theirs.map((p) => p.name)], name);
    assert.equal(placesNote(tab.review, tab.form), theirs.length > 1 ? errorText({ code: 'REVIEW047' }) : '', name);
    assert.deepEqual([server.now.points, tab.form.points], [['지어낸 일'], ['이 화면에서 고친 일']], name);
    tab.turn(POST_VLOG);
    assert.deepEqual(patchBody(tab.review, tab.form), { points: ['이 화면에서 고친 일'] }, name);
    assert.equal(await tab.save(), 'saved', name);
    assert.deepEqual(savedNames(server), theirs.map((p) => p.name), name);
  }
});

test('이 화면에서도 장소를 고쳤으면 화면의 장소를 두고 겹쳤다고 알린 뒤, 다시 저장하면 화면의 장소가, 불러오면 저장된 장소가 남는다', async () => {
  for (const [name, mine, theirs] of ELSEWHERE) {
    for (const load of [false, true]) {
      const server = { now: vlogSaved(mine) };
      const tab = openTab(server);
      server.now = vlogSaved(theirs);
      tab.edit((slots) => [...slots, newSlot({ place: extra })]);
      tab.form = { ...tab.form, points: ['이 화면에서 고친 일'] };
      const kept = shownNames(tab);
      tab.turn(POST_REVIEW);
      assert.equal(await tab.save(), 'held', name);
      assert.deepEqual([tab.news, shownNames(tab), savedNames(server)], [PLACES_CLASH, kept, theirs.map((p) => p.name)], name);
      tab.turn(POST_VLOG);
      assert.equal(tab.news, PLACES_CLASH, '종류를 바꿔도 남는다');
      if (load) Object.assign(tab, loadClash(tab));
      assert.deepEqual([tab.form.postType, tab.form.points], [POST_VLOG, ['이 화면에서 고친 일']], name);
      assert.equal(await tab.save(), 'saved', name);
      assert.deepEqual([savedNames(server), tab.news], [load ? theirs.map((p) => p.name) : kept, null], name);
    }
  }
});

const placesOf = (before, now, form) => {
  const got = mergeAnswer({ review: before, form }, now);
  return [got.placesLoaded, got.clash.map((it) => it.field)];
};
test('고친 장소가 다른 탭이 저장한 것과 같거나 저장된 장소가 그대로면 겹쳤다고 하지 않는다', () => {
  const [before, now] = [vlogSaved(three.slice(0, 1)), vlogSaved(three.slice(0, 2))];
  const same = { ...formFromReview(before), places: formFromReview(now).places };
  assert.deepEqual(placesOf(before, now, same), [false, []]);
  const edited = { ...formFromReview(before), places: [newSlot({ place: extra })] };
  assert.deepEqual(placesOf(before, { ...before, points: ['다른 탭에서 고친 일'] }, edited), [false, []]);
  /* 종류만 바뀌고 장소는 같다 */
  assert.deepEqual(placesOf(before, { ...before, postType: POST_REVIEW, places: null, place: three[0] }, formFromReview(before)), [false, []]);
});

test('적다 만 칸, 지운 칸, 순서를 바꾼 것도 고친 것이라 덮어쓰지 않는다', () => {
  const [before, now] = [vlogSaved(three.slice(0, 2)), vlogSaved(three)];
  const form = formFromReview(before);
  for (const places of [
    [...form.places, typed('가상 책방', '')], [{ ...form.places[0], mode: 'manual', manualPlace: { ...emptyManualPlace(), name: '다른 이름', address: '', editing: true } }, form.places[1]],
    form.places.slice(1), moveSlot(form.places, 1, -1), [],
  ]) assert.deepEqual(placesOf(before, now, { ...form, places }), [false, ['places']]);
});

test('불러오기는 같은 장소의 칸을 그대로 쓰고, 검색어만 적은 칸은 뒤에 남긴다', () => {
  const form = formFromReview(vlogSaved(three.slice(0, 2)));
  const looking = newSlot({ query: '지어낸 카페' });
  const next = loadSavedPlaces(vlogSaved([three[2], three[0]]), { ...form, places: [...form.places, looking] });
  assert.deepEqual(next.places.map((slot) => slot.place?.name ?? null), ['가상 공원', '가상 책방', null]);
  assert.deepEqual([next.places[1].key, next.places[2].key], [form.places[0].key, looking.key]);
});

test('화면 0~3곳과 저장된 0~3곳의 모든 짝: 다시 읽은 저장은 안내 없이 다른 탭의 장소를 지우거나 되살리지 않는다', async () => {
  const counts = [0, 1, 2, 3];
  let pairs = 0;
  let blind = 0;
  for (const mine of counts) for (const theirs of counts) for (const source of [three, others]) for (const edited of [false, true]) for (const back of [false, true]) {
    const name = `화면 ${mine}, 저장 ${theirs}, ${source === three ? '이어진' : '다른'} 장소, ${edited ? '고침' : '그대로'}, ${back ? 'vlog로 돌아감' : '맛집 리뷰로 다시 저장'}`;
    const server = { now: vlogSaved(three.slice(0, mine)) };
    const tab = openTab(server);
    const elsewhere = source.slice(0, theirs);
    server.now = vlogSaved(elsewhere);
    if (edited) tab.edit((slots) => [...slots, newSlot({ place: extra })]);
    tab.turn(POST_REVIEW);
    const first = await tab.save();
    pairs += 1;
    if (first !== 'held') {
      /* 두 쪽 모두 한 곳 이하면 서버가 받아 주어 다시 읽을 일이 없다. 다시 읽지 않는 보통의 저장이다 */
      assert.ok(mine <= 1 && theirs <= 1 && tab.rereads === 0, name);
      blind += 1;
      continue;
    }
    assert.deepEqual(savedNames(server), elsewhere.map((p) => p.name), `${name}: 이번에는 저장하지 않는다`);
    const changed = JSON.stringify(three.slice(0, mine)) !== JSON.stringify(elsewhere);
    assert.equal(tab.news, !changed ? null : edited ? PLACES_CLASH : PLACES_LOADED, name);
    if (!edited) assert.deepEqual(shownNames(tab), elsewhere.map((p) => p.name), `${name}: 화면이 저장된 것과 같다`);
    const shown = shownNames(tab);
    const note = placesNote(tab.review, tab.form);
    if (back) tab.turn(POST_VLOG);
    const again = await tab.save();
    if (again === 'held') {
      assert.ok(!back && theirs > 1, name);
      assert.deepEqual(savedNames(server), elsewhere.map((p) => p.name), name);
      continue;
    }
    /* 저장된 것은 알린 대로다: 고치지 않았으면 다른 탭의 것, 고쳤으면 화면의 것. 맛집 리뷰는 첫 곳만 두고 나머지는 "사라져요"로 알렸다 */
    assert.deepEqual(savedNames(server), back ? shown : shown.slice(0, 1), name);
    if (!back && shown.length > 1) assert.match(note, new RegExp(`${shown.length - 1}곳은 맛집 리뷰로 저장하면 사라져요`), name);
  }
  assert.deepEqual([pairs, blind], [128, 32]);
});

test('칸의 글로 바로 저장해 좌표가 빠져도 저장 뒤의 칸에 남는다(맛집, vlog)', () => {
  const before = { name: '가상 국수집', category: '', address: '지어낸동 1', roadAddress: '지어낸로 1', mapx: '127.0000001', mapy: '37.5000001', link: '' };
  const manualPlace = editManualPlace(manualFromPlace(before, ''), { address: '지어낸로 9' }, '');
  for (const review of [{ storeName: '가상 국수집', place: before }, { postType: 'VLOG', places: [before] }]) {
    const form = formFromReview(review);
    const editing = { ...form, places: [{ ...form.places[0], manualPlace, mode: 'manual' }] };
    const sent = patchBody(review, editing);
    const after = formAfterSave({ ...review, ...sent }, editing);
    assert.equal(isLostPlace(after.places[0].place, after.places[0].manualPlace), true, review.postType ?? 'REVIEW');
  }
});

test('사진 안내는 찍은 시각이 모두 있음, 섞임, 모두 없음으로 갈린다(T-128f)', () => {
  const at = { takenAt: '2026-05-17T18:00:00' };
  const none = { takenAt: null };
  const byTime = '초안에는 찍은 시각 순서로 들어가요.';
  assert.equal(photoTimeHint([at, at]), byTime);
  const mixed = `${byTime} 찍은 시각이 없는 사진은 이야기에 맞는 자리에 놓아요. 언제 찍었는지 "그날 있었던 일"에 적으면 더 잘 맞아요.`;
  const onlyUpload = '찍은 시각이 없어 올린 순서대로 들어가요.';
  assert.equal(photoTimeHint([at, none, none]), mixed);
  assert.equal(photoTimeHint([none, none]), `${onlyUpload} 순서를 바꿀 수 있어요.`);
  assert.equal(photoTimeHint([none]), onlyUpload);
  /* 주인이 초안에서 뺀 사진은 빼고 가른다. 'IN'은 그대로 센다 */
  const out = (p) => ({ ...p, use: 'OUT' });
  assert.equal(photoTimeHint([out(at), none, none]), `${onlyUpload} 순서를 바꿀 수 있어요.`);
  assert.equal(photoTimeHint([at, out(none)]), byTime);
  assert.equal(photoTimeHint([out(at), { ...none, use: 'IN' }]), onlyUpload);
  assert.equal(photoTimeHint([out(none)]), byTime);
  assert.equal(photoTimeHint([]), byTime);
  assert.equal(photoTimeHint(undefined), byTime);
});

test('takenAt 칸이 없는 옛 답이면 안내는 예전 그대로이고 시각이 없다고 보지 않는다', () => {
  assert.equal(photoTimeHint([{}, {}]), '초안에는 찍은 시각 순서로 들어가요. 여기서 바꾼 순서는 찍은 시각이 없는 사진에만 쓰여요.');
  assert.equal(hasNoTime({}), false);
  assert.equal(hasNoTime({ takenAt: null }), true);
  assert.equal(hasNoTime({ takenAt: '2026-05-17T18:00:00' }), false);
});
