/**
 * @작성자 : zemnnni
 * @파일명 : quoteBoard
 * @작성일 : 2026-12-28
 * @설명 : 마지막으로 받은 대시보드(기준)와 시세를 쥐고, 둘을 합친 대시보드를 화면에 넘긴다.
 *        시세는 초당 여러 번 와도 QUOTE_FLUSH_MS에 한 번만 넘긴다. 대시보드는 받는 대로 넘긴다.
 *
 *        같은 종목(코드와 통화)은 화면이 아는 값 가운데 시각이 가장 늦은 하나를 모든 줄에 보인다. 견주는 시각은 시세의 receivedAt과
 *        줄마다의 priceReadAt이고 둘 다 서버 시계다. 도착한 차례는 보지 않는다: 서버는 현재가를 읽은 뒤 거래내역까지 받고 보내므로
 *        그 사이의 체결이 대시보드보다 새것이고, 같은 수집을 15초 동안 다시 보내기도 한다.
 *        시각이 없는 옛 서버의 값이면 HOLD 규칙으로 돌아간다: 서버 현재가가 시세를 받을 때와 같고 받은 지 QUOTE_HOLD_MS가 안 된 시세만 남긴다.
 *
 *        종목의 순서는 새 수집을 받았을 때만 다시 정한다. 시세나 같은 수집이 다시 온 것으로는 값만 바뀐다.
 */
import { hasValue, inRank, rankOf } from './positionDisplay.js';
import { applyPrices, quoteKey, readOf } from './quotes.js';
import { heldMarketOpen } from './streamStatus.js';

export const QUOTE_FLUSH_MS = 250;
/* 서버의 수집 주기(myworld-invest internal/dashboard의 CollectEvery)와 같다. 시각이 없는 값에만 쓴다 */
export const QUOTE_HOLD_MS = 15000;

const positionsOf = (dashboard) => (Array.isArray(dashboard?.positions) ? dashboard.positions : []);

/* 그 종목을 가진 모든 줄의 서버 현재가. 계좌마다 다를 수 있어 이어 붙여 견준다. 가진 줄이 없으면 빈 글자다 */
const serverPriceOf = (dashboard, key) => positionsOf(dashboard)
  .filter((p) => quoteKey(p) === key).map((p) => `${p.keyId}=${p.currentPrice}`).sort().join('|');

/* 종목마다 서버가 가장 늦게 읽은 현재가(quoteKey → { price, at }) */
function newestReads(positions) {
  const newest = new Map();
  positions.forEach((p) => {
    const read = readOf(p);
    if (read && !(newest.get(quoteKey(p))?.at >= read.at)) newest.set(quoteKey(p), read);
  });
  return newest;
}

/* 서버처럼 원화 평가금액이 큰 순서. 도넛이 앞에서부터 다섯을 고른다 */
const krwOf = (p) => (hasValue(p.evaluationAmountKrw) ? Number(p.evaluationAmountKrw) : 0);
const largestFirst = (positions) => [...positions].sort((a, b) => krwOf(b) - krwOf(a));

/*
 * onChange(dashboard)는 화면에 보일 대시보드가 바뀔 때마다 부른다. 서버 응답에 없는 칸 셋을 더한다.
 *   round      — 종목의 순서를 다시 정할 때마다 는다
 *   quoted     — 시세를 얹은 줄이 있는가
 *   quotesLive — "실시간"을 보일 때인가: 마지막 대시보드의 realtime이 true이고, 가진 종목의 시장이 하나라도 열려 있고, 이번 연결에서 시세를 받았다
 *
 *   receiveDashboard(data) — 서버의 대시보드(스트림이든 REST든)
 *   receiveQuote(quote)    — { stockCode, currentPrice, currency, receivedAt }. 가진 종목이 아니면 버린다
 *   reconnecting()         — 스트림이 새로 붙는다. 받은 시세 값은 두고 "실시간"만 거둔다
 *   pause()                — 미뤄 둔 넘기기를 그만둔다(스트림을 닫을 때)
 */
