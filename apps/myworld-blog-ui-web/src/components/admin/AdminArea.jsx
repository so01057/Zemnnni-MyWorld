/**
 * @파일명 : AdminArea
 * @설명 : 운영 관리(/manage...)의 문지기와 틀. 로그인하지 않았으면 SSO 로그인으로 보내고, ADMIN이 아니면 안내만 보인다.
 *        ADMIN이면 위쪽 탭(글, 댓글 설정)과 고른 화면을 그린다. 토큰의 역할은 화면 분기용이고 권한은 서버가 다시 본다.
 */
import { useEffect, useMemo } from 'react';
import {
  dismissToast, hasRole, LOGIN_CHECKING_TEXT, LOGIN_RETRY_FAILED_BODY, LOGIN_RETRY_PENDING_LABEL, LOGIN_SLOW_TEXT, LOGIN_STALLED_BODY,
  LOGIN_STALLED_TITLE, LOGIN_UNVERIFIED_BODY, LOGIN_UNVERIFIED_TITLE, PendingStatus, redirectToLogin, useRetryNotice, useSlowCheck,
} from '@myworld/ui-common';
import { AUTH_UI_URL } from '../../api.js';
import { postAdminApi } from '../../admin/postApi.js';
import { Link, navigate } from '../../router.jsx';
import { StateNotice } from '../StateNotice.jsx';
import { ManagePage } from '../ManagePage.jsx';
import { AdminPostList } from './AdminPostList.jsx';
import { PostEditor } from './PostEditor.jsx';

export function AdminArea({ session, route, query, dark }) {
  const { accessToken, checking, isLoggedIn, loginStalled, loginUnverified, retryLogin, api } = session;
  const posts = useMemo(() => postAdminApi(api), [api]);

  /* 떠 있던 toast(다른 계정으로 로그인됨 등)는 "다시 로그인" 안내와 겹치므로 치운다 */
  const stalledShown = !checking && !isLoggedIn && loginStalled;
  useEffect(() => { if (stalledShown) dismissToast(); }, [stalledShown]);

  const slow = useSlowCheck(checking && !loginUnverified);
  const { failedAgain, announcement } = useRetryNotice(loginUnverified, checking);

  /* 서버의 답을 받지 못해 로그인했는지 모른다. 로그인 화면으로 보내지 않고, 다시 확인하는 동안에도 안내를 둔다 */
  if (loginUnverified) {
    return (
      <div className="state-page">
        {/* StateNotice는 칸 전체가 알림 칸이라, 바뀐 본문이 두 번 읽히지 않게 직접 그린다 */}
        <section className="state-notice">
          <div role="alert">
            <h1 className="state-notice-title">{LOGIN_UNVERIFIED_TITLE}</h1>
            {!failedAgain && <p className="state-notice-body">{LOGIN_UNVERIFIED_BODY}</p>}
          </div>
          {failedAgain && <p className="state-notice-body">{LOGIN_RETRY_FAILED_BODY}</p>}
          <div className="state-notice-actions">
            <button type="button" className="button-primary" aria-disabled={checking} aria-busy={checking}
                    onClick={() => { if (!checking) retryLogin(); }}>
              {checking ? LOGIN_RETRY_PENDING_LABEL : '다시 시도'}
            </button>
          </div>
        </section>
        <PendingStatus label={announcement} />
      </div>
    );
  }

  if (checking) return <div className="state-page"><p className="state-loading" role="status">{slow ? LOGIN_SLOW_TEXT : LOGIN_CHECKING_TEXT}</p></div>;

  /* 로그인에서 막 돌아왔는데도 토큰을 받지 못했으면 다시 보내지 않는다(끝없이 오가지 않게) */
  if (stalledShown) {
    return (
      <div className="state-page">
        <StateNotice title={LOGIN_STALLED_TITLE} body={LOGIN_STALLED_BODY}>
          <button type="button" className="button-primary" onClick={() => redirectToLogin(AUTH_UI_URL, window.location.href)}>다시 로그인</button>
        </StateNotice>
      </div>
    );
  }

  if (!isLoggedIn) {
    redirectToLogin(AUTH_UI_URL, window.location.href);
    return null;
  }

  if (!hasRole(accessToken, 'ADMIN')) {
    return (
      <div className="state-page">
        <StateNotice title="관리자만 볼 수 있어요" body="블로그 글은 로그인 없이 누구나 읽을 수 있어요.">
          <button type="button" className="button-primary" onClick={() => navigate('/')}>글 목록 보기</button>
        </StateNotice>
      </div>
    );
  }

  const tab = route.page === 'settings' ? 'settings' : 'posts';

  return (
    <div className="admin-area">
      <nav className="admin-tabs" aria-label="운영 관리">
        <Link to="/manage" className={tab === 'posts' ? 'active' : ''} aria-current={tab === 'posts' ? 'page' : undefined}>글 관리</Link>
        <Link to="/manage/settings" className={tab === 'settings' ? 'active' : ''} aria-current={tab === 'settings' ? 'page' : undefined}>댓글 설정</Link>
      </nav>
      {route.page === 'posts' && <AdminPostList posts={posts} status={query.get('status') || ''} />}
      {route.page === 'editor' && <PostEditor posts={posts} postId={route.postId} dark={dark} />}
      {route.page === 'settings' && <ManagePage api={api} />}
    </div>
  );
}
