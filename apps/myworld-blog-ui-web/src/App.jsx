/**
 * @파일명 : App
 * @설명 : myworld 개발 블로그. 누구나 로그인 없이 읽고 댓글을 단다. 운영 관리(/manage...)만 로그인과 ADMIN이 필요하다.
 *        SSO 세션은 조용히 한 번 확인해서, ADMIN일 때만 아래쪽에 운영 관리 입구를 보인다.
 */
import { useEffect, useState } from 'react';
import { AppHeader, hasRole, useAuthSession } from '@myworld/ui-common';
import { GATEWAY_URL } from './api.js';
import { adminRoute } from './admin/postEditor.js';
import { Link, useLocation } from './router.jsx';
import { PostListPage } from './components/PostListPage.jsx';
import { PostPage } from './components/PostPage.jsx';
import { AdminArea } from './components/admin/AdminArea.jsx';

const DARK_KEY = 'blogDark';
const initialDark = () => {
  const saved = localStorage.getItem(DARK_KEY);
  if (saved) return saved === 'Y';
  return window.matchMedia?.('(prefers-color-scheme: dark)').matches ?? false;
};

export function App() {
  const { path, query } = useLocation();
  const [dark, setDark] = useState(initialDark);
  const session = useAuthSession(GATEWAY_URL);
  const isAdmin = hasRole(session.accessToken, 'ADMIN');

  useEffect(() => {
    document.documentElement.setAttribute('data-theme', dark ? 'dark' : 'light');
    localStorage.setItem(DARK_KEY, dark ? 'Y' : 'N');
  }, [dark]);

  const postSlug = /^\/posts\/([^/]+)\/?$/.exec(path)?.[1];
  const admin = adminRoute(path);

  return (
    <div className="app-layout" data-theme={dark ? 'dark' : 'light'}>
      <AppHeader
        logo="B"
        serviceName="Blog"
        activeService="blog"
        onBrandClick={() => window.location.assign('/')}
        darkMode={dark}
        onToggleDarkMode={() => setDark((d) => !d)}
      />
      <main className="blog-main">
        {postSlug
          ? <PostPage slug={decodeURIComponent(postSlug)} dark={dark} />
          : path === '/' ? <PostListPage query={query} />
            : admin ? <AdminArea session={session} route={admin} query={query} dark={dark} /> : <NotFound />}
      </main>
      <footer className="blog-foot">
        <p>myworld 플랫폼을 만들며 배운 것을 적습니다. 모든 글은 Markdown 원문으로도 읽을 수 있습니다.</p>
        {isAdmin && !admin && <p><Link to="/manage" className="foot-link">운영 관리</Link></p>}
      </footer>
    </div>
  );
}

function NotFound() {
  return (
    <div className="state-page">
      <p className="state-empty">없는 페이지입니다.</p>
      <Link to="/" className="back-link">← 목록으로</Link>
    </div>
  );
}
