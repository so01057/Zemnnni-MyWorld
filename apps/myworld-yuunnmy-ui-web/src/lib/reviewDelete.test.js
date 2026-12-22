import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  DRAFTING_BLOCK, DRAFTING_BLOCK_SHORT, FILES_WARNING, IRREVERSIBLE, NAVER_KEPT, UPLOADING_BLOCK, UPLOADING_BLOCK_SHORT, afterDraftDeletePath, createdLine, draftDeleteState, draftDeletedText,
  isUploading, ordinalLabel, reviewDeleteBlock, reviewDeleteView, reviewDeletedNotice, storeOrdinals,
} from './reviewDelete.js';
import { createUploadStore } from './uploadStore.js';

const at = (h, m = 0) => new Date(2026, 11, 21, h, m).toISOString();

test('같은 가게 이름이 둘 이상이면 만든 순서로 번호, 하나뿐이면 번호 없음', () => {
  /* 서버 순서는 최신 먼저다 */
  const items = [
    { reviewId: '01C', storeName: '지어낸 국수', createdAt: at(15) },
    { reviewId: '01B', storeName: '지어낸 만두', createdAt: at(14) },
    { reviewId: '01A', storeName: ' 지어낸 국수 ', createdAt: at(9) },
  ];
  const ord = storeOrdinals(items);
  assert.deepEqual(ord, { '01A': 1, '01C': 2 });
  assert.equal(ordinalLabel(ord, '01A'), '1번째 리뷰');
  assert.equal(ordinalLabel(ord, '01C'), '2번째 리뷰');
  assert.equal(ordinalLabel(ord, '01B'), '');
});

test('이름은 대소문자를 가리지 않고, 시각이 같거나 없으면 reviewId 순서', () => {
  const items = [
    { reviewId: '01Z', storeName: 'Fake Noodle', createdAt: at(10) },
    { reviewId: '01Y', storeName: 'fake noodle', createdAt: at(10) },
    { reviewId: '01X', storeName: 'FAKE NOODLE' },
  ];
  assert.deepEqual(storeOrdinals(items), { '01Y': 1, '01Z': 2, '01X': 3 });
  assert.deepEqual(storeOrdinals(null), {});
  assert.deepEqual(storeOrdinals([{ storeName: 'x' }, { storeName: 'x' }]), {});
});

test('목록 줄의 만든 때와 컨셉', () => {
  const line = createdLine({ createdAt: at(14, 5), conceptName: '털털한' });
  assert.equal(line, '12월 21일 14:05 만듦 · 털털한');
  assert.equal(createdLine({ createdAt: at(9) }), '12월 21일 09:00 만듦');
  assert.equal(createdLine({ conceptName: ' 단정한 ' }), '단정한');
  assert.equal(createdLine({}), '');
});

test('리뷰 지우기는 확정 뒤 상태에서도 되고, 만드는 중·사진 올리는 중이면 막는다', () => {
  for (const status of ['UPLOADED', 'DRAFTED', 'CONFIRMED', 'SAVED', 'PUBLISHED']) {
    assert.equal(reviewDeleteBlock({ status, draftingYn: 'N' }), null, status);
  }
  assert.equal(reviewDeleteBlock({ status: 'DRAFTED', draftingYn: 'Y' }), DRAFTING_BLOCK);
  assert.equal(reviewDeleteBlock({ status: 'UPLOADED', draftingYn: 'N' }, { uploading: true }), UPLOADING_BLOCK);
  assert.equal(reviewDeleteBlock({ status: 'UPLOADED', draftingYn: 'Y' }, { uploading: true }), DRAFTING_BLOCK);
});

test('목록 지우기: 리뷰 화면을 떠난 뒤에도 보낸 사진이 올라가는 동안은 막고, 끝나면 풀린다', async () => {
  const store = createUploadStore();
  const review = { reviewId: '01A', status: 'UPLOADED', draftingYn: 'N' };
  const listBlock = () => reviewDeleteBlock(review, { uploading: isUploading(store.get('01A')), short: true });
  let finish;
  store.add('01A', [{ name: 'a.jpg', size: 10, type: 'image/jpeg' }, { name: 'b.jpg', size: 10, type: 'image/jpeg' }]);
  store.start('01A', { upload: () => new Promise((resolve) => { finish = resolve; }) });
  let redraws = 0;
  const off = store.subscribe(() => { redraws += 1; });
  /* 리뷰 화면을 떠났다(다음 장부터 멈춤). 보낸 한 장은 아직 올라가는 중 */
  store.stop('01A');
  assert.equal(listBlock(), UPLOADING_BLOCK_SHORT);
  assert.equal(isUploading(store.get('01A'), { withWaiting: true }), true);
  finish([{ photoId: 'p1' }]);
  await new Promise((r) => setTimeout(r, 0));
  assert.ok(redraws > 0, '끝나면 구독한 목록이 다시 그린다');
  /* 남은 장은 멈춰 기다린다. 목록은 지울 수 있고, 리뷰 화면(보내기 방법이 있음)은 기다리는 장도 센다 */
  assert.equal(listBlock(), null);
  assert.equal(isUploading(store.get('01A'), { withWaiting: true }), true);
  /* 지우면 줄을 모두 버린다 */
  store.clear('01A');
  assert.deepEqual(store.get('01A').queue, []);
  assert.equal(isUploading(store.get('01A'), { withWaiting: true }), false);
  off();
});

