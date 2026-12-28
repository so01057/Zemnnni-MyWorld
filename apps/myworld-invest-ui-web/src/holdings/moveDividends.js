/**
 * @작성자 : zemnnni
 * @파일명 : moveDividends
 * @작성일 : 2026-12-29
 * @설명 : 없어진 "배당 계획" 탭이 이 브라우저에 남긴 값(investDividend:<사용자 id>)을 한 번 옮기고 지운다.
 *        직접 입력 종목의 값은 서버의 주당 배당금(한 해)으로 옮긴다. 토스 종목은 서버가 주당 배당금을 스스로 알아 옮길 곳이 없다.
 *        사용자를 나누기 전의 옛 키(investDividend)는 누구의 것인지 모르므로 읽지도 지우지도 않는다.
 */
import { localStorageOrNull, readStored, readStoredJson } from '../safeStorage.js';
import { hasValue } from '../dashboard/positionDisplay.js';
import { PRICE_SCALE_MAX, holdingFormOf, validateHolding } from './manualHolding.js';

export const DIVIDEND_KEY = 'investDividend';

const PAID_A_YEAR = { ANNUAL: 1, SEMI: 2, QUARTERLY: 4, MONTHLY: 12 };

/* 한 번에 받는 배당금과 지급 주기를 한 해의 주당 배당금 글자열로. 적지 않은 줄이면 null */
export function yearlyPerShare(entry) {
  const yearly = Number(entry?.dps) * (PAID_A_YEAR[entry?.frequency] ?? PAID_A_YEAR.QUARTERLY);
  return yearly > 0 && Number.isFinite(yearly) ? yearly.toFixed(PRICE_SCALE_MAX).replace(/\.?0+$/, '') : null;
}

/*
 * 옮긴 종목 수를 돌려준다. 서버에 이미 적힌 주당 배당금은 덮지 않는다. 읽기나 쓰기가 실패하면 오류를 던지고
 * 브라우저의 값은 남으므로, 다음에 열 때 남은 것부터 다시 한다.
 */
export async function moveDividends(userKey, investApi, storage = localStorageOrNull()) {
  if (!userKey || readStored(userKey, storage) === null) return 0;
  const stored = readStoredJson(userKey, {}, storage);
  const manual = Object.keys(stored).filter((row) => row.includes('_MANUAL:') && yearlyPerShare(stored[row]) !== null);
  let moved = 0;
  if (manual.length > 0) {
    for (const row of await investApi.listManualHoldings()) {
      const key = `${row.stockCode}_MANUAL:${row.accountLabel}`;
      if (!manual.includes(key) || hasValue(row.dividendPerShare)) continue;
      const { body } = validateHolding({ ...holdingFormOf(row), dividendPerShare: yearlyPerShare(stored[key]) });
      if (!body) continue;
      await investApi.updateManualHolding(row.id, body);
      moved += 1;
    }
  }
  try {
    storage?.removeItem(userKey);
  } catch { /* 못 지우면 다음에 다시 한다. 이미 옮긴 값은 서버에 있어 덮지 않는다 */ }
  return moved;
}
