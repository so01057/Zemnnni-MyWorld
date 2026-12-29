/**
 * @작성자 : zemnnni
 * @파일명 : FailedBrokersNotice
 * @작성일 : 2026-12-29
 * @설명 : 불러오지 못해 빠진 계좌의 상자. 대시보드와 거래내역 탭이 같이 쓴다. 문구는 서버가 만든 message를 그대로 쓴다.
 *        키를 읽지 못한 계좌는 다시 등록해야 하므로 키 관리로 가는 버튼을 둔다.
 */
import BrokerBadge from './BrokerBadge.jsx';
import { failedBrokerActions } from './positionDisplay.js';
import { REASON_DECRYPT_FAILED } from './streamEvents.js';

/* title이 오면 스트림 오류 문구를 제목으로 올려 상자 하나로 합친다. 개수는 제목 뒤에 남긴다. */
export default function FailedBrokersNotice({ failedBrokers, title, onManageKeys, onManual }) {
  if (failedBrokers.length === 0) return null;
  const count = `불러오지 못한 계좌 ${failedBrokers.length}개`;
  return (
    <section className="failed-brokers" role="alert" aria-label="불러오지 못한 계좌">
      <div className="failed-brokers-title">
        <span className="error-notice-icon" aria-hidden="true">!</span>
        {title ? <span>{title} <span className="failed-brokers-count">({count})</span></span> : <span>{count}</span>}
      </div>
      <ul className="failed-brokers-list">
        {failedBrokers.map((f) => {
          const actions = failedBrokerActions(f, REASON_DECRYPT_FAILED);
          return (
            <li key={f.keyId} className="failed-brokers-item">
              <div className="failed-brokers-text">
                <div className="failed-brokers-name">
                  <BrokerBadge brokerCode={f.brokerCode} small />
                  <strong>{f.accountNickname}</strong>
                </div>
                <p className="failed-brokers-message">{f.message}</p>
              </div>
              {actions.length > 0 && (
                <div className="failed-brokers-actions">
                  {actions.map((action) => (action === 'keys'
                    ? <button key={action} type="button" className="btn-secondary failed-brokers-action" onClick={onManageKeys}>API 키 관리</button>
                    : <button key={action} type="button" className="btn-secondary failed-brokers-action" onClick={onManual}>직접 입력</button>
                  ))}
                </div>
              )}
            </li>
          );
        })}
      </ul>
    </section>
  );
}
