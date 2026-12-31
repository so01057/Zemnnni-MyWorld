/**
 * @파일명 : App
 * @설명 : yuunnmy 블로그 리뷰 화면의 뼈대. 로그인 세션(useAuthSession, 없으면 로그인 화면으로), 계정 테마,
 *        공통 헤더, 정회원 확인과 사용 신청(status → 아니면 access/requests/me), 주소별 화면.
 *        status나 requests/me를 게이트웨이가 막으면(허용 목록 밖: 404 COMMON404, 예전 403 COMMON403) 서비스 이름·메뉴 없이
 *        "페이지를 찾을 수 없어요"와 로그아웃만 보이고 다른 API는 부르지 않는다.
 *        서비스가 있다는 티를 내지 않도록 정회원 확인이 끝나기 전(확인 중·확인 실패)에는 공통 헤더(서비스 이름)를 숨기고,
 *        문서 제목도 index.html의 중립 제목("MyWorld")으로 둔다. 확인이 끝나 서비스가 답했으면(정회원·신청 화면) "리뷰 노트"로 바꾼다.
 *        정회원에게는 더보기에 "오토 포스팅"(/autopost, 데스크톱 앱 내려받기)을 보인다.
 *        관리자 화면(/admin/access·/admin/concepts·/admin/sponsor-templates·/admin/style-guide)은 확인이 막힘 없이 끝나면 정회원이 아니어도 관리자에게 연다(자기 신청을 승인할 수 있게).
 */
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  AppHeader, ProgressBar, ThemeModeControl, WithdrawalDialog, LoginRequired, hasRole, redirectToLogin, useAuthSession, useThemePreference,
} from '@myworld/ui-common';
import { AUTH_UI_URL, GATEWAY_URL, accessApi, desktopApi, membershipApi, reviewApi } from './api.js';
import { accessView, isGatewayBlocked } from './lib/access.js';
import { ADMIN_ACCESS_PATH, ADMIN_CONCEPTS_PATH, ADMIN_SPONSOR_TEMPLATES_PATH, ADMIN_STYLE_GUIDE_PATH, isAdminRoute, parseRoute } from './lib/review.js';
import { AUTOPOST_PATH } from './lib/autopost.js';
import { errorText } from './lib/messages.js';
import { navigate, useLocation } from './router.jsx';
import { AccessGate } from './components/AccessGate.jsx';
import { AdminAccess } from './components/AdminAccess.jsx';
import { AdminConcepts } from './components/AdminConcepts.jsx';
import { AdminSponsorTemplates } from './components/AdminSponsorTemplates.jsx';
import { AdminStyleGuide } from './components/AdminStyleGuide.jsx';
import { AutopostPage } from './components/AutopostPage.jsx';
import { LogoutButton } from './components/LogoutButton.jsx';
import { NotFoundPage } from './components/NotFoundPage.jsx';
import { Notice } from './components/Notice.jsx';
import { ReviewList } from './components/ReviewList.jsx';
import { ReviewWorkspace } from './components/ReviewNav.jsx';
import { ReviewPage } from './components/ReviewPage.jsx';
import { DraftPage } from './components/DraftPage.jsx';

/*
 * 정회원 확인 한 번. 돌려주는 status:
 *   'member'    정회원
 *   'access'    정회원이 아니다. me(access/requests/me)로 신청 화면을 고른다
 *   'joinError' 승인됐는데 가입(join)이 실패했다
 *   'notFound'  게이트웨이가 막았다(허용 목록 밖, 404 COMMON404·403 COMMON403). 없는 페이지처럼 보이고 다른 API를 부르지 않는다
 *   'error'     그 밖의 실패(서비스 쪽 403 ACCESS003·COMMON109 등도 여기)
 * 처음 열 때 join을 먼저 부르지 않는다. 승인 없이는 403 ACCESS003이다.
 */
const SERVICE_NAME = '리뷰 노트';

