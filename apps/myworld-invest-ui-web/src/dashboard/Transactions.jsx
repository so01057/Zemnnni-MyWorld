/**
 * @작성자 : zemnnni
 * @파일명 : Transactions
 * @작성일 : 2026-12-29
 * @설명 : 거래내역 탭. 유형 칩으로 거르고 "더 보기"로 이어 읽는다(GET /transactions, 한 쪽 50건).
 *        무엇을 어떻게 적을지와 이어 읽기는 transactions.js가 정한다.
 */
import { useEffect, useRef, useState } from 'react';
import { TableWrap, errorMessage } from '@myworld/ui-common';
import BrokerBadge from './BrokerBadge.jsx';
import MarketBadge from './MarketBadge.jsx';
import { focusWhenShown, usePendingFocus } from '../common/focusAfter.js';
import { PENDING_LABEL } from './positionDisplay.js';
import { NO_PAGES, TRANSACTION_FILTERS, readTransactions, transactionRow } from './transactions.js';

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

/* 유형 하나의 목록. 유형을 바꾸면 key가 바뀌어 처음부터 다시 시작한다 */
export function TransactionPages({ investApi, types }) {
  const [pages, setPages] = useState(NO_PAGES);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [said, setSaid] = useState('');
  const reading = useRef(null);
  const endRef = useRef(null);
  const setPendingFocus = usePendingFocus();

  /* pressed는 버튼을 눌러 읽는 것이다. 오류 글과 버튼은 답이 올 때까지 그대로 두어 포커스를 잃지 않게 한다 */
  const load = async (from, signal, pressed = false) => {
    setLoading(true);
    try {
      const next = await readTransactions(investApi, types, from, { signal });
      if (signal.aborted) return;
      setPages(next);
      setError('');
      if (pressed) {
        setSaid(from === NO_PAGES ? '목록을 처음부터 다시 불러왔어요' : `${next.rows.length - from.rows.length}건을 더 불러왔어요`);
        /* 다 읽으면 누른 버튼이 사라진다 */
        if (!next.hasNext) setPendingFocus(focusWhenShown(() => endRef.current));
      }
      setLoading(false);
    } catch (err) {
      if (signal.aborted) return;
      if (err?.code === CURSOR_EXPIRED && from !== NO_PAGES) {
        await load(NO_PAGES, signal, pressed);
        return;
      }
      setError(errorMessage(err, '거래내역을 불러오지 못했습니다.'));
      setLoading(false);
    }
  };

  useEffect(() => {
    const controller = new AbortController();
    reading.current = controller.signal;
    load(NO_PAGES, controller.signal);
    return () => controller.abort();
  }, []);

  const more = () => { if (!loading) load(pages, reading.current, true); };
  const empty = pages.rows.length === 0;

  return (
    <>
      <p className="visually-hidden" role="status">{said}</p>
      {!empty && <TransactionTable rows={pages.rows} />}
      {empty && !error && (
        <div className="empty-table" ref={endRef} tabIndex={-1}>
          {loading && '거래내역을 불러오는 중이에요…'}
          {!loading && (pages.hasNext ? '아직 찾은 거래가 없어요. 더 보기를 누르면 이어서 찾아요.' : '거래내역이 없어요. 토스 계좌의 거래만 보여요.')}
        </div>
      )}
      {error && <p className="tab-error" role="alert"><span className="error-notice-icon" aria-hidden="true">!</span>{error}</p>}
      {(pages.hasNext || error) && (
        <div className="tx-more">
          <button type="button" className="btn-secondary tx-more-btn" aria-disabled={loading} onClick={more}>
            {loading ? '불러오는 중…' : error ? '다시 시도' : '더 보기'}
          </button>
        </div>
      )}
      {!empty && !pages.hasNext && !error && <p className="tx-end" ref={endRef} tabIndex={-1}>모두 불러왔어요</p>}
    </>
  );
}

export default function Transactions({ investApi }) {
  const [filter, setFilter] = useState(TRANSACTION_FILTERS[0]);
  return (
    <>
      <div className="tab-tools filter-chips" role="group" aria-label="거래 유형">
        {TRANSACTION_FILTERS.map((f) => (
          <button key={f.key} type="button" aria-pressed={f === filter} className={f === filter ? 'filter-chip active' : 'filter-chip'} onClick={() => setFilter(f)}>{f.label}</button>
        ))}
      </div>
      <TransactionPages key={filter.key} investApi={investApi} types={filter.types} />
    </>
  );
}
