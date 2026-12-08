/**
 * @파일명 : ManagePage
 * @설명 : 블로그 운영 관리(/manage). 글 읽기와 댓글은 로그인이 필요 없지만, 이 화면만 SSO로 로그인하고
 *        ADMIN인지 확인한다. 설정 값은 서버가 검사하고, 화면은 공용 SettingsPanel이 그린다.
 */
import { useCallback, useMemo } from 'react';
import { SettingsPanel, hasRole, redirectToLogin, useAuthSession } from '@myworld/ui-common';
import { AUTH_UI_URL, GATEWAY_URL, adminApi } from '../api.js';
import { Link } from '../router.jsx';

export function ManagePage() {
  const { accessToken, checking, isLoggedIn, api } = useAuthSession(GATEWAY_URL);
  const admin = useMemo(() => adminApi(api), [api]);
  const load = useCallback(() => admin.settings(), [admin]);
  const save = useCallback((key, value) => admin.saveSetting(key, value), [admin]);

  if (checking) return <div className="state-page"><p className="state-empty">로그인 확인 중...</p></div>;

  if (!isLoggedIn) {
    redirectToLogin(AUTH_UI_URL, window.location.origin + '/manage');
    return null;
  }

  if (!hasRole(accessToken, 'ADMIN')) {
    return (
      <div className="state-page">
        <p className="state-empty">관리자만 볼 수 있는 화면입니다.</p>
        <Link to="/" className="back-link">← 목록으로</Link>
      </div>
    );
  }

  return (
    <div className="manage-page">
      <h1 className="manage-title">운영 관리</h1>
      <SettingsPanel
        title="댓글 설정"
        description="저장하면 바로 적용됩니다. 다시 배포하거나 서버를 재시작할 필요가 없습니다."
        load={load}
        save={save}
      />
      <Link to="/" className="back-link">← 목록으로</Link>
    </div>
  );
}