async function checkMembership(api) {
  const membership = membershipApi(api);
  try {
    if (await membership.status()) return { status: 'member' };
    const me = await accessApi(api).mine();
    const view = accessView(me);
    if (view === 'member') return { status: 'member' };
    if (view !== 'join') return { status: 'access', me };
    try {
      await membership.join();
    } catch (e) {
      /* 다른 탭이 먼저 가입했으면 이미 정회원이다 */
      if (e?.code !== 'COMMON105') return { status: 'joinError', me, error: e };
    }
    return { status: 'member' };
  } catch (e) {
    return { status: isGatewayBlocked(e) ? 'notFound' : 'error', error: e };
  }
}

function useMembership(api, accessToken) {
  const [state, setState] = useState({ status: 'checking', me: null, error: null });
  const [refreshing, setRefreshing] = useState(false);
  const started = useRef(false);

  const refresh = useCallback(async () => {
    setRefreshing(true);
    const next = await checkMembership(api);
    setState({ me: null, error: null, ...next });
    setRefreshing(false);
  }, [api]);

  useEffect(() => {
    if (!accessToken || started.current) return;
    started.current = true;
    refresh();
  }, [accessToken, refresh]);

  const retry = () => {
    setState({ status: 'checking', me: null, error: null });
    refresh();
  };
  /* 신청을 보내면 서버가 돌려준 신청으로 바로 대기 화면을 보인다 */
  const applied = (request) => setState({ status: 'access', me: { status: request?.status ?? 'PENDING', member: false, request }, error: null });
  return { ...state, refreshing, refresh, retry, applied };
}

