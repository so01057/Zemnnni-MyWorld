import { test } from 'node:test';
import assert from 'node:assert/strict';
import { FIELD_NAMES, bodyToSend, clashText, loadClash, lostSave, mergeAnswer, savedForm, seeClash, sentFields, shownClash, unsavedFields } from './merge.js';
import { createBody, formFromReview, patchBody } from './review.js';
import { POST_REVIEW, POST_VLOG, editHead, moveSlot, newSlot, placesToSave, switchPostType } from './vlog.js';

/* 이름·주소는 지어낸 값 */
const place = (name, roadAddress) => ({ name, category: '', address: '', roadAddress, mapx: '', mapy: '', link: '' });
const [book, cafe, park, shop] = [place('가상 책방', '지어낸로 1'), place('가상 카페', '지어낸로 2'), place('가상 공원', '지어낸로 3'), place('가상 서점', '지어낸로 4')];
const review = {
  reviewId: 'r1', postType: POST_REVIEW, storeName: '가상 국수집', category: '맛집', location: '지어낸 동네', points: ['국물이 맑다'], menus: [{ name: '가상 국수', price: null }],
  place: book, places: null, conceptId: 'c1', conceptName: '털털한', sponsorCode: null, sponsorTemplateId: null, sponsorCodeValue: null, extraRequest: null,
};
const vlog = { ...review, postType: POST_VLOG, storeName: '지어낸 산책', category: null, location: null, place: null, places: [book, cafe], menus: [] };
const concepts = [{ id: 'c1', name: '털털한' }, { id: 'c2', name: '단정한' }, { id: 'c3', name: '차분한' }];
/* 주소를 고르고 이름을 적는 중인 칸 */
const typed = (name, address) => newSlot({ naming: { name, place: place('', address) } });
const inVlog = (field) => !['category', 'location'].includes(field);

/* 협찬 사이트를 고르면 서버는 그 사이트의 코드를 넣어 돌려준다 */
const siteSaved = (id) => ({ sponsorTemplateId: id, sponsorCode: `<a href="https://example.com/${id}">가</a>` });
const pickSite = (id) => (f) => ({ ...f, sponsorMode: 'template', sponsorTemplateId: id });

/* 서버의 PATCH. 협찬 코드는 서버가 걸러 돌려주므로 모양이 달라지고, 한 방식을 저장하면 다른 방식의 칸은 비워진다 */
const patched = (saved, body) => {
  const next = { ...saved, ...body };
  if ('sponsorCode' in body) next.sponsorTemplateId = null;
  if (body.sponsorCode) next.sponsorCode = body.sponsorCode.replace(/ onclick="[^"]*"/, '');
  if (body.sponsorTemplateId) Object.assign(next, siteSaved(body.sponsorTemplateId));
  return next.postType === POST_VLOG ? { ...next, place: null } : { ...next, places: null };
};

/* 칸마다 이 화면에서 고치기(mine)와 다른 곳에서 저장하기(theirs). 위치는 화면에서 지울 수만 있다 */
const EDITS = {
  storeName: { mine: (f) => ({ ...f, storeName: '고친 이름' }), theirs: { storeName: '다른 이름' }, agree: { storeName: '고친 이름' } },
  category: { mine: (f) => ({ ...f, category: '카페' }), theirs: { category: '술집' }, agree: { category: '카페' } },
  location: { mine: (f) => ({ ...f, location: '' }), theirs: { location: '다른 동네' }, agree: { location: null } },
  points: { mine: (f) => ({ ...f, points: [...f.points, '고친 일'] }), theirs: { points: ['다른 일'] }, agree: { points: ['국물이 맑다', '고친 일'] } },
  menus: { mine: (f) => ({ ...f, menus: [{ name: '고친 메뉴', price: '' }] }), theirs: { menus: [{ name: '다른 메뉴', price: null }] }, agree: { menus: [{ name: '고친 메뉴', price: null }] } },
  places: { mine: (f) => editHead(f, { place: shop }), theirs: { place: park }, agree: { place: shop } },
  conceptId: { mine: (f) => ({ ...f, conceptId: 'c2' }), theirs: { conceptId: 'c3', conceptName: '차분한' }, agree: { conceptId: 'c2', conceptName: '단정한' } },
  sponsor: { mine: (f) => ({ ...f, sponsorMode: 'paste', sponsorCode: '<a href="https://example.com/1">가</a>' }), theirs: { sponsorCode: '<a href="https://example.com/2">나</a>' }, agree: { sponsorCode: '<a href="https://example.com/1">가</a>' } },
  extraRequest: { mine: (f) => ({ ...f, extraRequest: '고친 부탁' }), theirs: { extraRequest: '다른 부탁' }, agree: { extraRequest: '고친 부탁' } },
};
const value = (form, field) => JSON.stringify(patchBody({ postType: POST_REVIEW, location: 'x' }, form)?.[field === 'places' ? 'place' : field === 'sponsor' ? 'sponsorCode' : field] ?? null);

