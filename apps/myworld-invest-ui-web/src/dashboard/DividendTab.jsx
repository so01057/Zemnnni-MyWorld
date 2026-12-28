/**
 * @작성자 : zemnnni
 * @파일명 : DividendTab
 * @작성일 : 2026-12-29
 * @설명 : 배당 탭. 고른 해에 받은 배당의 합계, 월별 막대, 종목별 합계와, 지금 보유 종목의 예상 연간 배당을 보인다.
 *        월별 막대는 표라서 화면 읽기 프로그램도 같은 내용을 읽는다. 계산과 글은 dividend.js가 정한다.
 */
import { useEffect, useId, useRef, useState } from 'react';
import { errorMessage } from '@myworld/ui-common';
import { dividendYears, expectedDividends, monthBars, receivedCount, sumText } from './dividend.js';
import { krwText } from './positionDisplay.js';

/* 서버가 아직 모으는 중이라고 하면 이만큼 뒤에 다시 묻는다. 끝없이 묻지는 않는다 */
export const COLLECTING_RETRY_MS = 5000;
const COLLECTING_RETRIES = 12;

export function ExpectedDividend({ positions }) {
  const { annual, count, unknown, fxMissing } = expectedDividends(positions);
  return (
    <section className="dividend-part" aria-label="예상 연간 배당">
      <h3 className="dividend-title">예상 연간 배당</h3>
      {count === 0
        ? <p className="dividend-note">주당 배당금을 아는 보유 종목이 없어요. 직접 입력한 종목은 주당 배당금을 적을 수 있어요.</p>
        : (
          <>
            <p className="dividend-value">{annual === null ? krwText(null) : `예상 ${krwText(annual)}`}</p>
            <p className="dividend-note">
              주당 배당금이 있는 {count}종목을 지금 수량으로 계산한 세전 예상이에요. 실제로 받는 금액과 다를 수 있어요.
              {unknown > 0 && ` 주당 배당금을 모르는 ${unknown}종목은 빠졌어요.`}
              {fxMissing && ' 환율을 받지 못해 해외 종목은 빠졌어요.'}
            </p>
          </>
        )}
    </section>
  );
}

export function ReceivedDividends({ summary, hasTossKey }) {
  const { year, total, months, stocks } = summary;
  if (receivedCount(total) === 0) {
    return (
      <div className="empty-table">
        {summary.collecting ? '받은 배당을 모으는 중이에요…' : `${year}년에 받은 배당이 없어요.`}
        {!hasTossKey && ' 토스증권 API 키를 등록하면 받은 배당이 저절로 모여요.'}
      </div>
    );
  }
  return (
    <>
      <section className="dividend-part" aria-label={`${year}년 받은 배당`}>
        <h3 className="dividend-title">{year}년 받은 배당 (세후)</h3>
        <p className="dividend-value">{sumText(total)}</p>
        <p className="dividend-note">세전 {sumText(total, 'gross')} · 세금 {sumText(total, 'tax')}</p>
        {total.currencies.some((c) => c.currency !== 'KRW') && (
          <p className="dividend-note">{summary.fxMissing ? '환율을 받지 못해 통화별로 적었어요.' : summary.fxNote}</p>
        )}
      </section>
      <section className="dividend-part">
        <table className="dividend-table dividend-months">
          <caption className="dividend-title">월별 (세후)</caption>
          <tbody>
            {monthBars(months).map((m) => (
              <tr key={m.month}>
                <th scope="row">{m.month}월</th>
                <td className="dividend-bar-cell" aria-hidden="true"><div className="dividend-bar" style={{ width: `${m.pct}%` }} /></td>
                <td>{m.text || <span className="dividend-none">없음</span>}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>
      <section className="dividend-part">
        <table className="dividend-table">
          <caption className="dividend-title">종목별 (세후)</caption>
          <thead><tr><th scope="col">종목</th><th scope="col">횟수</th><th scope="col">받은 금액</th></tr></thead>
          <tbody>
            {stocks.map((s) => (
              <tr key={s.stockCode}><th scope="row">{s.stockName || s.stockCode}</th><td>{receivedCount(s)}회</td><td>{sumText(s)}</td></tr>
            ))}
          </tbody>
        </table>
      </section>
    </>
  );
}

export default function DividendTab({ investApi, positions, hasTossKey }) {
  const [years] = useState(() => dividendYears(Date.now()));
  const [year, setYear] = useState(years[0]);
  const [summary, setSummary] = useState(null);
  const [error, setError] = useState('');
  const [attempt, setAttempt] = useState(0);
  const yearId = useId();
  const yearRef = useRef(null);

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    let timer = null;
    const read = async (retries) => {
      try {
        const got = await investApi.getDividendSummary(year, { signal });
        if (signal.aborted) return;
        setSummary(got);
        if (got?.collecting && retries > 0) timer = setTimeout(() => read(retries - 1), COLLECTING_RETRY_MS);
      } catch (err) {
        if (!signal.aborted) setError(errorMessage(err, '받은 배당을 불러오지 못했습니다.'));
      }
    };
    setSummary(null);
    setError('');
    read(COLLECTING_RETRIES);
    return () => { controller.abort(); clearTimeout(timer); };
  }, [investApi, year, attempt]);

  /* 누르면 버튼이 사라지므로 포커스를 연도 고르기로 옮긴다 */
  const retry = () => {
    yearRef.current?.focus();
    setAttempt((n) => n + 1);
  };

  return (
    <div className="dividend-wrap">
      <div className="tab-tools">
        <label htmlFor={yearId}>연도</label>
        <select id={yearId} ref={yearRef} className="filter-select" value={year} onChange={(e) => setYear(Number(e.target.value))}>
          {years.map((y) => <option key={y} value={y}>{y}년</option>)}
        </select>
      </div>
      {/* 늘 있는 알림 칸에 글만 넣고 뺀다(새로 생기는 요소는 읽히지 않을 수 있다) */}
      <p className="dividend-status" role="status">
        {summary?.collecting && receivedCount(summary.total) > 0 && '새 배당을 모으는 중이에요. 저장된 것부터 보여 드려요.'}
        {summary && !summary.collecting && summary.collectFailed && '일부 계좌의 배당을 모으지 못했어요. 저장된 것만 보여 드려요.'}
      </p>
      {error && (
        <div className="tab-error" role="alert">
          <span className="error-notice-icon" aria-hidden="true">!</span>{error}
          <button type="button" className="btn-secondary tx-more-btn" onClick={retry}>다시 시도</button>
        </div>
      )}
      {!summary && !error && <div className="empty-table">받은 배당을 불러오는 중이에요…</div>}
      {summary && <ReceivedDividends summary={summary} hasTossKey={hasTossKey} />}
      <ExpectedDividend positions={positions} />
    </div>
  );
}
