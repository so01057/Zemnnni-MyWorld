import { test } from 'node:test';
import assert from 'node:assert/strict';
import { FEEDBACK_MAX, feedbackBlockReason, feedbackBody, feedbackError, feedbackLine, ownerFeedbackView, latestVersion, baseVersionView, forkLine, isDeletedVersion, loadFeedbackDraft, saveFeedbackDraft, versionName, versionOptionLabel } from './revise.js';

const open = { reviewConfirmed: false, draftStatus: 'DRAFT', drafting: false, dirty: false };

test('막는 이유: 확정 리뷰 → DRAFT 아님 → 생성 중 → 사진 올리는 중 → 저장 안 한 고침 순서', () => {
  assert.equal(feedbackBlockReason(open), null);
  assert.match(feedbackBlockReason({ ...open, reviewConfirmed: true, drafting: true, dirty: true }), /확정한 리뷰/);
  assert.match(feedbackBlockReason({ ...open, draftStatus: 'CONFIRMED', drafting: true }), /확정한 초안/);
  assert.match(feedbackBlockReason({ ...open, drafting: true, uploading: true, dirty: true }), /만드는 중/);
  assert.match(feedbackBlockReason({ ...open, uploading: true, dirty: true }), /사진을 올리는 중/);
  assert.equal(feedbackBlockReason({ ...open, dirty: true }), '고친 내용을 먼저 저장해 주세요.');
});

test('의견 검사: 공백뿐이면 막고, 앞뒤 공백을 뺀 1000자까지', () => {
  assert.match(feedbackError('   \n '), /적어 주세요/);
  assert.equal(feedbackError(' 지어낸 의견 '), null);
  assert.equal(feedbackError(`  ${'가'.repeat(FEEDBACK_MAX)}  `), null);
  assert.match(feedbackError('가'.repeat(FEEDBACK_MAX + 1)), /1000자까지/);
  assert.deepEqual(feedbackBody('  지어낸 의견\n둘째 줄 '), { feedback: '지어낸 의견\n둘째 줄' });
});

test('주인 의견 보고서: 없거나 빈 의견이면 null', () => {
  assert.equal(ownerFeedbackView(null), null);
  assert.equal(ownerFeedbackView({}), null);
  assert.equal(ownerFeedbackView({ ownerFeedback: { fromVersion: 1, feedback: '  ' } }), null);
  assert.deepEqual(ownerFeedbackView({ ownerFeedback: { fromVersion: 2, feedback: '지어낸\n의견', appliedNote: ' 고쳤어요 ' } }),
    { fromVersion: 2, text: '지어낸\n의견', feedback: '지어낸 의견', appliedNote: '고쳤어요', latestVersion: null, branched: false, branchNote: '', chainNote: '', menuBoardNote: '', menuBoardExclude: [], menuBoardIgnored: [] });
  assert.equal(ownerFeedbackView({ ownerFeedback: { fromVersion: 'x', feedback: '지어낸' } }).fromVersion, null);
});

test('버전 고르기 한 줄: 30자에서 자르고 어느 버전에 준 의견인지', () => {
  assert.equal(feedbackLine({}), '');
  assert.equal(feedbackLine({ ownerFeedback: { fromVersion: 1, feedback: '국물 얘기 더' } }), '1번째에 준 의견 "국물 얘기 더"');
  const long = feedbackLine({ ownerFeedback: { fromVersion: 1, feedback: '가'.repeat(40) } });
  assert.equal(long, `1번째에 준 의견 "${'가'.repeat(30)}…"`);
  assert.equal(feedbackLine({ ownerFeedback: { feedback: '지어낸' } }), '의견 "지어낸"');
});

test('버전 option 글', () => {
  assert.equal(versionOptionLabel({ version: 1, status: 'DRAFT' }, null), '1번째');
  assert.equal(versionOptionLabel({ version: 2, status: 'CONFIRMED' }, { ownerFeedback: { fromVersion: 1, feedback: '짧게' } }),
    '2번째 (확정) · 1번째에 준 의견 "짧게"');
});

test('최신 버전: 목록과 서버 값 중 큰 값, 모르면 null', () => {
  assert.equal(latestVersion([{ version: 1 }, { version: 5 }], 4), 5);
  assert.equal(latestVersion([{ version: 2 }], 3), 3);
  assert.equal(latestVersion([], undefined), null);
});

test('바탕 버전 안내: 최신이 아니면 stale', () => {
  assert.deepEqual(baseVersionView(4, 5), { base: '4번째 초안 기준으로 다시 써요.', stale: true, latest: 5 });
  assert.equal(baseVersionView(5, 5).stale, false);
  assert.equal(baseVersionView(5, null).stale, false);
});

