/**
 * @작성자 : zemnnni
 * @파일명 : Holdings
 * @작성일 : 2026-12-28
 * @설명 : 보유 종목. 넓은 화면은 표, 폰 폭(640px 이하)은 카드로 저절로 바뀐다(고르는 버튼은 없다).
 *        종목 이름이 버튼이라 키보드로도 종목 상세를 연다. 줄이나 카드의 어디를 눌러도 같다.
 *        무엇을 어떻게 적고 늘어놓을지는 positionDisplay.js가 정한다.
 */
import { useMemo, useState } from 'react';
import { TableWrap, useMediaQuery } from '@myworld/ui-common';
import { brokerLabel } from './brokers.js';
import HBar from './HBar.jsx';
import MarketBadge from './MarketBadge.jsx';
import {
  accountText, colorPnl, krwText, moneyText, nextSort, percentText, positionKey, sharesText, signedMoneyText,
  positionWeightText, sortPositions,
} from './positionDisplay.js';

export const PHONE_QUERY = '(max-width: 640px)';

const SORT_COLUMNS = [
  { key: 'quantity', label: '수량' },
  { key: 'avgPrice', label: '평균단가' },
  { key: 'currentPrice', label: '현재가' },
  { key: 'evaluationAmountKrw', label: '평가금액' },
  { key: 'profitKrw', label: '평가손익' },
];

const nameOf = (p) => p.stockName || p.stockCode;
const accountOf = (p) => accountText(p.accountNickname, brokerLabel(p.brokerCode));

function SortHeader({ column, sort, onSort }) {
  const active = sort.key === column.key;
  const direction = sort.dir === -1 ? 'descending' : 'ascending';
  return (
    <th scope="col" aria-sort={active ? direction : undefined}>
      <button type="button" className="sort-btn" onClick={() => onSort(column.key)}>
        <span className="sort-arrow" aria-hidden="true">{active ? (sort.dir === -1 ? '↓' : '↑') : ''}</span>{column.label}
      </button>
    </th>
  );
}

function Won({ position }) {
  if (position.currency !== 'USD') return null;
  return <div className="cell-sub">≈ {krwText(position.evaluationAmountKrw)}</div>;
}

export function PositionsTable({ positions, onOpen }) {
  const [sort, setSort] = useState({ key: 'evaluationAmountKrw', dir: -1 });
  const sorted = useMemo(() => sortPositions(positions, sort), [positions, sort]);
  return (
    <TableWrap label="보유 종목 표">
      <table className="data-table holdings-table">
        <thead>
          <tr>
            <th scope="col">종목</th>
            {SORT_COLUMNS.map((column) => (
              <SortHeader key={column.key} column={column} sort={sort} onSort={(key) => setSort((s) => nextSort(s, key))} />
            ))}
            <th scope="col">비중</th>
          </tr>
        </thead>
        <tbody>
          {sorted.map((p) => (
            /* 이름 버튼을 누르면(마우스든 키보드든) 그 click이 이 줄로 올라온다 */
            <tr key={positionKey(p)} className="clickable-row" onClick={() => onOpen(p)}>
              <td>
                <div className="holding-name">
                  <MarketBadge currency={p.currency} />
                  <div className="holding-name-text">
                    <button type="button" className="holding-open" data-position-key={positionKey(p)}>{nameOf(p)}</button>
                    <div className="stock-code">{p.stockCode}</div>
                    <div className="holding-account">{accountOf(p)}</div>
                  </div>
                </div>
              </td>
              <td>{sharesText(p.quantity)}</td>
              <td>{moneyText(p.avgPrice, p.currency)}</td>
              <td>{moneyText(p.currentPrice, p.currency)}</td>
              <td>{moneyText(p.evaluationAmount, p.currency)}<Won position={p} /></td>
              <td style={{ color: colorPnl(p.profitAmount) }}>
                {signedMoneyText(p.profitAmount, p.currency)}
                <div className="cell-rate">{percentText(p.profitRate)}</div>
              </td>
              <td>
                <div className="cell-weight"><HBar pct={p.weight} /><span>{positionWeightText(p)}</span></div>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </TableWrap>
  );
}

export function PositionCards({ positions, onOpen }) {
  return (
    <ul className="position-cards">
      {positions.map((p) => (
        <li key={positionKey(p)} className="position-card">
          <div className="position-card-top">
            <div className="holding-name-text">
              {/* 버튼의 누를 곳이 카드 전체를 덮는다(index.css의 .position-card .holding-open::after) */}
              <button type="button" className="holding-open" data-position-key={positionKey(p)} onClick={() => onOpen(p)}>{nameOf(p)}</button>
              <div className="position-card-meta"><MarketBadge currency={p.currency} /><span className="stock-code">{p.stockCode}</span></div>
              <div className="holding-account">{accountOf(p)}</div>
            </div>
            <div className="position-card-value">
              <div className="position-card-eval">{moneyText(p.evaluationAmount, p.currency)}</div>
              <Won position={p} />
              <div className="position-card-pnl" style={{ color: colorPnl(p.profitAmount) }}>
                <span>{signedMoneyText(p.profitAmount, p.currency)}</span> <span>({percentText(p.profitRate)})</span>
              </div>
            </div>
          </div>
          <dl className="position-card-facts">
            <div><dt>수량</dt><dd>{sharesText(p.quantity)}</dd></div>
            <div><dt>평균단가</dt><dd>{moneyText(p.avgPrice, p.currency)}</dd></div>
            <div><dt>현재가</dt><dd>{moneyText(p.currentPrice, p.currency)}</dd></div>
            <div><dt>비중</dt><dd>{positionWeightText(p)}</dd></div>
          </dl>
        </li>
      ))}
    </ul>
  );
}

export default function Holdings({ positions, onOpen }) {
  const phone = useMediaQuery(PHONE_QUERY);
  if (positions.length === 0) return <div className="empty-table">보유 종목이 없습니다.</div>;
  return phone ? <PositionCards positions={positions} onOpen={onOpen} /> : <PositionsTable positions={positions} onOpen={onOpen} />;
}
