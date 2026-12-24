/**
 * @파일명 : AdminArea
 * @설명 : 운영 관리(/manage...)의 문지기와 틀. 로그인하지 않았으면 SSO 로그인으로 보내고, ADMIN이 아니면 안내만 보인다.
 *        ADMIN이면 위쪽 탭(글, 댓글 설정)과 고른 화면을 그린다. 토큰의 역할은 화면 분기용이고 권한은 서버가 다시 본다.
 */
import { useMemo } from 'react';
import { hasRole, redirectToLogin } from '@myworld/ui-common';
import { AUTH_UI_URL } from '../../api.js';
import { postAdminApi } from '../../admin/postApi.js';
import { Link, navigate } from '../../router.jsx';
import { StateNotice } from '../StateNotice.jsx';
import { ManagePage } from '../ManagePage.jsx';
import { AdminPostList } from './AdminPostList.jsx';
import { PostEditor } from './PostEditor.jsx';

export function AdminArea({ session, route, query, dark }) {
  const { accessToken, checking, isLoggedIn, loginStalled, api } = session;
  const posts = useMemo(() => postAdminApi(api), [api]);

  if (checking) return <div className="state-page"><p className="state-loading">로그인 확인 중…</p></div>;

  /* 로그인에서 막 돌아왔는데도 토큰을 받지 못했으면 다시 보내지 않는다(끝없이 오가지 않게) */
  if (!isLoggedIn && loginStalled) {
    return (
      <div className="state-page">
        <StateNotice title="로그인 상태를 이어 가지 못했습니다" body="이 브라우저가 쿠키를 막고 있으면 로그인 상태를 이어 갈 수 없습니다. 쿠키를 허용한 뒤 다시 로그인해 주세요.">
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