/* 화면 하나. 저장과 답 사이에 during으로 고친다 */
const save = (tab, server, during = (f) => f) => {
  const body = patchBody(tab.review, tab.form);
  const sent = { form: tab.form, fields: sentFields(body ?? {}) };
  const now = patched(server, body ?? {});
  const form = during(tab.form);
  const got = mergeAnswer({ ...tab, form }, now, { sent, concepts });
  return { tab: { review: now, form: got.form, clash: got.clash }, got, body, left: unsavedFields(now, got.form, concepts) };
};
const open = (saved) => ({ review: saved, form: savedForm(saved, concepts), clash: [] });

test('저장하는 동안 고친 칸은 남아 다음 PATCH에 그 칸만 들어간다(칸마다)', () => {
  for (const [field, { mine }] of Object.entries(EDITS)) {
    const other = field === 'extraRequest' ? 'points' : 'extraRequest';
    const start = open(review);
    start.form = EDITS[other].mine(start.form);
    const { tab, left, body } = save(start, review, mine);
    assert.deepEqual(sentFields(body), [other], `${field}: 보낸 것은 그대로다`);
    assert.deepEqual([left, tab.clash], [[field], []], field);
    assert.deepEqual(sentFields(patchBody(tab.review, tab.form)), [field], field);
    assert.equal(value(tab.form, field), value(mine(savedForm(review, concepts)), field), field);
    assert.deepEqual(save(tab, tab.review).left, [], `${field}: 한 번 더 저장하면 남는 것이 없다`);
  }
});

test('보낸 칸을 저장하는 동안 또 고쳐도 남는다. 서버가 다듬은 값은 겹친 것이 아니다', () => {
  const start = open(review);
  start.form = { ...start.form, storeName: '첫 번째', sponsorMode: 'paste', sponsorCode: '<a href="https://example.com/1" onclick="x">가</a>' };
  const again = (f) => ({ ...f, storeName: '두 번째', sponsorCode: '<a href="https://example.com/3">다</a>' });
  const { tab, left } = save(start, review, again);
  assert.deepEqual([left, tab.clash, tab.form.storeName], [['storeName', 'sponsor'], [], '두 번째']);
  const quiet = save(start, review);
  assert.deepEqual([quiet.left, quiet.tab.form.sponsorCode], [[], '<a href="https://example.com/1">가</a>']);
});

test('고쳤다가 되돌렸거나 고치지 않았으면 남은 것이 없고, 손댄 칸의 빈 줄은 그대로다', () => {
  for (const [field, { mine }] of Object.entries(EDITS)) {
    const start = open(review);
    start.form = { ...start.form, points: ['보낸 일', ''] };
    const back = (f) => { mine(f); return { ...f }; };
    const { tab, left } = save(start, review, back);
    assert.deepEqual([left, tab.clash, tab.form.points], [[], [], ['보낸 일']], field);
  }
  const start = open(review);
  start.form = { ...start.form, points: ['보낸 일'] };
  const { tab, left } = save(start, review, (f) => ({ ...f, points: ['보낸 일', ''], menus: [...f.menus, { name: '', price: '' }] }));
  assert.deepEqual([left, tab.form.points, tab.form.menus.length], [[], ['보낸 일', ''], 2]);
});

