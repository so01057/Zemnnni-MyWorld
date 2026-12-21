/**
 * @파일명 : usage
 * @설명 : 초안 비용(editorReport.usage, 목록의 usageTotal, T-40bf)을 화면 글로 바꾸는 순수 함수.
 *        합계(토큰·API 실제 비용·전부 API였다면·호출 수), 단계별 표 줄, CLI 안내 한 줄, 초안 목록·버전 목록의 합계 한 줄.
 *        금액 단위는 USD 하나다(서버가 셈한 값 그대로). 0은 "$0", 값이 없으면(null) "모름"으로 나눈다.
 *        CLI 호출의 costUsd는 null이고(구독으로 돌아 청구가 없다) "청구 없음", 표에 없는 모델(apiEquivUsd null)은 "가격 모름".
 */

/* 단계(feature id) → 화면 이름. 표에 없으면 id 그대로 */
export const STEP_LABELS = {
  'review.draft.write': '작가',
  'review.draft.edit': '편집장',
  'review.draft.revise': '고치기',
  'review.draft.menus': '메뉴 채우기',
  'review.photo.analysis': '사진 분석',
  'review.photo.menuboard': '사진 분석(메뉴판)',
  'review.draft.feedback': '의견 고치기',
};

export const stepLabel = (step) => STEP_LABELS[step] ?? String(step ?? '');

const num = (v) => (Number.isFinite(Number(v)) ? Number(v) : 0);

/* 1234567 → "1,234,567". 실행 환경 로캘과 상관없이 같은 모양 */
export function formatTokens(v) {
  const n = Math.round(num(v));
  const sign = n < 0 ? '-' : '';
  return sign + String(Math.abs(n)).replace(/\B(?=(\d{3})+(?!\d))/g, ',');
}

/*
 * USD 금액. null·undefined·숫자 아님 → "모름", 0 → "$0", 0.0001 미만 → "$0.0001 미만",
 * 1 미만은 소수 넷째 자리까지, 1 이상은 둘째 자리까지
 */
export function formatUsd(v) {
  if (v === null || v === undefined || v === '' || !Number.isFinite(Number(v))) return '모름';
  const n = Number(v);
  if (n === 0) return '$0';
  if (n < 0.0001) return '$0.0001 미만';
  return n < 1 ? `$${n.toFixed(4)}` : `$${n.toFixed(2)}`;
}

/* 같은 토큰을 API로 불렀다면에서 실제 API 비용을 뺀 것 = CLI 호출이 API였다면 냈을 돈. 부동소수 흔적은 지운다 */
const cliEquiv = (total) => Math.max(0, Math.round((num(total.apiEquivUsd) - num(total.apiUsd)) * 1e9) / 1e9);

const tokenSum = (t) => num(t.inputTokens) + num(t.outputTokens) + num(t.cacheWriteTokens) + num(t.cacheReadTokens);

/* "CLI는 구독으로 돌아 실제 청구 없음, API였다면 $x". CLI 호출이 없으면 null */
export function cliNote(total) {
  if (!total || num(total.cliCalls) === 0) return null;
  return `CLI는 구독으로 돌아 실제 청구 없음, API였다면 ${formatUsd(cliEquiv(total))}`;
}

/* 가격 모름 호출이 있으면 금액 뒤에 붙일 말 */
const unpricedSuffix = (total) => (num(total?.unpricedCalls) > 0 ? ` (가격 모름 ${num(total.unpricedCalls)}건 빼고)` : '');

/*
 * 한 호출의 표 줄. cost는 실제 청구(API 값, CLI는 "청구 없음"), equiv는 API였다면 값.
 * 표에 없는 모델이면 둘 다 "가격 모름"(warning이 있으면 note로)
 */
export function callRow(call) {
  const cli = String(call?.backend ?? '').toLowerCase() === 'cli';
  const unpriced = call?.apiEquivUsd === null || call?.apiEquivUsd === undefined;
  const cost = cli ? '청구 없음' : unpriced && (call?.costUsd === null || call?.costUsd === undefined) ? '가격 모름' : formatUsd(call?.costUsd);
  return {
    step: stepLabel(call?.step),
    backend: cli ? 'CLI' : 'API',
    model: String(call?.model ?? ''),
    failed: call?.status === 'FAILED',
    input: formatTokens(call?.inputTokens),
    output: formatTokens(call?.outputTokens),
    cache: formatTokens(num(call?.cacheWriteTokens) + num(call?.cacheReadTokens)),
    cost,
    equiv: unpriced ? '가격 모름' : formatUsd(call.apiEquivUsd),
    note: String(call?.warning ?? '').trim(),
  };
}

/*
 * 초안 보기의 "이 초안 비용". usage가 없으면(T-40bf 전 초안) null.
 *   tokens   입력·출력·캐시 쓰기·캐시 읽기 토큰 글
 *   apiUsd   API 실제 비용, equivUsd 전부 API였다면(가격 모름 호출은 뺀 값임을 붙인다)
 *   calls    "API n번 · CLI m번" (+ 실패 k번)
 *   cli      CLI 안내 한 줄 또는 null
 *   rows     단계별 표 줄(callRow)
 */
export function usageView(usage, fallbackTotal) {
  const total = usage?.total ?? fallbackTotal;
  if (!total || typeof total !== 'object') return null;
  const failed = num(total.failedCalls);
  return {
    tokens: `입력 ${formatTokens(total.inputTokens)} · 출력 ${formatTokens(total.outputTokens)} · 캐시 쓰기 ${formatTokens(total.cacheWriteTokens)} · 캐시 읽기 ${formatTokens(total.cacheReadTokens)}`,
    apiUsd: formatUsd(total.apiUsd) + unpricedSuffix(total),
    equivUsd: formatUsd(total.apiEquivUsd) + unpricedSuffix(total),
    calls: `API ${num(total.apiCalls)}번 · CLI ${num(total.cliCalls)}번${failed > 0 ? ` (실패 ${failed}번)` : ''}`,
    cli: cliNote(total),
    rows: (Array.isArray(usage?.calls) ? usage.calls : []).map(callRow),
  };
}

/*
 * 초안 목록·버전 목록의 합계 한 줄. usageTotal이 없으면 ''.
 * CLI가 있으면 "비용 $x · API였다면 $y · 토큰 n", 없으면 "비용 $x · 토큰 n"
 */
export function usageTotalLine(total) {
  if (!total || typeof total !== 'object') return '';
  const cost = `비용 ${formatUsd(total.apiUsd)}`;
  const equiv = num(total.cliCalls) > 0 ? ` · API였다면 ${formatUsd(total.apiEquivUsd)}` : '';
  const unpriced = num(total.unpricedCalls) > 0 ? ` · 가격 모름 ${num(total.unpricedCalls)}건` : '';
  return `${cost}${equiv}${unpriced} · 토큰 ${formatTokens(tokenSum(total))}`;
}
