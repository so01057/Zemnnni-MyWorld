/**
 * @작성자 : zemnnni
 * @파일명 : moveDividends
 * @작성일 : 2026-12-29
 * @설명 : 없어진 "배당 계획" 탭이 이 브라우저에 남긴 값(investDividend:<사용자 id>)을 서버로 한 번 옮긴다.
 *        직접 입력 종목의 값만 주당 배당금(한 해)으로 옮긴다. 토스 종목은 서버가 주당 배당금을 스스로 알아 옮길 곳이 없다.
 *        옛 값은 옮긴 뒤에도 지우지 않는다. 대신 끝까지 돌았으면 investDividendMoved:<사용자 id>에 적고 다시 옮기지 않는다:
 *        이 표시가 없으면 사용자가 나중에 비운 배당금이 다음에 열 때 옛 값으로 되살아난다.
 *        사용자를 나누기 전의 옛 키(investDividend)는 누구의 것인지 모르므로 읽지도 지우지도 않는다.
 */
import { localStorageOrNull, readStored, readStoredJson, writeStored } from '../safeStorage.js';
import { hasValue } from '../dashboard/positionDisplay.js';
import { PRICE_SCALE_MAX, normalizeDividend } from './manualHolding.js';

export const DIVIDEND_KEY = 'investDividend';
export const DIVIDEND_MOVED_KEY = 'investDividendMoved';

const PAID_A_YEAR = { ANNUAL: 1, SEMI: 2, QUARTERLY: 4, MONTHLY: 12 };
/* 다시 보내도 같은 답인 것: 거절된 값, 없는 줄, 그사이 종목이 바뀐 줄. 그 줄만 건너뛴다 */
const SETTLED_STATUSES = [400, 404, 409];

/* 한 번에 받는 배당금과 지급 주기를 한 해의 주당 배당금 글자열로. 적지 않았거나 서버가 받지 않는 값(1조 이상)이면 null */
export function yearlyPerShare(entry) {
  const yearly = Number(entry?.dps) * (PAID_A_YEAR[entry?.frequency] ?? PAID_A_YEAR.QUARTERLY);
  return yearly > 0 && Number.isFinite(yearly) ? normalizeDividend(yearly.toFixed(PRICE_SCALE_MAX)) : null;
}

/*
 * 서버에 적은 줄 수를 돌려준다. 배당금 칸 하나만, 서버에 값이 없을 때만 쓰게 보내므로(dividendOnlyIfEmpty) 그사이 사람이
 * 고친 칸을 덮지 않고 다시 보내도 안전하다. 망 끊김, 429, 5xx, 로그인 만료면 오류를 던지고 표시를 적지 않아 다음에 다시 한다
 */
export async function moveDividends({ valuesKey, movedKey }, investApi, { signal, storage = localStorageOrNull() } = {}) {
  if (!valuesKey || readStored(valuesKey, storage) === null || readStored(movedKey, storage) !== null) return 0;
  const stored = readStoredJson(valuesKey, {}, storage);
  const manual = Object.keys(stored).filter((row) => row.includes('_MANUAL:') && yearlyPerShare(stored[row]) !== null);
  let moved = 0;
  if (manual.length > 0) {
    for (const row of await investApi.listManualHoldings()) {
      signal?.throwIfAborted();
      const key = `${row.stockCode}_MANUAL:${row.accountLabel}`;
      if (!manual.includes(key) || hasValue(row.dividendPerShare)) continue;
      const body = { expectedStockCode: row.stockCode, dividendPerShare: yearlyPerShare(stored[key]), dividendOnlyIfEmpty: true };
      try {
        await investApi.patchManualHolding(row.id, body, { signal });
        moved += 1;
      } catch (err) {
        if (!SETTLED_STATUSES.includes(err?.status)) throw err;
      }
    }
  }
  signal?.throwIfAborted();
  writeStored(movedKey, 'Y', storage);
  return moved;
}