test('저장에 실패하면 받을 답이 없어 화면이 그대로고, 다시 저장하면 고친 것이 모두 간다', () => {
  const tab = open(review);
  tab.form = EDITS.menus.mine(EDITS.points.mine(tab.form));
  assert.deepEqual(sentFields(patchBody(tab.review, tab.form)), ['menus', 'points']);
});

test('vlog의 장소는 더하기, 지우기, 순서, 고치기, 이름을 적다 만 곳이 모두 남는다', () => {
  const start = open(vlog);
  start.form = { ...start.form, points: ['보낸 일'] };
  const edits = {
    더하기: (l) => [...l, newSlot({ place: park })], 지우기: (l) => l.slice(1), 순서: (l) => moveSlot(l, 1, -1), 고치기: (l) => [{ ...l[0], place: shop }, l[1]], '이름을 적다 만 곳': (l) => [...l, typed('', '지어낸로 5')], '이름을 적은 곳': (l) => [...l, typed('가상 빵집', '지어낸로 5')],
  };
  for (const [name, edit] of Object.entries(edits)) {
    const { tab, left } = save(start, vlog, (f) => ({ ...f, places: edit(f.places) }));
    assert.deepEqual(left, ['places'], name);
    assert.deepEqual(tab.form.places.map((s) => s.place?.name ?? s.naming.name), edit(start.form.places).map((s) => s.place?.name ?? s.naming.name), name);
  }
  /* 막 더한 빈 칸은 저장할 것은 아니지만 쓰는 중이라 남는다. 보낼 때부터 비어 있던 칸은 전처럼 접는다 */
  const blank = newSlot();
  const withOld = { ...start, form: { ...start.form, places: [...start.form.places, newSlot({ query: '지어낸 카페' })] } };
  const { tab, left } = save(withOld, vlog, (f) => ({ ...f, places: [...f.places, blank] }));
  assert.deepEqual([left, tab.form.places.length, tab.form.places[2].key], [[], 3, blank.key]);
});

test('저장하는 동안 글 종류를 바꾸면 종류와 장소를 함께 화면 값으로 둔다', () => {
  const start = open(vlog);
  start.form = { ...start.form, points: ['보낸 일'] };
  const turned = save(start, vlog, (f) => switchPostType(f, POST_REVIEW));
  assert.deepEqual([turned.tab.form.postType, turned.tab.form.places.length], [POST_REVIEW, 2]);
  assert.ok(turned.left.includes('postType'));
  /* 맛집 리뷰로 보내 서버에는 한 곳만 남았어도, vlog로 돌아온 화면의 세 곳은 남는다 */
  const one = open({ ...vlog, places: [book] });
  one.form = switchPostType({ ...one.form, places: [...one.form.places, newSlot({ place: cafe }), newSlot({ place: park })] }, POST_REVIEW);
  const back = save(one, one.review, (f) => switchPostType(f, POST_VLOG));
  assert.deepEqual([back.tab.review.postType, back.tab.form.postType, back.tab.form.places.length], [POST_REVIEW, POST_VLOG, 3]);
  assert.deepEqual(placesToSave(back.tab.form.places), patchBody(back.tab.review, back.tab.form).places);
  /* 바꾸지 않았으면 전처럼 한 곳만 남는다 */
  const kept = save(one, one.review);
  assert.deepEqual([kept.left, kept.tab.form.places.length], [[], 1]);
});

test('새 글: 만드는 동안 고친 것이 남고, 고치지 않았으면 남은 것이 없다', () => {
  for (const saved of [review, vlog]) {
    const form = { ...savedForm(saved, concepts), location: '' };
    const created = { ...saved, ...createBody(form), location: null };
    const make = (during) => mergeAnswer({ review: null, form: during(form) }, created, { sent: { form, fields: FIELD_NAMES }, concepts }).form;
    assert.deepEqual(unsavedFields(created, make((f) => f), concepts), []);
    for (const [field, { mine }] of Object.entries(EDITS)) {
      if (field === 'location' || (saved === vlog && !inVlog(field))) continue;
      const next = make(mine);
      assert.deepEqual(unsavedFields(created, next, concepts), [field], field);
      /* 넘어간 화면이 처음 읽은 답에도 남는다 */
      assert.deepEqual(unsavedFields(created, mergeAnswer({ review: created, form: next }, { ...created, photos: [] }, { concepts }).form, concepts), [field], field);
    }
  }
});

