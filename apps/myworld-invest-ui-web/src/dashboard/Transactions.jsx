/**
 * @작성자 : zemnnni
 * @파일명 : Transactions
 * @작성일 : 2026-12-29
 * @설명 : 거래내역 탭. 유형 칩으로 거르고 "더 보기"로 이어 읽는다(GET /transactions, 한 쪽 50건).
 *        읽지 못한 계좌가 있으면 표 위에 알리고 처음부터 다시 읽을 수 있게 한다.
 *        무엇을 어떻게 적을지와 이어 읽기는 transactions.js가 정한다.
 */
import { useEffect, useRef, useState } from 'react';
import { TableWrap, errorMessage } from '@myworld/ui-common';
import BrokerBadge from './BrokerBadge.jsx';
import MarketBadge from './MarketBadge.jsx';
import FailedBrokersNotice from './FailedBrokersNotice.jsx';
import { focusAfterRemoval, focusWhenShown, usePendingFocus } from '../common/focusAfter.js';
import { PENDING_LABEL } from './positionDisplay.js';
import { NO_PAGES, TRANSACTION_FILTERS, emptyText, missingText, readTransactions, transactionRow } from './transactions.js';

/* 쥐고 있던 cursor를 서버가 더는 읽지 못한다. 처음부터 다시 읽는다 */
const CURSOR_EXPIRED = 'INV021';

