/**
 * @파일명 : App
 * @설명 : yuunnmy 블로그 리뷰 화면의 뼈대. 로그인 세션(useAuthSession, 없으면 로그인 화면으로), 계정 테마,
 *        공통 헤더, 정회원 확인과 사용 신청(status → 아니면 access/requests/me), 주소별 화면.
 *        status나 requests/me를 게이트웨이가 막으면(허용 목록 밖: 403 COMMON403 또는 404) 서비스 이름·메뉴 없이
 *        "페이지를 찾을 수 없어요"와 로그아웃만 보이고 다른 API는 부르지 않는다.
 *        /admin/access(관리자 사용 신청 관리)는 정회원 확인과 상관없이 연다. 관리자가 자기 신청을 승인할 수 있게.
 */
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  AppHeader, ProgressBar, ThemeModeControl, WithdrawalDialog, hasRole, redirectToLogin, useAuthSession, useThemePreference,
} from '@myworld/ui-common';
import { AUTH_UI_URL, GATEWAY_URL, accessApi, membershipApi, reviewApi } from './api.js';
import { accessView, isGatewayBlocked } from './lib/access.js';
import { ADMIN_ACCESS_PATH, parseRoute } from './lib/review.js';
import { errorText } from './lib/messages.js';
import { navigate, useLocation } from './router.jsx';
import { AccessGate } from './components/AccessGate.jsx';
import { AdminAccess } from './components/AdminAccess.jsx';
import { NotFoundPage } from './components/NotFoundPage.jsx';
import { Notice } from './components/Notice.jsx';
import { ReviewList } from './components/ReviewList.jsx';
import { ReviewPage } from './components/ReviewPage.jsx';
import { DraftPage } from './components/DraftPage.jsx';

/*
 * 정회원 확인 한 번. 돌려주는 status:
 *   'member'    정회원
 *   'access'    정회원이 아니다. me(access/requests/me)로 신청 화면을 고른다
 *   'joinError' 승인됐는데 가입(join)이 실패했다
 *   'notFound'  게이트웨이가 막았다(허용 목록 밖, 403 COMMON403·404). 없는 페이지처럼 보이고 다른 API를 부르지 않는다
 *   'error'     그 밖의 실패(서비스 쪽 403 ACCESS003·COMMON109 등도 여기)
 * 처음 열 때 join을 먼저 부르지 않는다. 승인 없이는 403 ACCESS003이다.
 */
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
  const { accessToken, checking, isLoggedIn, api, logout, expire } = useAuthSession(GATEWAY_URL);
  const { mode, setMode } = useThemePreference({ accessToken, api });
  const membership = useMembership(api, accessToken);
  const { path } = useLocation();
  const route = parseRoute(path);
  const reviews = useMemo(() => reviewApi(api), [api]);
  const access = useMemo(() => accessApi(api), [api]);
  const [showWithdrawal, setShowWithdrawal] = useState(false);
  const isAdmin = hasRole(accessToken, 'ADMIN');

  /* 관리자 화면에서 자기 신청을 승인하고 돌아오면 정회원 확인을 다시 한다 */
  const lastRoute = useRef(route.name);
  const { refresh, status: memberStatus } = membership;
  useEffect(() => {
    const was = lastRoute.current;
    lastRoute.current = route.name;
    if (was === 'adminAccess' && route.name !== 'adminAccess' && memberStatus !== 'member' && memberStatus !== 'checking') refresh();
  }, [route.name, memberStatus, refresh]);

  if (checking) return null;
  if (!isLoggedIn) {
    redirectToLogin(AUTH_UI_URL, window.location.origin + window.location.pathname + window.location.search);
    return null;
  }

  /* 허용 목록 밖 사용자: 서비스 이름·관리 메뉴·다른 API 없이 없는 페이지만. 관리자 주소에서도 같다 */
  if (membership.status === 'notFound') return <NotFoundPage onLogout={logout} />;

  const ctx = { reviews, accessToken };
  let body;
  if (route.name === 'adminAccess') {
    body = <AdminAccess api={api} isAdmin={isAdmin} />;
  } else if (membership.status === 'checking') {
    body = <section className="card card-loading"><ProgressBar label="정회원 확인 중" /><p className="muted">확인하고 있어요…</p></section>;
  } else if (membership.status === 'error' || membership.status === 'joinError') {
    const what = membership.status === 'joinError' ? '승인은 됐는데 정회원 등록에 실패했어요.' : '정회원 확인에 실패했어요.';
    body = (
      <section className="card">
        <Notice action={(
          <button type="button" className="btn btn-secondary" disabled={membership.refreshing} onClick={membership.retry}>다시 시도</button>
        )}>
          {what} {errorText(membership.error)}
        </Notice>
      </section>
    );
  } else if (membership.status === 'access') {
    body = (
      <AccessGate me={membership.me} access={access} refreshing={membership.refreshing}
                  onApplied={membership.applied} onRecheck={membership.refresh} />
    );
  } else if (route.name === 'new') {
    body = <ReviewPage key="new" {...ctx} />;
  } else if (route.name === 'review') {
    body = <ReviewPage key={route.id} reviewId={route.id} {...ctx} />;
  } else if (route.name === 'draft') {
    body = <DraftPage key={`${route.id}/${route.version}`} reviewId={route.id} version={route.version} {...ctx} />;
  } else {
    body = <ReviewList {...ctx} />;
  }

  return (
    <div className="app-layout">
      <AppHeader
        logo="Y"
        serviceName="리뷰 노트"
        activeService="yuunnmy"
        onBrandClick={() => navigate('/')}
        moreChildren={<ThemeModeControl mode={mode} onChange={setMode} />}
        moreActions={[
          ...(isAdmin ? [{ key: 'admin-access', label: '사용 신청 관리', onClick: () => navigate(ADMIN_ACCESS_PATH) }] : []),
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