test('다시 읽은 답: 고침·안 고침과 저장된 값이 바뀜·안 바뀜(칸마다)', () => {
  for (const [field, { mine, theirs, agree }] of Object.entries(EDITS)) {
    const server = { ...review, ...theirs };
    const opened = savedForm(review, concepts);
    const read = (form, now) => {
      const got = mergeAnswer({ review, form }, now, { concepts });
      return { ...got, sends: sentFields(patchBody(now, got.form) ?? {}) };
    };
    assert.equal(read(opened, review).sends.length, 0, field);
    const loaded = read(opened, server);
    assert.deepEqual([loaded.sends, loaded.clash, loaded.placesLoaded], [[], [], field === 'places'], `${field}: 말없이 새 값으로`);
    assert.equal(value(loaded.form, field), value(savedForm(server, concepts), field), field);
    const edited = read(mine(opened), review);
    assert.deepEqual([edited.sends, edited.clash], [[field], []], field);
    const both = read(mine(opened), server);
    assert.deepEqual([both.sends, both.clash], [[field], [{ field, seen: false }]], `${field}: 겹침`);
    assert.equal(value(both.form, field), value(mine(opened), field), field);
    const agreed = read(mine(opened), { ...review, ...agree });
    assert.deepEqual([agreed.sends, agreed.clash], [[], []], `${field}: 양쪽이 같은 값`);
  }
});

test('여러 칸이 겹치면 한 줄로 알리고, 불러오면 겹친 칸만 바뀌고 고친 다른 칸은 남는다', () => {
  const server = { ...review, ...EDITS.points.theirs, ...EDITS.menus.theirs };
  const form = EDITS.extraRequest.mine(EDITS.menus.mine(EDITS.points.mine(savedForm(review, concepts))));
  const got = mergeAnswer({ review, form }, server, { concepts });
  const shown = shownClash(got.clash, server, got.form, concepts);
  assert.equal(clashText(shown, got.form), '다른 곳에서도 이 글이 바뀌었어요(포인트, 메뉴). 저장하면 이 화면의 내용으로 바뀌어요.');
  assert.match(clashText([{ field: 'places' }], got.form), /바뀌었어요\(장소\)\./);
  assert.match(clashText([{ field: 'storeName' }, { field: 'points' }], { postType: POST_VLOG }), /\(주제, 그날 있었던 일\)/);
  assert.equal(clashText([], got.form), '');
  const loaded = loadClash({ review: server, form: got.form, clash: got.clash }, concepts);
  assert.deepEqual([loaded.fields, loaded.clash], [['points', 'menus'], []]);
  assert.deepEqual(patchBody(server, loaded.form), { extraRequest: '고친 부탁' });
});

test('이미 본 안내는 다시 멈추게 하지 않고, 새로 겹친 칸만 아직 보지 않은 것이 된다', () => {
  const form = EDITS.menus.mine(EDITS.points.mine(savedForm(review, concepts)));
  const first = { ...review, ...EDITS.points.theirs };
  const one = mergeAnswer({ review, form }, first, { concepts });
  const seen = seeClash(one.clash, first, one.form, concepts);
  assert.deepEqual(seen, [{ field: 'points', seen: true }]);
  const again = { ...first, points: ['또 다른 일'] };
  const two = mergeAnswer({ review: first, form: one.form, clash: seen }, again, { concepts });
  assert.deepEqual(two.clash, [{ field: 'points', seen: true }]);
  const three = mergeAnswer({ review: again, form: two.form, clash: two.clash }, { ...again, ...EDITS.menus.theirs }, { concepts });
  assert.deepEqual(three.clash, [{ field: 'points', seen: true }, { field: 'menus', seen: false }]);
  assert.deepEqual(mergeAnswer({ review, form }, first, { concepts, seen: true }).clash, [{ field: 'points', seen: true }]);
  /* 저장하면 안내대로 덮었으므로 거둔다. 사람이 저장된 값과 같게 고쳐도 알릴 것이 없다 */
  assert.deepEqual(save({ review: again, form: two.form, clash: two.clash }, again).tab.clash, []);
  assert.deepEqual(save({ review: again, form: two.form, clash: two.clash }, again, (f) => ({ ...f, points: ['저장하는 동안 고친 일'] })).tab.clash, []);
  assert.deepEqual(shownClash(two.clash, again, { ...two.form, points: ['또 다른 일'] }, concepts), []);
});

