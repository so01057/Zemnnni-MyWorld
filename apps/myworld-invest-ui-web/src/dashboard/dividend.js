/**
 * @작성자 : zemnnni
 * @파일명 : dividend
 * @작성일 : 2026-12-27
 * @설명 : 받은 배당과 예상 연간 배당의 계산과 글. 화면 없이 돌 수 있는 함수만 둔다.
 *        받은 배당의 합은 서버가 낸다. 환율을 몰라 원화로 바꾸지 못한 합(null)은 0이 아니라 통화별 금액으로 적는다.
 */
import { NO_VALUE, comparePositions, hasValue, krwText, moneyText, nameOf } from './positionDisplay.js';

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
 * stocks는 배당을 주는 종목마다 한 줄이다. 같은 종목이 여러 계좌에 있으면 합치고, 한 계좌라도 셈하지 못했으면 annual이 null이다.
 * unknown은 주당 배당금을 모르는 줄이 있는 종목 수, knownZero는 배당금이 0으로 알려진 줄이 있는지, fxMissing은 환율이 없어 빠진 줄이 있는지다.
 */
export function expectedDividends(positions) {
  const held = positions ?? [];
  const pays = (p) => Number(p.dividendPerShare) > 0;
  const paying = held.filter(pays);
  const known = paying.filter((p) => hasValue(p.annualDividendKrw));
  const sumOf = (rows) => rows.reduce((sum, p) => sum + Number(p.annualDividendKrw), 0);
  const byStock = new Map();
  held.forEach((p) => {
    const key = `${p.currency}|${p.stockCode}`;
    byStock.set(key, [...(byStock.get(key) ?? []), p]);
  });
  const stocks = [...byStock].filter(([, rows]) => rows.some(pays)).map(([key, rows]) => ({
    key, name: nameOf(rows[0]), annual: rows.every((p) => hasValue(p.annualDividendKrw)) ? sumOf(rows) : null,
  }));
  return {
    annual: known.length > 0 ? sumOf(known) : null,
    stocks: stocks.sort((a, b) => comparePositions(a, b, 'annual', -1) || a.name.localeCompare(b.name, 'ko')),
    unknown: [...byStock.values()].filter((rows) => rows.some((p) => !hasValue(p.dividendPerShare))).length,
    knownZero: held.some((p) => hasValue(p.dividendPerShare) && !pays(p)),
    fxMissing: known.length < paying.length,
  };
}

/* 덜 모은 배당을 보일 때 합계 곁에 적는 글. 보일 것이 없으면(0건) noDividendText가 말하므로 비운다 */
export function collectNote({ collecting, collectFailed }, count) {
  if (count === 0) return '';
  if (collecting) return '새 배당을 모으는 중이에요. 저장된 것부터 보여 드려요.';
  return collectFailed ? '일부 계좌의 배당을 모으지 못했어요. 저장된 것만 보여 드려요.' : '';
}

/* 0건일 때의 글. 모으기에 실패했으면 없다고 하지 않는다. 다른 증권사에서 받은 것은 알 수 없어 범위를 밝힌다. when은 "2026년에 "처럼 앞에 붙는다 */
export function noDividendText({ collecting, collectFailed }, when = '') {
  if (collecting) return '받은 배당을 모으는 중이에요…';
  if (collectFailed) return '배당을 모으지 못해 받은 배당이 있는지 아직 알 수 없어요.';
  return `${when}토스증권 계좌에서 받은 배당이 없어요.`;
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

/* 한 종목에서 받은 배당 모두 */
export async function readStockDividends(investApi, stockCode, options) {
  let items = [];
  let cursor;
  let collecting = false;
  let collectFailed = false;
  for (let i = 0; i < STOCK_PAGES_MAX; i += 1) {
    const got = await investApi.listDividends({ stockCode, cursor }, options);
    items = [...items, ...(got?.dividends ?? [])];
    collecting ||= got?.collecting === true;
    collectFailed ||= got?.collectFailed === true;
    cursor = got?.nextCursor ?? undefined;
    if (got?.hasNext !== true || !cursor) return { items, collecting, collectFailed, partial: false };
  }
  return { items, collecting, collectFailed, partial: true };
}

/* 받은 배당의 정산 금액 합(취소된 것은 뺀다). 통화가 둘이면 나란히 적는다 */
export function receivedText(items) {
  const sums = new Map();
  items.filter((d) => !d.cancelled && hasValue(d.netAmount)).forEach((d) => {
    sums.set(d.currency, (sums.get(d.currency) ?? 0) + Number(d.netAmount));
  });
  return sums.size > 0 ? [...sums].map(([currency, sum]) => moneyText(sum, currency)).join(' + ') : NO_VALUE;
}
