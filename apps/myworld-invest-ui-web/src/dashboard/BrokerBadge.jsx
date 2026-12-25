/**
 * @작성자 : zemnnni
 * @파일명 : BrokerBadge
 * @작성일 : 2026-12-25
 * @설명 : 증권사 배지. 직접 입력(MANUAL) 줄은 "직접 입력" 글자와 테두리 배지로 증권사 배지와 구분한다
 *        (색은 토큰만 쓰고, 색을 못 보아도 글자로 구분된다).
 */
import { isManual } from './positionDisplay.js';
import { brokerColor, brokerLabel } from './brokers.js';

export default function BrokerBadge({ brokerCode, small = false }) {
  const size = small ? 'broker-badge-sm' : 'broker-badge';
  if (isManual({ brokerCode })) return <span className={`${size} manual-badge`}>{brokerLabel(brokerCode)}</span>;
  return <span className={size} style={{ background: brokerColor(brokerCode) }}>{brokerLabel(brokerCode)}</span>;
}
