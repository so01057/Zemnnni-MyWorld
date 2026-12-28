/**
 * @작성자 : zemnnni
 * @파일명 : MarketStrip
 * @작성일 : 2026-12-29
 * @설명 : 대시보드 맨 위의 지수·환율 한 줄. 넘치면 줄을 바꾼다. 읽지 못했거나 비었으면(토스 키 없음) 줄이 없다.
 *        머리말에 자리가 없는 폭에서는 장 마감 글(closed)도 여기에 보인다(index.css의 .market-closed-strip).
 */
import { useEffect, useState } from 'react';
import { indicatorRows } from './market.js';

export const INDICATORS_EVERY_MS = 60000;

export function MarketLine({ rows, closed }) {
  if (rows.length === 0 && !closed) return null;
  return (
    <ul className={rows.length > 0 ? 'market-strip' : 'market-strip market-strip-closed-only'} aria-label="시장">
      {closed && <li className="market-closed-strip">{closed}</li>}
      {rows.map((row) => (
        <li key={row.code}>
          <span className="market-name">{row.name}</span> <strong>{row.value}</strong>
          {row.change && <span style={{ color: row.color }}> {row.change}</span>}
        </li>
      ))}
    </ul>
  );
}

export default function MarketStrip({ investApi, closed, hidden }) {
  const [rows, setRows] = useState([]);

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    const read = () => investApi.listMarketIndicators({ signal })
      .then((list) => { if (!signal.aborted) setRows(indicatorRows(list)); })
      .catch(() => { if (!signal.aborted) setRows([]); });
    read();
    const timer = setInterval(() => { if (!document.hidden) read(); }, INDICATORS_EVERY_MS);
    return () => { controller.abort(); clearInterval(timer); };
  }, [investApi]);

  return hidden ? null : <MarketLine rows={rows} closed={closed} />;
}