test('목록 줄의 막는 이유는 짧게, 자리 옮기는 중(placing)도 올리는 중', () => {
  assert.equal(reviewDeleteBlock({ draftingYn: 'Y' }, { short: true }), DRAFTING_BLOCK_SHORT);
  assert.equal(isUploading({ queue: [], placing: true }), true);
  assert.equal(isUploading(undefined), false);
});

test('리뷰 지우기 확인 창: 가게·만든 날짜·사진 수·초안 수, 되돌릴 수 없음', () => {
  const view = reviewDeleteView({ storeName: '지어낸 국수', createdAt: at(14, 5), photoCount: 3, status: 'DRAFTED' }, 2);
  assert.deepEqual(view.facts, [
    { label: '가게', value: '지어낸 국수' },
    { label: '만든 날짜', value: '12월 21일 14:05' },
    { label: '사진', value: '3장' },
    { label: '초안', value: '2개' },
  ]);
  assert.equal(view.irreversible, IRREVERSIBLE);
  assert.equal(view.irreversible, '되돌릴 수 없어요. 사진과 초안이 모두 지워져요.');
  assert.equal(view.naverKept, '');
  assert.equal(reviewDeleteView({ photos: [{}, {}] }, undefined).facts[2].value, '2장');
  assert.equal(reviewDeleteView({}, undefined).facts[3].value, '확인 중');
  assert.equal(reviewDeleteView({}, null).facts[3].value, '확인 중');
  assert.equal(reviewDeleteView({}, 0).facts[3].value, '0개');
});

test('확정·저장된 리뷰면 네이버 글이 남는다는 줄을 더한다', () => {
  for (const status of ['CONFIRMED', 'SAVED', 'PUBLISHED']) assert.equal(reviewDeleteView({ status }, 1).naverKept, NAVER_KEPT, status);
  assert.equal(NAVER_KEPT, '네이버에 이미 저장한 글은 그대로 남아요.');
  assert.equal(reviewDeleteView({ status: 'UPLOADED' }, 0).naverKept, '');
});

test('지운 뒤 알림: 파일을 다 못 지웠으면(filesRemovedYn = N) 경고', () => {
  assert.deepEqual(reviewDeletedNotice('지어낸 국수', { filesRemovedYn: 'Y', warning: null }), { text: '"지어낸 국수" 리뷰를 지웠어요.', warning: '' });
  assert.deepEqual(reviewDeletedNotice('', {}), { text: '리뷰를 지웠어요.', warning: '' });
  const warn = console.warn;
  console.warn = () => {};
  try {
    const n = reviewDeletedNotice('a', { filesRemovedYn: 'N', warning: 'bucket/internal/path 서버 원문' });
    assert.equal(n.warning, FILES_WARNING);
    assert.doesNotMatch(n.warning, /bucket/);
  } finally { console.warn = warn; }
  assert.match(reviewDeletedNotice('a', { filesRemovedYn: 'N' }).warning, /사진 파일 일부를 지우지 못했어요/);
});

test('초안 지우기 버튼: DRAFT 버전만, 확정한 버전·확정한 리뷰에는 없고 만드는 중이면 막는다', () => {
  assert.deepEqual(draftDeleteState({ reviewStatus: 'DRAFTED', draftStatus: 'DRAFT', drafting: false }), { show: true, reason: null });
  assert.deepEqual(draftDeleteState({ reviewStatus: 'DRAFTED', draftStatus: 'DRAFT', drafting: true }), { show: true, reason: DRAFTING_BLOCK });
  assert.equal(draftDeleteState({ reviewStatus: 'CONFIRMED', draftStatus: 'CONFIRMED', drafting: false }).show, false);
  for (const reviewStatus of ['CONFIRMED', 'SAVED', 'PUBLISHED']) {
    assert.equal(draftDeleteState({ reviewStatus, draftStatus: 'DRAFT', drafting: false }).show, false, reviewStatus);
  }
});

test('초안을 지운 뒤 남은 최신 버전, 없으면 리뷰 화면', () => {
  const drafts = [{ version: 4 }, { version: 2 }, { version: 1 }];
  assert.equal(afterDraftDeletePath('r1', drafts, 4), '/reviews/r1/drafts/2');
  assert.equal(afterDraftDeletePath('r1', drafts, 2), '/reviews/r1/drafts/4');
  assert.equal(afterDraftDeletePath('r1', [{ version: 3 }], 3), '/reviews/r1');
  assert.equal(afterDraftDeletePath('r1', null, 1), '/reviews/r1');
  assert.equal(draftDeletedText(2, true), '2번째 초안을 지웠어요.');
  assert.match(draftDeletedText(1, false), /남은 초안이 없어/);
});

test('reviewDeleteView: 창을 열 때 다시 읽은 사진 수가 목록의 수보다 앞선다', () => {
  const r = { storeName: '지어낸 국수', photoCount: 3 };
  assert.equal(reviewDeleteView(r, 1, 5).facts.find((f) => f.label === '사진').value, '5장');
  assert.equal(reviewDeleteView(r, 1, null).facts.find((f) => f.label === '사진').value, '3장');
  assert.equal(reviewDeleteView(r, 1, 0).facts.find((f) => f.label === '사진').value, '0장');
});