export function App() {
  const { accessToken, checking, isLoggedIn, loginStalled, loginUnverified, retryLogin, api, logout, expire } = useAuthSession(GATEWAY_URL);
  const { mode, setMode } = useThemePreference({ accessToken, api });
  const membership = useMembership(api, accessToken);
  const location = useLocation();
  const { path } = location;
  const route = parseRoute(path);
  const reviews = useMemo(() => reviewApi(api), [api]);
  const access = useMemo(() => accessApi(api), [api]);
  const desktop = useMemo(() => desktopApi(api), [api]);
  const [showWithdrawal, setShowWithdrawal] = useState(false);
  const isAdmin = hasRole(accessToken, 'ADMIN');

  /* 관리자 화면에서 자기 신청을 승인하고 돌아오면 정회원 확인을 다시 한다 */
  const lastRoute = useRef(route.name);
  const { refresh, status: memberStatus } = membership;
  useEffect(() => {
    const was = lastRoute.current;
    lastRoute.current = route.name;
    if (isAdminRoute(was) && !isAdminRoute(route.name) && memberStatus !== 'member' && memberStatus !== 'checking') refresh();
  }, [route.name, memberStatus, refresh]);

  /*
   * 정회원 확인이 끝나 게이트웨이를 지난 것을 안 뒤에만 서비스 이름(헤더·제목)을 보인다: 정회원·신청 화면,
   * 또는 관리자가 관리자 화면을 열고 확인이 막힘 없이 끝났을 때(가입 전·확인 실패여도 관리자 화면은 연다).
   * 게이트웨이는 목록 밖이면 ADMIN에게도 404를 주므로 관리자도 확인이 끝날 때까지 기다린다.
   */
  const settled = membership.status !== 'checking' && membership.status !== 'notFound';
  const revealed = membership.status === 'member' || membership.status === 'access' || (isAdmin && isAdminRoute(route.name) && settled);
  useEffect(() => {
    if (!revealed) return undefined;
    const before = document.title;
    document.title = SERVICE_NAME;
    return () => { document.title = before; };
  }, [revealed]);

  if (checking || !isLoggedIn) {
    const goLogin = () => redirectToLogin(AUTH_UI_URL, window.location.origin + window.location.pathname + window.location.search + window.location.hash);
    return <LoginRequired checking={checking} stalled={loginStalled} unverified={loginUnverified} onRetry={retryLogin} onLogin={goLogin} />;
  }

  /* 허용 목록 밖 사용자: 서비스 이름·관리 메뉴·다른 API 없이 없는 페이지만. 관리자 주소에서도 같다 */
  if (membership.status === 'notFound') return <NotFoundPage onLogout={logout} />;

  /* 확인 중·확인 실패: 서비스 이름 없이 가운데 안내만 */
  if (!revealed) {
    if (membership.status === 'error' || membership.status === 'joinError') {
      return (
        <main className="bare-page">
          <Notice action={(
            <button type="button" className="btn btn-secondary" disabled={membership.refreshing} onClick={membership.retry}>다시 시도</button>
          )}>
            {membership.status === 'joinError' ? '승인은 됐는데 등록에 실패했어요.' : '불러오지 못했어요.'} {errorText(membership.error)}
          </Notice>
          <LogoutButton onLogout={logout} />
        </main>
      );
    }
    return (
      <main className="bare-page" aria-busy="true">
        <ProgressBar label="불러오는 중" placement="inline" />
        <p className="muted">불러오고 있어요…</p>
      </main>
    );
  }

  const ctx = { reviews, accessToken };
  let body;
  if (route.name === 'adminAccess') {
    body = <AdminAccess api={api} isAdmin={isAdmin} />;
  } else if (route.name === 'adminConcepts') {
    body = <AdminConcepts api={api} isAdmin={isAdmin} />;
  } else if (route.name === 'adminSponsorTemplates') {
    body = <AdminSponsorTemplates api={api} isAdmin={isAdmin} />;
  } else if (route.name === 'adminStyleGuide') {
    body = <AdminStyleGuide api={api} isAdmin={isAdmin} />;
  } else if (membership.status === 'access') {
    body = (
      <AccessGate me={membership.me} access={access} refreshing={membership.refreshing}
                  onApplied={membership.applied} onRecheck={membership.refresh} />
    );
  } else if (route.name === 'autopost') {
    body = <AutopostPage desktop={desktop} accessToken={accessToken} />;
  } else if (route.name === 'new') {
    body = <ReviewWorkspace key="new"><ReviewPage location={location} {...ctx} /></ReviewWorkspace>;
  } else if (route.name === 'review') {
    body = <ReviewWorkspace key={route.id} reviewId={route.id}><ReviewPage reviewId={route.id} location={location} {...ctx} /></ReviewWorkspace>;
  } else if (route.name === 'draft') {
    /* 리뷰 화면과 같은 key라 둘 사이를 옮겨도 메뉴는 그대로 남는다 */
    body = (
      <ReviewWorkspace key={route.id} reviewId={route.id} version={route.version}>
        <DraftPage key={route.version} reviewId={route.id} version={route.version} {...ctx} />
      </ReviewWorkspace>
    );
  } else {
    body = <ReviewList {...ctx} />;
  }

  return (
    <div className="app-layout">
      <AppHeader
        logo="Y"
        serviceName={SERVICE_NAME}
        activeService="yuunnmy"
        onBrandClick={() => navigate('/')}
        moreChildren={<ThemeModeControl mode={mode} onChange={setMode} />}
        moreActions={[
          /* 데스크톱 앱 내려받기는 정회원만(서버도 SERVICE_MEMBER) */
          ...(membership.status === 'member' ? [{ key: 'autopost', label: '오토 포스팅', onClick: () => navigate(AUTOPOST_PATH) }] : []),
          ...(isAdmin ? [
            { key: 'admin-concepts', label: '컨셉 관리', onClick: () => navigate(ADMIN_CONCEPTS_PATH) },
            { key: 'admin-sponsor-templates', label: '협찬 템플릿', onClick: () => navigate(ADMIN_SPONSOR_TEMPLATES_PATH) },
            { key: 'admin-style-guide', label: '말투 가이드', onClick: () => navigate(ADMIN_STYLE_GUIDE_PATH) },
            { key: 'admin-access', label: '사용 신청 관리', onClick: () => navigate(ADMIN_ACCESS_PATH) },
          ] : []),
          { key: 'logout', label: '로그아웃', onClick: logout },
          { key: 'withdraw', label: '회원 탈퇴', onClick: () => setShowWithdrawal(true) },
        ]}
      />
      {showWithdrawal && (
        <WithdrawalDialog api={api} onClose={() => setShowWithdrawal(false)}
                          onWithdrawn={() => { setShowWithdrawal(false); expire(); }} />
      )}
      <main className="app-main">{body}</main>
    </div>
  );
}