test('갈라짐 한 줄: 의견으로 만든 버전만', () => {
  assert.equal(forkLine({ ownerFeedback: { fromVersion: 4, feedback: '줄여 줘' } }), '4번째에서 갈라짐');
  assert.equal(forkLine({ ownerFeedback: { feedback: '줄여 줘' } }), '');
  assert.equal(forkLine({}), '');
  assert.equal(forkLine({ ownerFeedback: { fromVersion: 4, feedback: 'x', branched: true, latestVersion: 5, branchNote: '최신 버전(5)이 아닌 버전 4에서 갈라진 버전입니다.' } }),
    '4번째에서 갈라짐 · 그때 최신은 5번째였어요');
  assert.equal(forkLine({ ownerFeedback: { fromVersion: 4, feedback: 'x', branched: true, branchNote: '서버 문장' } }), '4번째에서 갈라짐');
  assert.deepEqual(ownerFeedbackView({ ownerFeedback: { fromVersion: 1, feedback: 'x', menuBoardExclude: [' 가 ', ''], menuBoardIgnored: ['나'] } }).menuBoardExclude, ['가']);
});

test('쓰던 의견 글은 리뷰와 사용자 단위로 남고 비우면 지운다', () => {
  const m = new Map();
  const storage = { getItem: (k) => m.get(k) ?? null, setItem: (k, v) => m.set(k, v), removeItem: (k) => m.delete(k) };
  const [mine, other] = ['yuunnmy:feedback:r1:user-a', 'yuunnmy:feedback:r1:user-b'];
  assert.equal(loadFeedbackDraft('r1', mine, storage), '');
  saveFeedbackDraft(mine, '둘째 문단을 줄여 줘', storage);
  assert.equal(loadFeedbackDraft('r1', mine, storage), '둘째 문단을 줄여 줘');
  assert.equal(loadFeedbackDraft('r1', other, storage), '', '다음 사람에게는 보이지 않는다');
  saveFeedbackDraft(other, '제목을 바꿔 줘', storage);
  assert.equal(loadFeedbackDraft('r1', mine, storage), '둘째 문단을 줄여 줘', '원래 주인에게는 남는다');
  saveFeedbackDraft(mine, '', storage);
  assert.equal(loadFeedbackDraft('r1', mine, storage), '');
  const broken = { getItem() { throw new Error('x'); }, setItem() { throw new Error('x'); }, removeItem() { throw new Error('x'); } };
  assert.equal(loadFeedbackDraft('r1', mine, broken), '');
  saveFeedbackDraft(mine, 'a', broken);
});

test('사용자를 나누기 전의 의견 글은 읽지 않고 지운다. 사용자를 모르면 저장하지도 않는다', () => {
  const m = new Map([['yuunnmy:feedback:r1', '누구 것인지 모르는 글']]);
  const storage = { getItem: (k) => m.get(k) ?? null, setItem: (k, v) => m.set(k, v), removeItem: (k) => m.delete(k) };
  assert.equal(loadFeedbackDraft('r1', 'yuunnmy:feedback:r1:user-a', storage), '');
  assert.equal(m.size, 0);
  saveFeedbackDraft(null, '저장하지 않는 글', storage);
  assert.equal(loadFeedbackDraft('r1', null, storage), '');
  assert.equal(m.size, 0);
});

test('지운 버전을 가리키면 "지운 n번째"로 쓴다(T-40cz, #282 NOTES)', () => {
  const kept = [3, 1];
  assert.equal(isDeletedVersion(2, kept), true);
  assert.equal(isDeletedVersion(3, kept), false);
  assert.equal(isDeletedVersion(2, undefined), false);
  assert.equal(versionName(2, kept), '지운 2번째');
  assert.equal(versionName(1, kept), '1번째');
  const report = { ownerFeedback: { fromVersion: 2, feedback: '국물 얘기 더' } };
  assert.equal(forkLine(report, kept), '지운 2번째에서 갈라짐');
  assert.equal(forkLine(report), '2번째에서 갈라짐');
  assert.equal(feedbackLine(report, kept), '지운 2번째에 준 의견 "국물 얘기 더"');
  assert.equal(versionOptionLabel({ version: 3, status: 'DRAFT' }, report, kept), '3번째 · 지운 2번째에 준 의견 "국물 얘기 더"');
  const branched = { ownerFeedback: { fromVersion: 1, feedback: 'x', branched: true, latestVersion: 2 } };
  assert.equal(forkLine(branched, kept), '1번째에서 갈라짐 · 그때 최신은 지운 2번째였어요');
  assert.equal(forkLine(branched, [1, 2, 3]), '1번째에서 갈라짐 · 그때 최신은 2번째였어요');
});
