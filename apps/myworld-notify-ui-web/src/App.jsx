/**
 * @파일명 : App
 * @설명 : 알림 화면의 뼈대. 로그인 세션(useAuthSession, 없으면 로그인 화면으로. 가입 절차는 없다), 계정 테마, 공통 헤더,
 *        왼쪽 방 목록(GET /rooms)과 오른쪽 방 화면(/rooms/<service>). 폰 폭에서는 한 번에 한 칸만 보인다(index.css).
 *        방 목록은 30초마다와 창에 포커스가 돌아올 때 다시 읽고, 안 읽은 수를 탭 제목에 붙인다.
 */
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { AppHeader, LoginRequired, ThemeModeControl, WithdrawalDialog, redirectToLogin, useAuthSession, useThemePreference } from '@myworld/ui-common';
import { AUTH_UI_URL, GATEWAY_URL, SERVICE_URLS, notifyApi } from './api.js';
import { APP_NAME, documentTitle, parseRoute, unreadAnnouncement } from './lib/rooms.js';
import { navigate, useLocation } from './router.jsx';
import { useAutoRefresh } from './useAutoRefresh.js';
import { RoomList } from './components/RoomList.jsx';
import { RoomView } from './components/RoomView.jsx';

/* 방 목록. 다시 읽기가 실패해도 이미 보이던 목록은 남기고 error만 채운다 */
function useRooms(notify, enabled) {
  const [state, setState] = useState({ status: 'loading', data: null, error: null });
  const seq = useRef(0);

  const reload = useCallback(async () => {
    const mine = ++seq.current;
    try {
      const data = await notify.rooms();
      if (mine === seq.current) setState({ status: 'ready', data, error: null });
    } catch (error) {
      if (mine === seq.current) setState((prev) => (prev.data ? { ...prev, error } : { status: 'error', data: null, error }));
    }
  }, [notify]);

  useAutoRefresh(reload, enabled);

  const retry = useCallback(() => {
    setState((prev) => (prev.data ? prev : { status: 'loading', data: null, error: null }));
    reload();
  }, [reload]);

  return { ...state, reload, retry };
}

export function App() {
  const { accessToken, checking, isLoggedIn, loginStalled, api, logout, expire } = useAuthSession(GATEWAY_URL);
  const { mode, setMode } = useThemePreference({ accessToken, api });
  const notify = useMemo(() => notifyApi(api), [api]);
  const rooms = useRooms(notify, isLoggedIn);
  const { path } = useLocation();
  const route = parseRoute(path);
  const [showWithdrawal, setShowWithdrawal] = useState(false);

  const unreadCount = rooms.data?.unreadCount;
  useEffect(() => { document.title = documentTitle(unreadCount); }, [unreadCount]);

  /* 안 읽은 수가 늘었을 때만 화면 읽기 프로그램에 알린다 */
  const [announcement, setAnnouncement] = useState('');
  const lastUnread = useRef(null);
  useEffect(() => {
    if (!Number.isInteger(unreadCount)) return;
    setAnnouncement(unreadAnnouncement(lastUnread.current, unreadCount));
    lastUnread.current = unreadCount;
  }, [unreadCount]);

  /* 폰 폭에서 방 화면을 나오면 포커스를 방금 보던 방(없으면 목록 제목)으로 돌린다 */
  const listRef = useRef(null);
  const lastService = useRef(route.name === 'room' ? route.service : null);
  useEffect(() => {
    const was = lastService.current;
    lastService.current = route.name === 'room' ? route.service : null;
    if (route.name !== 'list' || !was) return;
    const pane = listRef.current;
    (pane?.querySelector(`[data-service="${was}"]`) ?? pane?.querySelector('h1'))?.focus();
  }, [route.name, route.service]);

  if (checking || !isLoggedIn) {
    const returnTo = window.location.origin + window.location.pathname + window.location.search;
    return <LoginRequired checking={checking} stalled={loginStalled} onLogin={() => redirectToLogin(AUTH_UI_URL, returnTo)} />;
  }

  return (
    <div className="app-layout">
      <AppHeader
        logo="N"
        serviceName={APP_NAME}
        activeService="notify"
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
      <main className="messenger" data-view={route.name}>
        <RoomList ref={listRef} rooms={rooms} activeService={route.name === 'room' ? route.service : null} />
        {route.name === 'room' ? (
          <RoomView key={route.service} notify={notify} service={route.service} serviceUrls={SERVICE_URLS} onChanged={rooms.reload} />
        ) : (
          <section className="room-pane room-placeholder" aria-label="알림 목록">
            <p className="muted">방을 고르면 알림이 여기에 보여요.</p>
          </section>
        )}
      </main>
      <p className="visually-hidden" role="status">{announcement}</p>
    </div>
  );
}
