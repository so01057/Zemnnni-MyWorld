/**
 * @작성자 : zemnnni
 * @파일명 : LogoutButton
 * @작성일 : 2026-12-26
 * @설명 : 공통 헤더가 없는 화면의 로그아웃 버튼. 헤더의 더보기 항목처럼 요청이 끝날 때까지 다시 눌리지 않고(포커스는 남는다),
 *        진행 중임을 버튼 글자와 숨은 알림 칸으로 알린다.
 */
import { LOGOUT_PENDING_LABEL, PendingStatus, usePendingActions } from '@myworld/ui-common';

export function LogoutButton({ onLogout }) {
  const { pendingKeys, run } = usePendingActions();
  const pending = pendingKeys.includes('logout');
  return (
    <>
      <button type="button" className="btn btn-secondary" aria-disabled={pending || undefined} aria-busy={pending || undefined}
              onClick={() => run('logout', onLogout)}>
        {pending ? LOGOUT_PENDING_LABEL : '로그아웃'}
      </button>
      <PendingStatus label={pending ? LOGOUT_PENDING_LABEL : ''} />
    </>
  );
}