test('저장 답에 다른 곳의 변경이 실려 오면: 고치지 않은 칸은 바꾸고, 저장하는 동안 고친 칸이면 겹친다', () => {
  const server = { ...review, ...EDITS.points.theirs, ...EDITS.places.theirs };
  const start = open(review);
  start.form = EDITS.extraRequest.mine(start.form);
  const quiet = save(start, server);
  assert.deepEqual([quiet.left, quiet.tab.form.points, quiet.got.placesLoaded], [[], ['다른 일'], true]);
  const { tab, left } = save(start, server, EDITS.points.mine);
  assert.deepEqual([left, tab.clash], [['points'], [{ field: 'points', seen: false }]]);
});

test('다른 곳에서 글 종류가 바뀌었으면 고르지 않은 종류는 따라가고, 고른 종류는 둔다', () => {
  const now = { ...vlog, postType: POST_REVIEW, places: null, place: book };
  const got = mergeAnswer({ review: vlog, form: savedForm(vlog, concepts) }, now, { concepts });
  assert.deepEqual([got.turned, got.form.postType, patchBody(now, got.form)], [true, POST_REVIEW, null]);
  const chosen = switchPostType(savedForm(vlog, concepts), POST_REVIEW);
  const kept = mergeAnswer({ review: vlog, form: chosen }, { ...vlog, places: [park] }, { concepts });
  assert.deepEqual([kept.turned, kept.form.postType, placesToSave(kept.form.places)], [false, POST_REVIEW, [park]]);
});

test('화면이 스스로 바꾼 컨셉은 고친 것이 아니고, vlog에서 보내지 않는 칸은 겹쳤다고 알리지 않는다', () => {
  const old = { ...review, conceptId: 'c0', conceptName: '털털한' };
  const opened = savedForm(old, concepts);
  assert.equal(opened.conceptId, 'c1');
  const got = mergeAnswer({ review: old, form: opened }, { ...old, ...EDITS.conceptId.theirs }, { concepts });
  assert.deepEqual([got.form.conceptId, got.clash], ['c3', []]);
  const form = switchPostType(EDITS.category.mine(savedForm(review, concepts)), POST_VLOG);
  const now = { ...review, ...EDITS.category.theirs };
  const hidden = mergeAnswer({ review, form }, now, { concepts });
  assert.deepEqual(shownClash(hidden.clash, now, hidden.form, concepts), []);
  assert.deepEqual(shownClash(hidden.clash, now, switchPostType(hidden.form, POST_REVIEW), concepts).map((it) => it.field), ['category']);
});

test('vlog로 저장해도 보내지 않은 카테고리는 저장된 것으로 치지 않아, 다른 곳에서 바뀌었으면 맛집 리뷰로 돌아올 때 알린다', () => {
  const start = open(review);
  start.form = switchPostType(EDITS.category.mine(start.form), POST_VLOG);
  const { tab, left } = save(start, { ...review, ...EDITS.category.theirs });
  assert.deepEqual([left, tab.form.category, shownClash(tab.clash, tab.review, tab.form, concepts)], [[], '카페', []]);
  assert.deepEqual(shownClash(tab.clash, tab.review, switchPostType(tab.form, POST_REVIEW), concepts).map((it) => it.field), ['category']);
});

