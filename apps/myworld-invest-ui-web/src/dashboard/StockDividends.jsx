/**
 * @작성자 : zemnnni
 * @파일명 : StockDividends
 * @작성일 : 2026-12-29
 * @설명 : 종목 상세의 "배당". 주당 배당금과 배당수익률, 내가 이 종목에서 받은 배당의 합계와 최근 몇 건을 보인다.
 */
import { useEffect, useState } from 'react';
import { collectNote, noDividendText, readStockDividends, receivedText } from './dividend.js';
import { NO_VALUE, hasValue, moneyText } from './positionDisplay.js';
import { COLLECTING_RETRY_MS } from './useDividendSummary.js';

const RECENT = 5;

/* received는 읽기 전에 null, 읽지 못했으면 'failed'다 */
export function ReceivedOfStock({ received }) {
  if (received === null) return <p className="dividend-note">받은 배당을 불러오는 중이에요…</p>;
  if (received === 'failed') return <p className="dividend-note">받은 배당을 불러오지 못했어요.</p>;
  const { items, partial } = received;
  if (items.length === 0) return <p className="dividend-note">{noDividendText(received)}</p>;
  const note = collectNote(received, items.length);
  return (
    <>
      <p className="stock-dividend-total">{partial ? `최근 ${items.length}건 합계` : '합계'} (세후) <strong>{receivedText(items)}</strong></p>
      {note && <p className="dividend-note">{note}</p>}
      <ul className="stock-dividend-list" aria-label="최근 받은 배당">
        {items.slice(0, RECENT).map((d) => (
          <li key={d.id}>
            <span>{d.payDate}{d.cancelled && ' (취소)'}</span>
            <span>{moneyText(d.netAmount, d.currency)}</span>
          </li>
        ))}
      </ul>
    </>
  );
}

/* perShare는 주당 배당금(한 해), yieldRate는 배당수익률(%)이다. 모르면 null */
export default function StockDividends({ investApi, stockCode, currency, perShare, yieldRate }) {
  const [received, setReceived] = useState(null);

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    let timer = null;
    /* 서버가 모으는 중이면 잠시 뒤 한 번 더 읽는다. 그 읽기가 실패하면 앞의 답을 둔다 */
    const read = (again) => readStockDividends(investApi, stockCode, { signal })
      .then((got) => {
        if (signal.aborted) return;
        setReceived(got);
        if (got.collecting && !again) timer = setTimeout(() => read(true), COLLECTING_RETRY_MS);
      })
      .catch(() => { if (!signal.aborted && !again) setReceived('failed'); });
    setReceived(null);
    read(false);
    return () => { controller.abort(); clearTimeout(timer); };
  }, [investApi, stockCode]);

  return (
    <div className="card">
      <div className="card-title">배당</div>
      <div className="stock-pos-grid">
        <div className="stock-pos-item"><span className="stock-pos-label">주당 배당금 (한 해)</span><span className="stock-pos-value">{moneyText(perShare, currency)}</span></div>
        <div className="stock-pos-item"><span className="stock-pos-label">배당수익률</span><span className="stock-pos-value">{hasValue(yieldRate) ? `${Number(yieldRate).toFixed(2)}%` : NO_VALUE}</span></div>
      </div>
      <div className="stock-dividend-received">
        <h3 className="stock-pos-label">내가 받은 배당</h3>
        <ReceivedOfStock received={received} />
      </div>
    </div>
  );
}
