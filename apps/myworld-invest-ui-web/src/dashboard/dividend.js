/**
 * @작성자 : zemnnni
 * @파일명 : dividend
 * @작성일 : 2026-12-27
 * @설명 : 받은 배당과 예상 연간 배당의 계산과 글. 화면 없이 돌 수 있는 함수만 둔다.
 *        받은 배당의 합은 서버가 낸다. 환율을 몰라 원화로 바꾸지 못한 합(null)은 0이 아니라 통화별 금액으로 적는다.
 */
import { NO_VALUE, hasValue, krwText, moneyText } from './positionDisplay.js';

const KST_OFFSET_MS = 9 * 60 * 60 * 1000;
const YEARS_SHOWN = 10;

/* 고를 수 있는 연도. 올해(한국 시각)부터 거꾸로 */
export function dividendYears(now) {
  const year = new Date(now + KST_OFFSET_MS).getUTCFullYear();
  return Array.from({ length: YEARS_SHOWN }, (_, i) => year - i);
}

/* 서버의 합 하나(total, 월, 종목)에서 field(net·gross·tax)의 글. 원화 합을 모르면 통화별로 적는다 */
export function sumText(sum, field = 'net') {
  if (hasValue(sum?.[`${field}Krw`])) return krwText(sum[`${field}Krw`]);
  const parts = (sum?.currencies ?? []).map((c) => moneyText(c[`${field}Amount`], c.currency));
  return parts.length > 0 ? parts.join(' + ') : NO_VALUE;
}

export const receivedCount = (sum) => (sum?.currencies ?? []).reduce((count, c) => count + c.count, 0);

/* 월별 막대. pct는 가장 많이 받은 달을 100으로 본 길이다. 원화 합을 모르는 달은 막대 없이 글만 둔다 */
export function monthBars(months) {
  const list = months ?? [];
  const max = Math.max(0, ...list.map((m) => Number(m.netKrw ?? 0)));
  return list.map((m) => ({
    month: m.month,
    pct: max > 0 ? Math.max(0, (Number(m.netKrw ?? 0) / max) * 100) : 0,
    text: receivedCount(m) > 0 ? sumText(m) : '',
  }));
}

/*
 * 보유 종목의 예상 연간 배당. 주당 배당금이 있는 줄만 더한다. annual은 원화로 아는 것의 합이고 하나도 없으면 null이다.
 * unknown은 주당 배당금을 모르는 줄, fxMissing은 환율이 없어 빠진 줄이 있다는 뜻이다.
 */
export function expectedDividends(positions) {
  const held = positions ?? [];
  const paying = held.filter((p) => Number(p.dividendPerShare) > 0);
  const known = paying.filter((p) => hasValue(p.annualDividendKrw));
  return {
    annual: known.length > 0 ? known.reduce((sum, p) => sum + Number(p.annualDividendKrw), 0) : null,
    count: paying.length,
    unknown: held.filter((p) => !hasValue(p.dividendPerShare)).length,
    fxMissing: known.length < paying.length,
  };
}

/*
 * 종목 상세의 주당 배당금과 배당수익률(%). 보유 줄의 값(직접 입력에 적은 것이 먼저다)이 공개된 값(detail)보다 앞선다.
 * 둘이 다르면 공개된 수익률은 다른 배당금의 것이므로 보유 줄의 현재가로 다시 낸다
 */
export function stockDividendInfo(holding, detail) {
  const mine = holding?.dividendPerShare ?? null;
  const known = detail?.dividendPerShare ?? null;
  if (mine === null || Number(mine) === Number(known ?? NaN)) return { perShare: mine ?? known, yieldRate: detail?.dividendYield ?? null };
  const price = Number(holding.currentPrice ?? 0);
  return { perShare: mine, yieldRate: price > 0 ? (Number(mine) / price) * 100 : null };
}

/* 한 종목의 배당을 끝까지 읽을 때의 상한(한 쪽 50건). 넘으면 합계가 전부가 아니라고 적는다 */
export const STOCK_PAGES_MAX = 10;

/* 한 종목에서 받은 배당 모두. collecting은 첫 쪽만 말해 준다 */
export async function readStockDividends(investApi, stockCode, options) {
  let items = [];
  let cursor;
  let collecting = false;
  for (let i = 0; i < STOCK_PAGES_MAX; i += 1) {
    const got = await investApi.listDividends({ stockCode, cursor }, options);
    items = [...items, ...(got?.dividends ?? [])];
    collecting ||= got?.collecting === true;
    cursor = got?.nextCursor ?? undefined;
    if (got?.hasNext !== true || !cursor) return { items, collecting, partial: false };
  }
  return { items, collecting, partial: true };
}

/* 받은 배당의 정산 금액 합(취소된 것은 뺀다). 통화가 둘이면 나란히 적는다 */
export function receivedText(items) {
  const sums = new Map();
  items.filter((d) => !d.cancelled && hasValue(d.netAmount)).forEach((d) => {
    sums.set(d.currency, (sums.get(d.currency) ?? 0) + Number(d.netAmount));
  });
  return sums.size > 0 ? [...sums].map(([currency, sum]) => moneyText(sum, currency)).join(' + ') : NO_VALUE;
}
