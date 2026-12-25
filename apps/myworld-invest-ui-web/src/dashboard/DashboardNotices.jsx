/**
 * @작성자 : zemnnni
 * @파일명 : DashboardNotices
 * @작성일 : 2026-12-25
 * @설명 : 합계 가까이에 보이는 한 줄 안내(조금 전 값, 환율 없음, 첫 계좌). 무엇을 보일지는 positionDisplay.js가 정한다.
 */
import { dashboardNotices } from './positionDisplay.js';

export default function DashboardNotices({ dashboard, keys, onManageKeys }) {
  const notices = dashboardNotices(dashboard, keys);
  if (notices.length === 0) return null;
  return (
    <div role="status" aria-label="합계 안내">
    <ul className="dash-notices">
      {notices.map((notice) => (
        <li key={notice.key} className="dash-notice">
          <span className="error-notice-icon" aria-hidden="true">!</span>
          <span className="dash-notice-text">{notice.text}</span>
          {notice.action === 'keys' && (
            <button type="button" className="btn-secondary dash-notice-action" onClick={onManageKeys}>API 키 관리</button>
          )}
        </li>
      ))}
    </ul>
    </div>
  );
}