export function TransactionTable({ rows }) {
  return (
    <TableWrap label="거래내역 표" stickyFirst={false}>
      <table className="data-table">
        <thead>
          <tr>{['날짜', '구분', '종목', '수량', '단가', '금액', '증권사'].map((name) => <th key={name} scope="col">{name}</th>)}</tr>
        </thead>
        <tbody>
          {/* 내용이 모두 같은 두 줄이 올 수 있다. 줄은 뒤에만 붙으므로 차례를 key로 쓴다 */}
          {rows.map((t, i) => {
            const row = transactionRow(t);
            return (
              <tr key={i}>
                <td>{row.date}{row.time && <span className="tx-time"> {row.time}</span>}</td>
                <td>
                  <span className="trade-cell">
                    <span className={`trade-badge ${row.tone}`}>{row.label}</span>
                    {row.cancelled && <span className="trade-pending">취소</span>}
                    {row.pending && <span className="trade-pending">{PENDING_LABEL}</span>}
                  </span>
                </td>
                <td>{row.name && <span className="tx-stock"><MarketBadge currency={t.currency} />{row.name}</span>}</td>
                <td className="tx-number">{row.quantity}</td>
                <td className="tx-number">{row.price}</td>
                <td className="tx-number">{row.amount}{row.net && <div className="cell-sub">정산 {row.net}</div>}</td>
                <td>
                  <div className="broker-cell">
                    <BrokerBadge brokerCode={t.brokerCode} small />
                    <span className="broker-cell-name">{t.accountNickname}</span>
                  </div>
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </TableWrap>
  );
}

/*
 * 유형 하나의 목록. 유형을 바꾸면 key가 바뀌어 처음부터 다시 시작한다. 알림 칸은 그 바깥에 늘 있어야 하므로 글만 onSay로 넘긴다.
 * chipRef는 고른 유형 칩이다. 누른 "다시 시도"가 알림과 함께 사라지면 포커스를 여기로 옮긴다
 */
export function TransactionPages({ investApi, types, chipRef, onSay }) {
  const [pages, setPages] = useState(NO_PAGES);
  /* 읽는 중인 것: 'first' | 'more'(아래 버튼) | 'again'(빠진 계좌의 다시 시도) | null */
  const [loading, setLoading] = useState('first');
  /* { text, from, by }. from은 다시 시도할 때 읽을 자리다 */
  const [error, setError] = useState(null);
  const reading = useRef(null);
  const endRef = useRef(null);
  const againRef = useRef(null);
  const setPendingFocus = usePendingFocus();

  /* 있던 줄, 오류 글, 버튼은 답이 올 때까지 그대로 두어 포커스를 잃지 않게 한다 */
  const load = async (from, by, signal) => {
    setLoading(by);
    onSay('');
    try {
      const next = await readTransactions(investApi, types, from, { signal });
      if (signal.aborted) return;
      const missing = next.failed.length > 0 ? `. ${missingText(next.failed)}` : '';
      setPages(next);
      setError(null);
      if (from !== NO_PAGES) onSay(`${next.rows.length - from.rows.length}건을 더 불러왔어요`);
      else onSay(`${by === 'first' ? '' : '처음부터 다시 읽어 '}거래 ${next.rows.length}건을 불러왔어요${missing}`);
      if (by === 'again' && !missing) setPendingFocus(focusAfterRemoval(() => againRef.current, () => chipRef?.current));
      /* 다 읽으면 누른 버튼이 사라진다 */
      if (by === 'more' && !next.hasNext) setPendingFocus(focusWhenShown(() => endRef.current));
      setLoading(null);
    } catch (err) {
      if (signal.aborted) return;
      if (err?.code === CURSOR_EXPIRED && from !== NO_PAGES) {
        await load(NO_PAGES, by, signal);
        return;
      }
      setError({ text: errorMessage(err, '거래내역을 불러오지 못했어요.'), from, by });
      setLoading(null);
    }
  };

  useEffect(() => {
    const controller = new AbortController();
    reading.current = controller.signal;
    load(NO_PAGES, 'first', controller.signal);
    return () => controller.abort();
  }, []);

  const press = (from, by) => { if (!loading) load(from, by, reading.current); };
  const empty = pages.rows.length === 0;
  const { failed } = pages;
  const errorLine = error && <p className="tab-error" role="alert"><span className="error-notice-icon" aria-hidden="true">!</span>{error.text}</p>;
  /* 오류는 누른 버튼 곁에 보인다 */
  const errorBelow = error && error.by !== 'again';

  return (
    <>
      <FailedBrokersNotice failedBrokers={failed} />
      {failed.length > 0 && (
        <>
          {!errorBelow && errorLine}
          <div className="tx-more">
            <button ref={againRef} type="button" className="btn-secondary tx-more-btn" aria-disabled={loading !== null} onClick={() => press(NO_PAGES, 'again')}>
              {loading === 'again' ? '불러오는 중…' : '다시 시도'}
            </button>
          </div>
        </>
      )}
      {!empty && <TransactionTable rows={pages.rows} />}
      {empty && !errorBelow && (
        <div className="empty-table" ref={endRef} tabIndex={-1}>{loading === 'first' ? '거래내역을 불러오는 중이에요…' : emptyText(pages)}</div>
      )}
      {errorBelow && errorLine}
      {(pages.hasNext || errorBelow) && (
        <div className="tx-more">
          <button type="button" className="btn-secondary tx-more-btn" aria-disabled={loading !== null} onClick={() => press(errorBelow ? error.from : pages, 'more')}>
            {loading && loading !== 'again' ? '불러오는 중…' : errorBelow ? '다시 시도' : '더 보기'}
          </button>
        </div>
      )}
      {!empty && !pages.hasNext && !errorBelow && <p className="tx-end" ref={endRef} tabIndex={-1}>{failed.length > 0 ? missingText(failed) : '모두 불러왔어요'}</p>}
    </>
  );
}

export default function Transactions({ investApi }) {
  const [filter, setFilter] = useState(TRANSACTION_FILTERS[0]);
  const [said, setSaid] = useState('');
  const chipRef = useRef(null);
  return (
    <>
      <div className="tab-tools filter-chips" role="group" aria-label="거래 유형">
        {TRANSACTION_FILTERS.map((f) => (
          <button key={f.key} ref={f === filter ? chipRef : null} type="button" aria-pressed={f === filter} className={f === filter ? 'filter-chip active' : 'filter-chip'} onClick={() => setFilter(f)}>{f.label}</button>
        ))}
      </div>
      <p className="visually-hidden" role="status">{said}</p>
      <TransactionPages key={filter.key} investApi={investApi} types={filter.types} chipRef={chipRef} onSay={setSaid} />
    </>
  );
}
