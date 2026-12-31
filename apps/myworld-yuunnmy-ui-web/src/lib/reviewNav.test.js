import { test } from 'node:test';
import assert from 'node:assert/strict';
import { EMPTY_STATE, WRONG_STATE, draftEntries, fieldEntries, foldEntries, isDraftsFirst, panelHeight, peekHeight, pickSection, runState, watchPerson } from './reviewNav.js';
import { formFromReview } from './review.js';
import { POST_VLOG } from './vlog.js';

/* 이름과 의견은 지어낸 값 */
const drafts = (n) => Array.from({ length: n }, (_, i) => ({ version: i + 1, status: 'DRAFT', ownerFeedback: null }));
const noPhotos = { count: 0, active: 0, failed: 0 };
const threePhotos = { ...noPhotos, count: 3 };
const food = (more) => ({ ...formFromReview(null), storeName: '가상 국수집', menus: [{ name: '가상 국수', price: '' }], points: ['지어낸 포인트'], conceptId: 'c1', ...more });
const vlog = (more) => food({ postType: POST_VLOG, menus: [], ...more });
const statesOf = (entries) => Object.fromEntries(entries.filter((e) => e.state).map((e) => [e.key, e.state.text]));

test('초안 줄은 최신 먼저이고, 확정과 그 버전을 만든 의견이 붙는다. 목록을 모르면 null', () => {
  assert.equal(draftEntries(null), null);
  assert.deepEqual(draftEntries([]), []);
  const [one, two, three] = drafts(3);
  const list = draftEntries([two, { ...three, status: 'CONFIRMED', ownerFeedback: { fromVersion: 2, feedback: '지어낸 의견' } }, one]);
  assert.deepEqual(list.map((d) => d.label), ['3번째 초안', '2번째 초안', '1번째 초안']);
  assert.deepEqual(list.map((d) => d.state?.text ?? null), ['확정', null, null]);
  assert.match(list[0].note, /2번째.*지어낸 의견/);
  assert.ok(!list[1].note);
});

test('초안이 다섯 개를 넘으면 접되 지금 보는 초안은 남긴다', () => {
  const view = (n, how) => {
    const { shown, hidden } = foldEntries(draftEntries(drafts(n)), how);
    return [shown.map((d) => d.version), hidden];
  };
  assert.deepEqual(view(0), [[], 0]);
  assert.deepEqual(view(5), [[5, 4, 3, 2, 1], 0]);
  assert.deepEqual(view(7), [[7, 6, 5, 4, 3], 2]);
  assert.deepEqual(view(7, { current: 1 }), [[7, 6, 5, 4, 3, 1], 1]);
  assert.deepEqual(view(7, { open: true }), [[7, 6, 5, 4, 3, 2, 1], 0]);
});

test('만드는 중과 실패는 글로 알리고, 만드는 중이 앞선다', () => {
  assert.equal(runState(null), null);
  assert.equal(runState({ draftingYn: 'N', draftError: null }), null);
  assert.equal(runState({ draftingYn: 'N', draftError: '지어낸 까닭' }).text, '실패');
  assert.equal(runState({ draftingYn: 'Y', draftError: '지어낸 까닭' }).text, '만드는 중');
});

test('초안 칸은 초안이 있거나 만드는 중이거나 실패했을 때 맨 위다. 목록이 오기 전에는 리뷰의 마지막 버전으로 본다', () => {
  assert.equal(isDraftsFirst(null, null), false);
  assert.equal(isDraftsFirst({ latestDraftVersion: 2 }, null), true);
  assert.equal(isDraftsFirst({ latestDraftVersion: 2 }, []), false, '모두 지웠다');
  assert.equal(isDraftsFirst({}, drafts(1)), true);
  assert.equal(isDraftsFirst({ draftingYn: 'Y' }, []), true);
  assert.equal(isDraftsFirst({ draftError: '지어낸 까닭' }, []), true);
});

test('맛집의 입력 칸: 차례, 사진 장수, 비었거나 틀린 칸', () => {
  const full = fieldEntries(food(), { photos: threePhotos });
  assert.deepEqual(full.map((e) => e.label), ['가게', '시킨 메뉴', '포인트', '컨셉', '추가 요청', '사진']);
  assert.equal(full.at(-1).count, '3장');
  assert.deepEqual(statesOf(full), {});
  const blank = fieldEntries(food({ storeName: ' ', menus: [], points: [], conceptId: null }), { photos: noPhotos });
  assert.deepEqual(blank.filter((e) => e.state === EMPTY_STATE).map((e) => e.key), ['store', 'menus', 'points', 'concept', 'photos']);
  assert.equal(blank.at(-1).count, '');
  assert.deepEqual(statesOf(fieldEntries(food({ conceptId: null }), { photos: threePhotos, concepts: [] })), {}, '고를 컨셉이 없으면 묻지 않는다');
  const wrong = fieldEntries(food(), { photos: threePhotos, errors: { extraRequest: '지어낸 오류', 'menus[0].name': '지어낸 오류' } });
  assert.deepEqual(wrong.filter((e) => e.state === WRONG_STATE).map((e) => e.key), ['menus', 'extra']);
});