export function createQuoteBoard(onChange, { setTimer = setTimeout, clearTimer = clearTimeout, now = Date.now } = {}) {
  let base = null;
  let current = new Map(); /* 마지막 대시보드의 newestReads */
  const reads = new Map(); /* 지금까지 받은 대시보드의 newestReads. 다시 읽기(REST) 뒤에 스트림이 그보다 옛 수집을 다시 보내도 물러나지 않는다 */
  const quotes = new Map(); /* quoteKey → { price, receivedAt, at, server }. at과 server는 HOLD 규칙만 쓴다 */
  let gotQuote = false;
  let collection = null;
  let round = 0;
  let rank = new Map();
  let timer = null;

  const pause = () => {
    if (timer !== null) clearTimer(timer);
    timer = null;
  };

  /* 그 종목에 보일 시세. 서버가 읽은 값이 더 늦으면 undefined다. 시각이 같으면 시세다 */
  const quoteFor = (key) => {
    const quote = quotes.get(key);
    const older = quote && quote.receivedAt !== null && reads.get(key)?.at > quote.receivedAt;
    return older ? undefined : quote;
  };
  /* 이 줄에 얹을 현재가. 이 줄의 서버 값이 가장 늦은 것이면(시각이 같은 줄이 여럿이면 저마다) undefined다 */
  const priceFor = (position) => {
    const key = quoteKey(position);
    const quote = quoteFor(key);
    if (quote) return quote.price;
    /* 모든 줄에 현재가가 없고 시세도 받은 적이 없으면 서버가 말한 대로 없는 값이다 */
    if (!current.has(key) && !quotes.has(key)) return undefined;
    const read = reads.get(key);
    return !read || readOf(position)?.at === read.at ? undefined : read.price;
  };

  const show = () => {
    pause();
    if (!base) {
      onChange(base);
      return;
    }
    const priced = applyPrices(base, priceFor);
    const received = JSON.stringify(positionsOf(base));
    if (received !== collection) {
      collection = received;
      round += 1;
      rank = rankOf(largestFirst(positionsOf(priced)));
    }
    onChange({
      ...priced,
      positions: inRank(positionsOf(priced), rank),
      round,
      quoted: positionsOf(base).some((p) => quoteFor(quoteKey(p)) !== undefined),
      quotesLive: gotQuote && base.realtime === true && heldMarketOpen(base),
    });
  };

  return {
    pause,
    receiveDashboard(data) {
      base = data;
      if (base?.realtime !== true) gotQuote = false;
      const held = positionsOf(base);
      current = newestReads(held);
      current.forEach((read, key) => { if (!(reads.get(key)?.at > read.at)) reads.set(key, read); });

      /* 현재가는 있는데 어느 줄에도 시각이 없는 종목(옛 서버) */
      const untimed = new Set(held.filter((p) => hasValue(p.currentPrice) && Number(p.currentPrice) > 0).map(quoteKey).filter((key) => !current.has(key)));
      untimed.forEach((key) => reads.delete(key));
      const at = now();
      quotes.forEach((quote, key) => {
        if (quote.receivedAt !== null && !untimed.has(key)) return;
        if (at - quote.at >= QUOTE_HOLD_MS || quote.server !== serverPriceOf(base, key)) quotes.delete(key);
      });
      show();
    },
    receiveQuote(quote) {
      const key = quoteKey(quote);
      const server = serverPriceOf(base, key);
      if (server === '') return;
      gotQuote = true;
      const receivedAt = quote.receivedAt ?? null;
      /* 다시 붙은 직후처럼 쥐고 있던 것보다 옛 시세가 올 수 있다 */
      const older = receivedAt !== null && quotes.get(key)?.receivedAt > receivedAt;
      if (!older) quotes.set(key, { price: quote.currentPrice, receivedAt, at: now(), server });
      timer ??= setTimer(show, QUOTE_FLUSH_MS);
    },
    reconnecting() {
      if (!gotQuote) return;
      gotQuote = false;
      show();
    },
  };
}
