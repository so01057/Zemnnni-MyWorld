import { test } from 'node:test';
import assert from 'node:assert/strict';
import { callRow, cliNote, formatTokens, formatUsd, stepLabel, usageTotalLine, usageView } from './usage.js';

/* 지어낸 숫자. 실제 호출 기록이 아니다 */
const total = {
  inputTokens: 12000, outputTokens: 3400, cacheWriteTokens: 2000, cacheReadTokens: 800, webSearches: 1,
  apiUsd: 0.0421, apiEquivUsd: 0.1234, apiCalls: 3, cliCalls: 2, failedCalls: 1, unpricedCalls: 0,
};

test('금액: 0은 "0원", 없으면 "모름", 아주 작은 값과 1 이상은 자리수를 달리', () => {
  assert.equal(formatUsd(0), '0원');
  assert.equal(formatUsd(null), '모름');
  assert.equal(formatUsd(undefined), '모름');
  assert.equal(formatUsd('x'), '모름');
  assert.equal(formatUsd(0.00004), '$0.0001 미만');
  assert.equal(formatUsd(0.01234), '$0.0123');
  assert.equal(formatUsd(1.5), '$1.50');
  assert.equal(formatTokens(1234567), '1,234,567');
  assert.equal(formatTokens(null), '0');
});

test('단계 이름: 기능 id를 한글로, 표에 없으면 그대로', () => {
  assert.equal(stepLabel('review.draft.write'), '작가');
  assert.equal(stepLabel('review.draft.edit'), '편집장');
  assert.equal(stepLabel('review.draft.revise'), '고치기');
  assert.equal(stepLabel('review.draft.menus'), '메뉴 채우기');
  assert.equal(stepLabel('review.photo.analysis'), '사진 분석');
  assert.equal(stepLabel('review.draft.feedback'), '의견 고치기');
  assert.equal(stepLabel('review.fake.step'), 'review.fake.step');
});

test('표 줄: API는 실제 비용, CLI는 청구 없음, 표에 없는 모델은 가격 모름', () => {
  const api = callRow({ step: 'review.draft.write', backend: 'api', model: 'fake-model', status: 'DONE', inputTokens: 1000, outputTokens: 200, cacheWriteTokens: 50, cacheReadTokens: 50, costUsd: 0.012, apiEquivUsd: 0.012 });
  assert.equal(api.step, '작가');
  assert.equal(api.backend, 'API');
  assert.equal(api.cost, '$0.0120');
  assert.equal(api.cache, '100');
  assert.equal(api.failed, false);
  const free = callRow({ step: 'review.draft.edit', backend: 'api', status: 'FAILED', costUsd: 0, apiEquivUsd: 0 });
  assert.equal(free.cost, '0원');
  assert.equal(free.failed, true);
  const cli = callRow({ step: 'review.draft.edit', backend: 'cli', costUsd: null, apiEquivUsd: 0.03 });
  assert.equal(cli.cost, '청구 없음');
  assert.equal(cli.equiv, '$0.0300');
  const unknown = callRow({ step: 'review.draft.edit', backend: 'api', costUsd: null, apiEquivUsd: null, warning: '지어낸 경고' });
  assert.equal(unknown.cost, '가격 모름');
  assert.equal(unknown.equiv, '가격 모름');
  assert.equal(unknown.note, '지어낸 경고');
});

test('합계: 토큰·두 금액·호출 수, CLI가 있으면 안내 한 줄', () => {
  const v = usageView({ total, calls: [{ step: 'review.draft.write', backend: 'api', costUsd: 0.04, apiEquivUsd: 0.04 }] });
  assert.equal(v.tokens, '입력 12,000 · 출력 3,400 · 캐시 쓰기 2,000 · 캐시 읽기 800');
  assert.equal(v.apiUsd, '$0.0421');
  assert.equal(v.equivUsd, '$0.1234');
  assert.equal(v.calls, 'API 3번 · CLI 2번 (실패 1번)');
  assert.equal(v.cli, 'CLI는 구독으로 돌아 실제 청구 없음, API였다면 $0.0813');
  assert.equal(v.rows.length, 1);
  assert.equal(usageView(undefined, total).rows.length, 0);
  assert.equal(usageView(null, null), null);
  assert.equal(cliNote({ ...total, cliCalls: 0 }), null);
  assert.equal(usageView({ total: { ...total, unpricedCalls: 2 } }).apiUsd, '$0.0421 (가격 모름 2건 빼고)');
});

test('목록 한 줄: CLI가 있으면 API였다면을 함께, 없으면 비용과 토큰만', () => {
  assert.equal(usageTotalLine(total), '비용 $0.0421 · API였다면 $0.1234 · 토큰 18,200');
  assert.equal(usageTotalLine({ ...total, cliCalls: 0, apiUsd: 0 }), '비용 0원 · 토큰 18,200');
  assert.equal(usageTotalLine({ ...total, unpricedCalls: 1 }), '비용 $0.0421 · API였다면 $0.1234 · 가격 모름 1건 · 토큰 18,200');
  assert.equal(usageTotalLine(undefined), '');
});