test('formFromReview로 연 화면은 저장할 것이 없다', () => {
  for (const saved of [review, vlog]) assert.deepEqual(unsavedFields(saved, formFromReview(saved), concepts), []);
});

test('협찬 사이트를 고른 것도 한 칸으로 맞춘다: 저장 답, 저장하는 동안 고침, 다른 곳의 변경, 불러오기', () => {
  const start = open(review);
  start.form = pickSite('site-a')(start.form);
  const body = patchBody(review, start.form);
  assert.deepEqual([body, sentFields(body)], [{ sponsorTemplateId: 'site-a' }, ['sponsor']]);
  const saved = { ...review, ...siteSaved('site-a') };
  const answer = (during) => mergeAnswer({ ...start, form: during(start.form) }, saved, { sent: { form: start.form, fields: sentFields(body) }, concepts });
  const quiet = answer((f) => f);
  assert.deepEqual([unsavedFields(saved, quiet.form, concepts), quiet.clash], [[], []]);
  const late = answer(pickSite('site-b'));
  assert.deepEqual([patchBody(saved, late.form), late.clash], [{ sponsorTemplateId: 'site-b' }, []]);

  const other = { ...review, ...siteSaved('site-c') };
  const loaded = mergeAnswer({ review: saved, form: savedForm(saved, concepts) }, other, { concepts });
  assert.deepEqual([loaded.form.sponsorTemplateId, patchBody(other, loaded.form), loaded.clash], ['site-c', null, []]);
  const both = mergeAnswer({ review: saved, form: pickSite('site-b')(savedForm(saved, concepts)) }, other, { concepts });
  assert.deepEqual([both.form.sponsorTemplateId, both.clash], ['site-b', [{ field: 'sponsor', seen: false }]]);
  const back = loadClash({ review: other, form: both.form, clash: both.clash }, concepts);
  assert.deepEqual([back.fields, back.form.sponsorTemplateId, patchBody(other, back.form)], [['sponsor'], 'site-c', null]);
});

/* 답만 잃은 저장(T-128i): sent를 보냈고 서버에는 landed가 저장됐다 */
const lose = (saved, sent, error = new TypeError('끊김')) => {
  const body = patchBody(saved, sent);
  return { landed: patched(saved, body), lost: [lostSave(sent, body, error)] };
};

test('답만 잃은 저장: 다시 읽은 값이 보낸 값이면 내 저장이고, 더 고친 값은 남아 다음에 간다(칸마다)', () => {
  for (const [field, { mine, theirs }] of Object.entries(EDITS)) {
    const opened = savedForm(review, concepts);
    const sent = mine(opened);
    const { landed, lost } = lose(review, sent);
    const read = (form, now) => mergeAnswer({ review, form, lost }, now, { concepts });
    const quiet = read(sent, landed);
    assert.deepEqual([quiet.clash, patchBody(landed, quiet.form)], [[], null], `${field}: 더 고치지 않음`);
    const more = savedForm({ ...review, ...theirs }, concepts);
    const got = read(more, landed);
    assert.deepEqual([got.clash, unsavedFields(landed, got.form, concepts)], [[], [field]], `${field}: 겹침이 아니고 남는다`);
    assert.equal(value(got.form, field), value(more, field), field);
    /* 처음 값으로 되돌렸으면 그것도 고친 것이다. 보냈던 값으로 바뀌지 않는다 */
    const undone = read(opened, landed);
    assert.deepEqual([undone.clash, unsavedFields(landed, undone.form, concepts)], [[], [field]], `${field}: 되돌림`);
    const failed = read(sent, review);
    assert.deepEqual([failed.clash, unsavedFields(review, failed.form, concepts)], [[], [field]], `${field}: 저장되지 않았으면 다시 보낸다`);
  }
});

