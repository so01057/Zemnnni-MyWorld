/**
 * @작성자 : zemnnni
 * @파일명 : MyHolding
 * @작성일 : 2026-12-28
 * @설명 : 종목 상세의 "내 보유 현황". holding은 지금 대시보드의 그 줄이라 표와 카드와 늘 같은 값이다.
 *        상세를 보는 사이에 그 줄이 대시보드에서 빠지면(다 팔았거나 계좌를 불러오지 못함) null이 온다. 옛 값을 지금 값처럼 두지 않고 없다고 적는다.
 */
import { colorPnl, krwText, moneyText, percentText, positionWeightText, sharesText, signedMoneyText } from './positionDisplay.js';

function Item({ label, color, children }) {
  return (
    <div className="stock-pos-item">
      <span className="stock-pos-label">{label}</span>
      <span className="stock-pos-value" style={color ? { color } : undefined}>{children}</span>
    </div>
  );
}

export default function MyHolding({ holding }) {
  return (
    <div className="card">
      <div className="card-title">내 보유 현황</div>
      {holding ? (
        <div className="stock-pos-grid">
          <Item label="보유 수량">{sharesText(holding.quantity)}주</Item>
          <Item label="평균 단가">{moneyText(holding.avgPrice, holding.currency)}</Item>
          <Item label="현재가">{moneyText(holding.currentPrice, holding.currency)}</Item>
          <Item label="평가금액">
            {moneyText(holding.evaluationAmount, holding.currency)}
            {holding.currency === 'USD' && <div className="stock-pos-won">≈ {krwText(holding.evaluationAmountKrw)}</div>}
          </Item>
          <Item label="평가손익" color={colorPnl(holding.profitAmount)}>
            {signedMoneyText(holding.profitAmount, holding.currency)}
            <div className="stock-pos-rate">{percentText(holding.profitRate)}</div>
          </Item>
          <Item label="포트 비중">{positionWeightText(holding)}</Item>
        </div>
      ) : (
        <p className="stock-pos-gone">지금 대시보드에 이 종목이 없어요. 다 팔았거나 계좌를 불러오지 못했을 수 있어요.</p>
      )}
    </div>
  );
}