test('사진 줄은 올리는 중, 못 올림을 장수와 함께 알린다', () => {
  const photo = (photos) => {
    const { count, state } = fieldEntries(food(), { photos }).at(-1);
    return [count, state?.text];
  };
  assert.deepEqual(photo({ count: 3, active: 1, failed: 1 }), ['3장', '올리는 중']);
  assert.deepEqual(photo({ count: 3, active: 0, failed: 2 }), ['3장', '2장 못 올림']);
});

test('vlog의 입력 칸: 그 화면의 차례이고 메뉴는 비어도 된다. 읽기 전용이면 없는 칸과 상태를 뺀다', () => {
  const keys = (form, more) => fieldEntries(form, { photos: noPhotos, ...more }).map((e) => e.key);
  const all = ['topic', 'places', 'photos', 'points', 'concept', 'menus', 'extra', 'sponsor'];
  assert.deepEqual(keys(vlog()), all);
  assert.deepEqual(statesOf(fieldEntries(vlog({ storeName: '' }), { photos: threePhotos })), { topic: '비었음' });
  assert.deepEqual(keys(vlog(), { readOnly: true }), all.filter((key) => key !== 'menus' && key !== 'sponsor'));
  assert.deepEqual(keys(vlog(), { readOnly: true, hasSponsor: true }), all.filter((key) => key !== 'menus'));
  assert.deepEqual(statesOf(fieldEntries(vlog({ storeName: '' }), { photos: noPhotos, readOnly: true })), {});
});

test('펼친 초안 목록은 고정 바 위까지만 쓰고, 바가 높아 자리가 없으면 화면 끝까지 쓴다', () => {
  assert.equal(panelHeight({ top: 107, viewport: 664, bar: 69 }), 488);
  assert.equal(panelHeight({ top: 107.4, viewport: 664 }), 556);
  assert.equal(panelHeight({ top: 190, viewport: 390, bar: 150 }), 200);
  assert.equal(panelHeight({ top: 380, viewport: 390 }), 120);
});

test('지금 보는 칸: 고른 칸이 먼저, 아니면 줄을 지난 마지막 칸, 없으면 맨 위 칸', () => {
  const rects = [{ key: 'store', top: -300 }, { key: 'menus', top: 80 }, { key: 'photos', top: 80 }, { key: 'extra', top: 400 }];
  assert.equal(pickSection(rects, { line: 100 }), 'menus');
  assert.equal(pickSection(rects, { line: 100, kept: 'extra' }), 'extra');
  assert.equal(pickSection(rects, { line: 100, kept: 'gone' }), 'menus');
  assert.equal(pickSection(rects, { line: -500 }), 'store');
  assert.equal(pickSection([], { line: 100 }), null);
});

test('넘치는 목록은 마지막에 보이는 글줄의 가운데에서 끊고, 다 들어가면 남은 자리를 그대로 둔다', () => {
  const lines = [22, 66, 110, 154, 198];
  assert.equal(peekHeight({ lines, max: 130, full: 220 }), 110);
  assert.equal(peekHeight({ lines, max: 154, full: 220 }), 110, '자리 끝에 걸친 가운데는 반이 보이지 않는다');
  assert.equal(peekHeight({ lines, max: 250, full: 220 }), 250);
  assert.equal(peekHeight({ lines: [], max: 130, full: 220 }), 130);
});

test('늦게 온 자료로 다시 맞추기 전: 사람이 스크롤·누르기·키보드를 썼는지 안다. 화면이 옮긴 것과 높이가 바뀌며 밀린 것은 치지 않는다', () => {
  const heard = {};
  const root = { scrollHeight: 2000 };
  const win = {
    scrollY: 0, document: { documentElement: root },
    addEventListener: (type, fn) => { heard[type] = fn; },
    removeEventListener: (type) => { delete heard[type]; },
  };
  let told = 0;
  let at = 0;
  const stop = watchPerson(win, () => { told += 1; }, () => at);
  const scroll = (y, height = root.scrollHeight) => { win.scrollY = y; root.scrollHeight = height; heard.scroll(); };
  at = 500;
  scroll(500);
  assert.equal(told, 0, '화면이 스스로 옮긴 스크롤');
  scroll(800, 2300);
  assert.equal(told, 0, '늦게 온 자료로 높이가 늘며 밀린 것');
  scroll(900);
  assert.equal(told, 1, '스크롤 막대를 끈 것');
  for (const type of ['wheel', 'touchstart', 'pointerdown', 'keydown']) heard[type]();
  assert.equal(told, 5);
  stop();
  assert.deepEqual(Object.keys(heard), []);
});
