/**
 * @작성자 : zemnnni
 * @파일명 : DashboardSummary
 * @작성일 : 2026-12-28
 * @설명 : 대시보드 맨 위 요약 한 덩어리. 총 자산과 평가손익(수익률 함께), 아래 국내·해외·환율 한 줄,
 *        그 곁의 안내(조금 전 값, 환율 없음, 첫 계좌)를 그린다. 손익은 색과 부호로 함께 구분한다.
 *        live(실시간 시세로 바뀌는 중)면 숫자를 세어 올리지 않고 바로 바꾼다.
 *        무엇을 보일지는 summary.js와 positionDisplay.js가 정한다.
 */
import DashboardNotices from './DashboardNotices.jsx';
import { colorPnl, krwText, percentText, signedMoneyText } from './positionDisplay.js';
import { dashboardSummary } from './summary.js';
import { useAnimatedNumber } from './useAnimatedNumber.js';

export default function DashboardSummary({ dashboard, live = false, keys, onManageKeys }) {
  const { total, profit, profitRate, parts } = dashboardSummary(dashboard);
  const shownTotal = useAnimatedNumber(total, { animate: !live });
  const shownProfit = useAnimatedNumber(profit, { animate: !live });

  return (
    <section className="summary-card" data-tour="summary" aria-label="자산 요약">
      <div className="summary-main">
        <div className="summary-total">
          <h2 className="summary-label">총 자산</h2>
          <p className="summary-total-value">{krwText(shownTotal)}</p>
        </div>
        <div className="summary-profit">
          <h3 className="summary-label">평가손익</h3>
          <p className="summary-profit-value" style={{ color: colorPnl(profit) }}>
            <span>{signedMoneyText(shownProfit, 'KRW')}</span> <span>({percentText(profitRate)})</span>
          </p>
        </div>
      </div>
      <ul className="summary-parts">
        {parts.map((part) => (
          <li key={part.key}><span className="summary-part-label">{part.label}</span> {part.text}</li>
        ))}
      </ul>
      <DashboardNotices dashboard={dashboard} keys={keys} onManageKeys={onManageKeys} />
    </section>
  );
}