test('답만 잃은 사이 다른 곳에서도 바꾸었으면 겹침이다(칸마다). 보내지 않은 칸은 전과 같다', () => {
  for (const [field, { mine, theirs }] of Object.entries(EDITS)) {
    const opened = savedForm(review, concepts);
    const { lost } = lose(review, mine(opened));
    for (const form of [mine(opened), opened]) {
      const got = mergeAnswer({ review, form, lost }, { ...review, ...theirs }, { concepts });
      assert.deepEqual(got.clash, [{ field, seen: false }], field);
      assert.equal(value(got.form, field), value(form, field), field);
    }
  }
  const { landed, lost } = lose(review, EDITS.points.mine(savedForm(review, concepts)));
  const got = mergeAnswer({ review, form: EDITS.menus.mine(savedForm(review, concepts)), lost }, { ...landed, ...EDITS.menus.theirs }, { concepts });
  assert.deepEqual(got.clash, [{ field: 'menus', seen: false }]);
});

test('여러 번 답을 잃었으면 그중 하나와 같아도 내 저장이고, 본 안내대로 덮은 값이 저장됐으면 안내도 거둔다', () => {
  const [first, second, third] = ['첫 이름', '둘째 이름', '셋째 이름'].map((storeName) => ({ ...savedForm(review, concepts), storeName }));
  const lost = [first, second].map((form) => lostSave(form, patchBody(review, form), { status: 502 }));
  for (const sent of [first, second]) {
    const got = mergeAnswer({ review, form: third, clash: [{ field: 'storeName', seen: true }], lost }, { ...review, storeName: sent.storeName }, { concepts });
    assert.deepEqual([got.clash, got.form.storeName], [[], '셋째 이름']);
  }
});

test('답을 잃은 저장 뒤 처음 값으로 되돌리면 남은 칸으로 보고 다시 보낸다. 서버가 거절한 저장이면 보내지 않는다', () => {
  const opened = savedForm(review, concepts);
  for (const [field, { mine }] of Object.entries(EDITS)) {
    const { lost } = lose(review, mine(opened));
    /* 지운 위치는 화면에서 되살릴 수 없다 */
    if (field !== 'location') assert.deepEqual([unsavedFields(review, opened, concepts, lost), sentFields(bodyToSend(review, opened, lost))], [[field], [field]], field);
    assert.deepEqual(bodyToSend(review, mine(opened), lost), patchBody(review, mine(opened)), field);
    const refused = lose(review, mine(opened), { status: 409 }).lost;
    assert.deepEqual([unsavedFields(review, opened, concepts, refused), bodyToSend(review, opened, refused)], [[], null], field);
  }
  assert.equal(bodyToSend(review, opened), null);
});

test('글 종류를 바꾼 저장의 답을 잃고 종류를 되돌렸으면, 종류와 장소가 화면 값으로 남는다', () => {
  const opened = savedForm(vlog, concepts);
  const { landed, lost } = lose(vlog, { ...switchPostType(opened, POST_REVIEW), menus: [{ name: '가상 국수', price: '' }] });
  assert.deepEqual([landed.postType, landed.place], [POST_REVIEW, book]);
  const got = mergeAnswer({ review: vlog, form: opened, lost }, landed, { concepts });
  assert.deepEqual([got.turned, got.form.postType, got.form.places.length, got.clash], [false, POST_VLOG, 2, []]);
  assert.deepEqual(patchBody(landed, got.form).places, [book, cafe]);
});

test('글 종류를 바꾼 저장이 들어가지 않았고 장소는 고치지 않았으면, 다른 곳에서 늘어난 장소를 겹침 없이 불러온다', () => {
  const one = { ...vlog, places: [book] };
  const sent = switchPostType(savedForm(one, concepts), POST_REVIEW);
  for (const error of [{ status: 409 }, { status: 502 }, new TypeError('끊김')]) {
    const lost = [lostSave(sent, patchBody(one, sent), error)];
    const got = mergeAnswer({ review: one, form: sent, lost }, { ...one, places: [book, cafe, park] }, { concepts });
    assert.deepEqual([got.placesLoaded, got.form.places.length, got.form.postType, got.clash], [true, 3, POST_REVIEW, []]);
  }
});

