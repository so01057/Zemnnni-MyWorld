/**
 * @작성자 : zemnnni
 * @파일명 : summary
 * @작성일 : 2026-12-28
 * @설명 : 대시보드 맨 위 요약 한 덩어리에 넣을 값을 정한다. 화면 없이 돌 수 있는 순수 함수만 둔다.
 *        몰컴 모드의 합계 글도 여기서 정한다. 받지 못한 값(null)은 0이 아니라 "-"다. 해외 종목이 환율이 없어 합계에서 빠졌으면(manualFxMissing)
 *        서버의 해외 합계가 0이나 일부 금액으로 와도 값이 없는 것으로 본다.
 */
import { hasValue, krwText, moneyText, percentText, signedMoneyText } from './positionDisplay.js';

const numberOrNull = (value) => (hasValue(value) ? Number(value) : null);

/* 1달러의 원화 값. 환율은 0일 수 없으므로 0 이하도 받지 못한 것이다 */
export function rateText(usdKrwRate) {
  const rate = numberOrNull(usdKrwRate);
  return rate !== null && rate > 0 ? `${rate.toLocaleString('ko-KR', { maximumFractionDigits: 2 })}원` : krwText(null);
}

/* 해외 합계 "원화($달러)". 원화가 없으면 달러가 와도 "-"다(합계에 들지 않은 금액이다) */
function foreignText(dashboard) {
  if (dashboard?.manualFxMissing === true || !hasValue(dashboard?.foreignEvaluationKrw)) return krwText(null);
  const won = krwText(dashboard.foreignEvaluationKrw);
  return hasValue(dashboard.foreignEvaluationUsd) ? `${won}(${moneyText(dashboard.foreignEvaluationUsd, 'USD')})` : won;
}

/*
 * total·profit·profitRate는 숫자 또는 null(화면이 숫자를 움직여 보이므로 글자로 바꾸지 않는다),
 * parts는 아래 작은 한 줄의 { key, label, text }다.
 */
export function dashboardSummary(dashboard) {
  return {
    total: numberOrNull(dashboard?.totalEvaluation),
    profit: numberOrNull(dashboard?.totalProfit),
    profitRate: numberOrNull(dashboard?.totalProfitRate),
    parts: [
      { key: 'domestic', label: '국내', text: krwText(dashboard?.domesticEvaluationKrw) },
      { key: 'foreign', label: '해외', text: foreignText(dashboard) },
      { key: 'rate', label: '환율', text: rateText(dashboard?.usdKrwRate) },
    ],
  };
}

export const STEALTH_FX_NOTE = '※ 해외분 제외';

/* 몰컴 모드 상태 바의 글. 해외분이 빠졌다는 말은 대시보드의 환율 안내와 같은 조건(manualFxMissing)에서 보인다 */
export function stealthTotals(dashboard) {
  return {
    total: krwText(dashboard?.totalEvaluation),
    profit: signedMoneyText(dashboard?.totalProfit, 'KRW'),
    rate: percentText(dashboard?.totalProfitRate),
    note: dashboard?.manualFxMissing === true ? STEALTH_FX_NOTE : '',
  };
}
