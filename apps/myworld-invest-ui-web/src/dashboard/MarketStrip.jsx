/**
 * @작성자 : zemnnni
 * @파일명 : MarketStrip
 * @작성일 : 2026-12-29
 * @설명 : 대시보드 맨 위의 지수·환율 한 줄. 넘치면 줄을 바꾼다. 토스 계좌가 있으면 답이 오기 전에도, 읽지 못한 동안에도 같은
 *        높이의 자리를 잡아 둬 아래 본문이 움직이지 않는다. 토스 계좌가 없으면 지수도 오지 않으므로 자리를 잡지 않는다.
 *        머리말에 자리가 없는 폭에서는 장 마감 글(closed)도 여기에 보인다(index.css의 .market-closed-strip).
 */
import { useEffect, useState } from 'react';
import { withTimeLimit } from '../common/timeLimit.js';
import { INDICATOR_PLACES, indicatorRows } from './market.js';

export const INDICATORS_EVERY_MS = 60000;
/* 마지막으로 읽은 값을 이만큼까지 둔다. 잇달아 두 번 못 읽은 것까지는 앞의 값이 남고, 세 번째에 내린다 */
export const INDICATORS_KEEP_MS = 150000;
const FAILED_TEXT = '지수를 불러오지 못했어요';

function Line({ rows, closed, children, ...rest }) {
  return (
    <ul {...rest}>
      {closed && <li className="market-closed-strip">{closed}</li>}
      {rows.map((row) => (
        <li key={row.code}>
          <span className="market-name">{row.name}</span> <strong>{row.value}</strong>
          {row.change && <span style={{ color: row.color }}> {row.change}</span>}
        </li>
      ))}
      {children}
    </ul>
  );
}

/* reserved면 자리만 차지하는 보이지 않는 줄을 겹쳐 두어 높이가 값에 따라 바뀌지 않는다 */
export function MarketLine({ rows, closed, reserved = false, failed = false }) {
  if (rows.length === 0 && !closed && !reserved) return null;
  const alone = rows.length === 0 && !reserved;
  return (
    <div className={alone ? 'market-strip-box market-strip-closed-only' : 'market-strip-box'}>
      {reserved && <Line rows={INDICATOR_PLACES} closed={closed} className="market-strip market-strip-place" aria-hidden="true" />}
      {(rows.length > 0 || closed || failed) && (
        <Line rows={rows} closed={closed} className="market-strip" aria-label="시장">
          {failed && rows.length === 0 && <li className="market-name">{FAILED_TEXT}</li>}
        </Line>
      )}
    </div>
  );
}

export default function MarketStrip({ investApi, closed, hidden, reserved }) {
  const [rows, setRows] = useState([]);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    let readAt = -Infinity;
    /* 빈 답은 읽지 못한 것과 같다(토스 계좌가 없으면 자리도 없어 아무것도 보이지 않는다) */
    const read = async () => {
      const list = await withTimeLimit((limited) => investApi.listMarketIndicators({ signal: limited }), signal).catch(() => []);
      if (signal.aborted) return;
      const got = indicatorRows(list);
      if (got.length > 0) readAt = Date.now();
      else if (Date.now() - readAt < INDICATORS_KEEP_MS) return;
      setRows(got);
      setFailed(got.length === 0);
    };
    read();
    const timer = setInterval(() => { if (!document.hidden) read(); }, INDICATORS_EVERY_MS);
    return () => { controller.abort(); clearInterval(timer); };
  }, [investApi]);

  return hidden ? null : <MarketLine rows={rows} closed={closed} reserved={reserved} failed={failed && reserved} />;
}