/* 협찬의 네 가지: 저장된 값(saved)과 화면에서 고르기(pick) */
const pasted = '<a href="https://example.com/pasted">나</a>';
const SPONSORS = {
  '사이트 A': { saved: siteSaved('site-a'), pick: pickSite('site-a') },
  '사이트 B': { saved: siteSaved('site-b'), pick: pickSite('site-b') },
  '붙여 넣기': { saved: { sponsorTemplateId: null, sponsorCode: pasted }, pick: (f) => ({ ...f, sponsorMode: 'paste', sponsorCode: pasted }) },
  없음: { saved: { sponsorTemplateId: null, sponsorCode: null }, pick: (f) => ({ ...f, sponsorMode: 'none' }) },
};
const sponsorOf = ({ sponsorTemplateId, sponsorCode }) => ({ sponsorTemplateId, sponsorCode });

test('협찬을 바꾼 저장의 답을 잃고 처음 협찬으로 되돌리면, 저장됐든 아니든 다음 저장으로 처음 협찬이 남는다(맛집 리뷰와 vlog)', () => {
  const turns = [['사이트 A', '붙여 넣기'], ['사이트 A', '없음'], ['사이트 A', '사이트 B'], ['없음', '사이트 A'], ['붙여 넣기', '사이트 A'], ['없음', '붙여 넣기'], ['붙여 넣기', '없음']];
  for (const base of [review, vlog]) for (const [from, to] of turns) {
    const name = `${base.postType}: ${from} → ${to} → ${from}`;
    const saved = { ...base, ...SPONSORS[from].saved };
    const sent = SPONSORS[to].pick(savedForm(saved, concepts));
    const { landed, lost } = lose(saved, sent);
    assert.deepEqual(sponsorOf(landed), SPONSORS[to].saved, name);
    const back = SPONSORS[from].pick(sent);
    assert.deepEqual(unsavedFields(saved, back, concepts, lost), ['sponsor'], name);
    const body = bodyToSend(saved, back, lost);
    assert.deepEqual(sentFields(body ?? {}), ['sponsor'], name);
    for (const server of [landed, saved]) {
      const now = patched(server, body);
      assert.deepEqual(sponsorOf(now), SPONSORS[from].saved, name);
      const { form } = mergeAnswer({ review: saved, form: back, lost }, now, { sent: { form: back, fields: sentFields(body) }, concepts });
      assert.deepEqual(unsavedFields(now, form, concepts), [], name);
    }
  }
});

test('거절된 저장과 같은 값을 다른 곳에서 저장했으면 내 저장이 아니다: 더 고친 칸은 겹침이다(칸마다)', () => {
  for (const [field, { mine, theirs }] of Object.entries(EDITS)) {
    const sent = mine(savedForm(review, concepts));
    const more = savedForm({ ...review, ...theirs }, concepts);
    for (const status of [400, 409]) {
      const { landed: elsewhere, lost } = lose(review, sent, { status });
      const got = mergeAnswer({ review, form: more, lost }, elsewhere, { concepts });
      assert.deepEqual(got.clash, [{ field, seen: false }], `${field}: ${status}`);
      assert.equal(value(got.form, field), value(more, field), field);
    }
    const { landed, lost } = lose(review, sent, { status: 502 });
    assert.deepEqual(mergeAnswer({ review, form: more, lost }, landed, { concepts }).clash, [], `${field}: 저장됐을 수 있는 5xx는 내 저장이다`);
  }
});

test('거절된 저장 뒤 처음 값으로 되돌렸으면 고친 것이 아니라, 다른 곳에서 바뀐 값을 겹침 없이 받는다(칸마다)', () => {
  const opened = savedForm(review, concepts);
  for (const [field, { mine, theirs }] of Object.entries(EDITS)) {
    const server = { ...review, ...theirs };
    const { lost } = lose(review, mine(opened), { status: 400 });
    const got = mergeAnswer({ review, form: opened, lost }, server, { concepts });
    assert.deepEqual([got.clash, unsavedFields(server, got.form, concepts)], [[], []], field);
    assert.equal(value(got.form, field), value(savedForm(server, concepts), field), field);
  }
});
