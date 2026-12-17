/**
 * @파일명 : App
 * @설명 : yuunnmy 블로그 리뷰 화면의 뼈대. 로그인 세션(useAuthSession, 없으면 로그인 화면으로), 계정 테마,
 *        공통 헤더, 정회원 확인(처음 열 때 status → 아니면 join 한 번), 주소별 화면.
 *        join이 403이면(게이트웨이 접근 제한) 초대 안내만 보이고 다른 API는 부르지 않는다.
 */
import { useEffect, useMemo, useRef, useState } from 'react';
import {
  AppHeader, ProgressBar, ThemeModeControl, WithdrawalDialog, redirectToLogin, useAuthSession, useThemePreference,
} from '@myworld/ui-common';
import { AUTH_UI_URL, GATEWAY_URL, membershipApi, reviewApi } from './api.js';
import { parseRoute } from './lib/review.js';
import { errorText } from './lib/messages.js';
import { navigate, useLocation } from './router.jsx';
import { Notice } from './components/Notice.jsx';
import { ReviewList } from './components/ReviewList.jsx';
import { ReviewPage } from './components/ReviewPage.jsx';
import { DraftPage } from './components/DraftPage.jsx';

/* 'checking' | 'member' | 'denied' | 'error' */
function useMembership(api, accessToken) {
  const [state, setState] = useState({ status: 'checking', error: null });
  const started = useRef(false);
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    if (!accessToken || started.current) return;
    started.current = true;
    const membership = membershipApi(api);
    (async () => {
      try {
        const member = await membership.status();
        if (!member) {
          try {
            await membership.join();
          } catch (e) {
            /* 다른 탭이 먼저 가입했으면 이미 정회원이다 */
            if (e?.code !== 'COMMON105') throw e;
          }
        }
        setState({ status: 'member', error: null });
      } catch (e) {
        setState({ status: e?.status === 403 ? 'denied' : 'error', error: e });
      }
    })();
  }, [api, accessToken, attempt]);

  const retry = () => {
    started.current = false;
    setState({ status: 'checking', error: null });
    setAttempt((n) => n + 1);
  };
  return { ...state, retry };
}

export function App() {
  const { accessToken, checking, isLoggedIn, api, logout, expire } = useAuthSession(GATEWAY_URL);
  const { mode, setMode } = useThemePreference({ accessToken, api });
  const membership = useMembership(api, accessToken);
  const { path } = useLocation();
  const route = parseRoute(path);
  const reviews = useMemo(() => reviewApi(api), [api]);
  const [showWithdrawal, setShowWithdrawal] = useState(false);

  if (checking) return null;
  if (!isLoggedIn) {
    redirectToLogin(AUTH_UI_URL, window.location.origin + window.location.pathname + window.location.search);
    return null;
  }

  const ctx = { reviews, accessToken };
  let body;
  if (membership.status === 'checking') {
    body = <section className="card card-loading"><ProgressBar label="정회원 확인 중" /><p className="muted">확인하고 있어요…</p></section>;
  } else if (membership.status === 'denied') {
    body = (
      <section className="card">
        <h1 className="page-title">리뷰 노트</h1>
        <p>이 서비스는 초대된 사람만 쓸 수 있어요.</p>
        <p className="muted">초대를 받았는데 이 안내가 보이면 관리자에게 알려 주세요.</p>
      </section>
    );
  } else if (membership.status === 'error') {
    body = (
      <section className="card">
        <Notice action={<button type="button" className="btn btn-secondary" onClick={membership.retry}>다시 시도</button>}>
          정회원 확인에 실패했어요. {errorText(membership.error)}
        </Notice>
      </section>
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
