/**
 * @작성자 : zemnnni
 * @파일명 : PortfolioCharts
 * @작성일 : 2026-12-28
 * @설명 : 보유 종목 아래의 두 카드. "포트폴리오 구성"은 종목별 도넛 하나이고, "증권사별 자산"은
 *        계좌·묶음이 둘 이상일 때만 보인다(하나면 총 자산과 같은 숫자다).
 *        도넛은 화면 읽기 프로그램에 같은 내용의 표로 준다. 조각과 모양은 donut.js가 정한다.
 */
import BrokerBadge from './BrokerBadge.jsx';
import HBar from './HBar.jsx';
import { brokerColor } from './brokers.js';
import { donutSlices, stockShares } from './donut.js';
import { krwText, showsBrokerAssets, weightText } from './positionDisplay.js';

const DONUT_SIZE = 140;

function Donut({ shares, animKey }) {
  const c = DONUT_SIZE / 2;
  return (
    <svg key={animKey} className="chart-refresh donut" width={DONUT_SIZE} height={DONUT_SIZE}
      viewBox={`0 0 ${DONUT_SIZE} ${DONUT_SIZE}`} aria-hidden="true" focusable="false">
      {donutSlices(shares, DONUT_SIZE).map((slice, i) => (
        <path key={i} d={slice.path} fill={slice.color} fillRule="evenodd" stroke="var(--color-bg-surface)" strokeWidth="2" />
      ))}
      <circle cx={c} cy={c} r={DONUT_SIZE * 0.22 - 1} fill="var(--color-bg-surface)" />
    </svg>
  );
}

export function StockComposition({ positions, chartKey }) {
  const shares = stockShares(positions);
  if (shares.length === 0) {
    return <div className="empty-table">{positions?.length > 0 ? '비중을 계산할 평가금액이 없습니다.' : '보유 종목이 없습니다.'}</div>;
  }
  return (
    <div className="pie-panel">
      <Donut shares={shares} animKey={chartKey} />
      <ul className="pie-legend" aria-hidden="true">
        {shares.map((share, i) => (
          <li key={i} className="legend-row">
            <span className="legend-dot" style={{ background: share.color }} />
            <span className="legend-name">{share.label}{share.account && <span className="legend-account">{share.account}</span>}</span>
            <span className="legend-pct">{weightText(share.pct)}</span>
          </li>
        ))}
      </ul>
      {/* 표는 폭 1px을 따르지 않아 폰 폭을 넘긴다. 감싼 칸을 숨긴다 */}
      <div className="visually-hidden">
        <table>
          <caption>종목별 비중</caption>
          <thead><tr><th scope="col">종목</th><th scope="col">비중</th></tr></thead>
          <tbody>
            {shares.map((share, i) => <tr key={i}><th scope="row">{share.account ? `${share.label} (${share.account})` : share.label}</th><td>{weightText(share.pct)}</td></tr>)}
          </tbody>
        </table>
      </div>
    </div>
  );
}

function BrokerAssets({ brokerAssets }) {
  return (
    <ul className="broker-panel">
      {brokerAssets.map((asset) => (
        <li key={asset.keyId} className="broker-row">
          <div className="broker-row-name">
            <BrokerBadge brokerCode={asset.brokerCode} />
            <span className="broker-row-account">{asset.accountNickname}</span>
          </div>
          <div className="broker-row-value">
            <div className="broker-row-text">
              <span>평가 {krwText(asset.evaluationAmount)}</span>
              <span>{weightText(asset.weight)}</span>
            </div>
            <HBar pct={asset.weight} color={brokerColor(asset.brokerCode)} />
          </div>
        </li>
      ))}
    </ul>
  );
}

export default function PortfolioCharts({ positions, brokerAssets, chartKey }) {
  const both = showsBrokerAssets(brokerAssets);
  return (
    <section className={both ? 'chart-row' : 'chart-row chart-row-one'} aria-label="자산 구성">
      <div className="card">
        <h2 className="card-title">포트폴리오 구성</h2>
        <StockComposition positions={positions} chartKey={chartKey} />
      </div>
      {both && (
        <div className="card">
          <h2 className="card-title">증권사별 자산</h2>
          <BrokerAssets brokerAssets={brokerAssets} />
        </div>
      )}
    </section>
  );
}
