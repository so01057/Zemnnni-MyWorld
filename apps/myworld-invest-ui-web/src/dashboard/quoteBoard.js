/**
 * @작성자 : zemnnni
 * @파일명 : quoteBoard
 * @작성일 : 2026-12-28
 * @설명 : 마지막으로 받은 대시보드(기준)와 그보다 새 시세를 쥐고, 둘을 합친 대시보드를 화면에 넘긴다.
 *        시세는 초당 여러 번 와도 QUOTE_FLUSH_MS에 한 번만 넘긴다. 대시보드는 받는 대로 넘긴다.
 *
 *        어느 시세가 대시보드보다 새것인가: 서버는 증권사 수집을 15초에 한 번만 하고 그 사이 회차에는 같은 수집을
 *        다시 보낸다. 도착한 차례로만 보면 5초마다 최대 15초 전 값이 새 체결가를 덮어 값이 뒤로 간다. 그래서 대시보드가 와도
 *        그 종목의 서버 현재가가 시세를 받을 때와 같고(같은 수집) 받은 지 QUOTE_HOLD_MS가 안 됐으면 시세를 다시 얹는다.
 *        서버 현재가가 바뀌었거나 시세가 그보다 오래됐으면 새 수집이므로 서버 값이 기준이다.
 */
import { applyQuotes, quoteKey } from './quotes.js';

export const QUOTE_FLUSH_MS = 250;
/* 서버의 수집 주기(myworld-invest internal/dashboard의 CollectEvery)와 같다 */
export const QUOTE_HOLD_MS = 15000;

/* 그 종목을 가진 모든 줄의 서버 현재가. 계좌마다 다를 수 있어 이어 붙여 견준다. 가진 줄이 없으면 빈 글자다 */
const serverPriceOf = (dashboard, key) => (dashboard?.positions ?? [])
  .filter((p) => quoteKey(p) === key).map((p) => `${p.keyId}=${p.currentPrice}`).sort().join('|');

/*
 * onChange(dashboard)는 화면에 보일 대시보드가 바뀔 때마다 부른다.
 *   receiveDashboard(data) — 서버의 대시보드(스트림이든 REST든)
 *   receiveQuote(quote)    — { stockCode, currentPrice, currency }. 가진 종목이 아니면 버린다
 *   pause()                — 미뤄 둔 넘기기를 그만둔다(스트림을 닫을 때)
 */
export function createQuoteBoard(onChange, { setTimer = setTimeout, clearTimer = clearTimeout, now = Date.now } = {}) {
  let base = null;
  const quotes = new Map(); /* quoteKey → { price, at, server } */
  let timer = null;

  const pause = () => {
    if (timer !== null) clearTimer(timer);
    timer = null;
  };
  const show = () => {
    pause();
    onChange(applyQuotes(base, new Map([...quotes].map(([key, quote]) => [key, quote.price]))));
  };

  return {
    pause,
    receiveDashboard(data) {
      base = data;
      const at = now();
      quotes.forEach((quote, key) => {
        if (at - quote.at >= QUOTE_HOLD_MS || quote.server !== serverPriceOf(base, key)) quotes.delete(key);
      });
      show();
    },
    receiveQuote(quote) {
      const key = quoteKey(quote);
      const server = serverPriceOf(base, key);
      if (server === '') return;
      quotes.set(key, { price: quote.currentPrice, at: now(), server });
      timer ??= setTimer(show, QUOTE_FLUSH_MS);
    },
  };
}
