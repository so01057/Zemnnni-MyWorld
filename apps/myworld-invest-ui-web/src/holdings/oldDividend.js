/**
 * @작성자 : zemnnni
 * @파일명 : oldDividend
 * @작성일 : 2026-12-29
 * @설명 : 없어진 "배당 계획" 탭이 이 브라우저에 남긴 배당금(investDividend:<사용자 id>)을 직접 입력 창의 안내로만 보인다.
 *        옛 값은 한 번에 받는 배당금과 지급 주기이고 새 칸은 한 해의 합이라, 한 해로 셈해 적는다.
 *        서버로 보내거나 칸에 채우지 않고, 옛 값을 고치거나 지우지도 않는다. 다시 적을지는 사람이 정한다.
 *        사용자를 나누기 전의 옛 키(investDividend)는 누구의 것인지 모르므로 읽지 않는다.
 */
import { localStorageOrNull, readStoredJson } from '../safeStorage.js';
import { hasValue } from '../dashboard/positionDisplay.js';
import { PRICE_SCALE_MAX, dividendText, normalizeDividend } from './manualHolding.js';

export const DIVIDEND_KEY = 'investDividend';

const PAID_A_YEAR = { ANNUAL: 1, SEMI: 2, QUARTERLY: 4, MONTHLY: 12 };

/* 한 번에 받는 배당금과 지급 주기를 한 해의 주당 배당금 글자열로. 적지 않았거나 새 칸이 받지 않는 값(1조 이상)이면 null */
export function yearlyPerShare(entry) {
  const yearly = Number(entry?.dps) * (PAID_A_YEAR[entry?.frequency] ?? PAID_A_YEAR.QUARTERLY);
  if (!(yearly > 0) || !Number.isFinite(yearly)) return null;
  const value = normalizeDividend(yearly.toFixed(PRICE_SCALE_MAX));
  return value === '0' ? null : value;
}

/* 고치기 창을 연 줄(row, 서버가 준 그대로)의 옛 배당금 안내. 배당금을 이미 적은 줄(0도 적은 값이다)과 옛 값이 없는 줄은 빈 글자 */
export function oldDividendNote(userKey, row, storage = localStorageOrNull()) {
  if (!userKey || !row || hasValue(row.dividendPerShare)) return '';
  const yearly = yearlyPerShare(readStoredJson(userKey, {}, storage)[`${row.stockCode}_MANUAL:${row.accountLabel}`]);
  if (yearly === null) return '';
  return `예전에 이 브라우저에 적은 배당금은 한 해 ${dividendText(yearly, row.currency)}. 필요하면 다시 적어 주세요.`;
}
