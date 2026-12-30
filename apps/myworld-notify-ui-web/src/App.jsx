/**
 * @파일명 : App
 * @설명 : 알림 화면의 뼈대. 로그인 세션(useAuthSession, 없으면 로그인 화면으로. 가입 절차는 없다), 계정 테마, 공통 헤더,
 *        왼쪽 방 목록(GET /rooms)과 오른쪽 방 화면(/rooms/<service>). 폰 폭에서는 한 번에 한 칸만 보인다(index.css).
 *        실시간 연결(useNotifyStream)을 하나 열어 새 알림과 안 읽은 수를 바로 반영하고, 안 읽은 수를 탭 제목에 붙인다.
 *        연결이 끊겨 있는 동안만 30초마다와 창에 포커스가 돌아올 때 방 목록을 다시 읽고, 끊긴 것을 머리 아래에 작게 보인다.
 *        제목은 화면에 안 보이는 h1 "알림" 하나, 두 칸의 제목이 h2, 날짜가 h3다(폰 폭에서 한 칸이 숨어도 h1이 남는다).
 */
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { AppHeader, LoginRequired, ThemeModeControl, WithdrawalDialog, redirectToLogin, useAuthSession, useThemePreference } from '@myworld/ui-common';
import { AUTH_UI_URL, GATEWAY_URL, SERVICE_URLS, notifyApi } from './api.js';
import { createAnnounceGate } from './lib/arrivals.js';
import { applyNotification, applyUnread } from './lib/live.js';
import { APP_NAME, documentTitle, parseRoute, unreadAnnouncement } from './lib/rooms.js';
import { RECONNECTED_TEXT, needsPolling, streamNotice, trackReconnect } from './lib/stream.js';
import { navigate, useLocation } from './router.jsx';
import { useAnnouncer } from './useAnnouncer.js';
import { useAutoRefresh } from './useAutoRefresh.js';
import { useNotifyStream } from './useNotifyStream.js';
import { RoomList } from './components/RoomList.jsx';
import { RoomView } from './components/RoomView.jsx';
import { WindowsAppLink } from './components/WindowsAppLink.jsx';

/*
 * 방 목록. 다시 읽기가 실패해도 이미 보이던 목록은 남기고 error만 채운다.
 * 실시간 연결이 살아 있는 동안은 스트림 이벤트로 고치고(lib/live.js), 붙었을 때와 reset에만 다시 읽는다.
 */
function useRooms(notify, enabled, stream, gate) {
  const [state, setState] = useState({ status: 'loading', data: null, error: null });
  const seq = useRef(0);
  /* 지금 목록. 스트림 이벤트가 연달아 올 때 앞 이벤트의 결과 위에 바로 이어 고치려고 state와 따로 둔다 */
  const current = useRef(null);
  /* 읽는 중에 스트림 이벤트가 왔으면, 그 이벤트보다 옛 응답이 덮어썼을 수 있어 한 번 더 읽는다 */
  const loading = useRef(0);
  const overtaken = useRef(false);

  const reload = useCallback(async () => {
    const mine = ++seq.current;
    loading.current += 1;
    try {
      const data = await notify.rooms();
      if (mine !== seq.current) return;
      gate.mark(data);
      current.current = data;
      setState({ status: 'ready', data, error: null });
    } catch (error) {
      if (mine === seq.current) setState((prev) => (prev.data ? { ...prev, error } : { status: 'error', data: null, error }));
    } finally {
      loading.current -= 1;
      if (loading.current === 0 && overtaken.current) {
        overtaken.current = false;
        reload();
      }
    }
  }, [notify, gate]);

  /* 로그아웃하거나 계정이 바뀌면 알림말의 기억을 비운다. 그 전에 보낸 읽기의 응답은 버려 새 기준이 되지 않게 한다 */
  useEffect(() => {
    if (enabled) return;
    seq.current += 1;
    gate.reset();
  }, [enabled, gate]);

  useAutoRefresh(reload, { enabled, polling: needsPolling(stream.status) });

  const { subscribe } = stream;
  useEffect(() => subscribe((message) => {
    const put = (data) => {
      if (data === current.current) return;
      current.current = data;
      setState((prev) => ({ ...prev, data }));
    };
    if (message.type === 'open' || message.type === 'reset') {
      reload();
      return;
    }
    if (loading.current > 0) overtaken.current = true;
    if (message.type === 'notification') {
      put(applyNotification(current.current, message.item));
    } else if (message.type === 'unread') {
      const next = applyUnread(current.current, message.unread);
      put(next.data);
      /* 목록에 없는 방이 생겼다. 마지막 알림을 모르니 다시 읽는다 */
      if (next.stale) reload();
    }
  }), [subscribe, reload]);

  const retry = useCallback(() => {
    setState((prev) => (prev.data ? prev : { status: 'loading', data: null, error: null }));
    reload();
  }, [reload]);

  return { ...state, reload, retry };
}

export function App() {
  const { accessToken, checking, isLoggedIn, loginStalled, loginUnverified, retryLogin, api, refresh, logout, expire } = useAuthSession(GATEWAY_URL);
  const { mode, setMode } = useThemePreference({ accessToken, api });
  const notify = useMemo(() => notifyApi(api), [api]);
  const stream = useNotifyStream({ gatewayUrl: GATEWAY_URL, enabled: isLoggedIn, accessToken, refresh });
  const [gate] = useState(createAnnounceGate);
  const rooms = useRooms(notify, isLoggedIn, stream, gate);
  const { text: announcement, announce, notify: announceNotification } = useAnnouncer();
  const { path } = useLocation();
  const route = parseRoute(path);
  const [showWithdrawal, setShowWithdrawal] = useState(false);

  const unreadCount = rooms.data?.unreadCount;
  useEffect(() => { document.title = documentTitle(unreadCount); }, [unreadCount]);

  /* 스트림으로 온 새 알림은 모아서 한 문장으로 알린다. 다시 붙을 때 한 번 더 온 알림은 알리지 않는다(lib/arrivals.js) */
  const { subscribe } = stream;
  useEffect(() => subscribe((message) => {
    if (message.type === 'notification' && gate.admit(message.item)) announceNotification(message.item);
  }), [subscribe, announceNotification, gate]);

  /* 연결이 끊겨 다시 읽기로 알게 된 새 알림은 안 읽은 수가 늘었을 때만 알린다(연결이 살아 있으면 위에서 이미 알렸다) */
  const polling = needsPolling(stream.status);
  const pollingRef = useRef(polling);
  pollingRef.current = polling;
  const lastUnread = useRef(null);
  useEffect(() => {
    if (!Number.isInteger(unreadCount)) return;
    if (pollingRef.current) announce(unreadAnnouncement(lastUnread.current, unreadCount));
    lastUnread.current = unreadCount;
  }, [unreadCount, announce]);

  /* 끊겨 보이던 연결이 다시 붙으면 한 번 알린다. 처음 붙은 것과 조용히 다시 붙은 것은 알리지 않는다(lib/stream.js trackReconnect) */
  const streamDown = useRef(false);
  useEffect(() => {
    const next = trackReconnect(streamDown.current, stream.status);
    streamDown.current = next.down;
    if (next.announce) announce(RECONNECTED_TEXT);
  }, [stream.status, announce]);

  /* 폰 폭에서 방 화면을 나오면 포커스를 방금 보던 방(없으면 목록 제목)으로 돌린다 */
  const listRef = useRef(null);
  const lastService = useRef(route.name === 'room' ? route.service : null);
  useEffect(() => {
    const was = lastService.current;
    lastService.current = route.name === 'room' ? route.service : null;
    if (route.name !== 'list' || !was) return;
    const pane = listRef.current;
    (pane?.querySelector(`[data-service="${was}"]`) ?? pane?.querySelector('#room-list-title'))?.focus();
  }, [route.name, route.service]);

  /* "다시 연결"은 누르자마자 사라진다. 그 전에 포커스를 지금 보이는 칸의 제목으로 옮기고 결과를 한 번 알린다 */
  const { restart } = stream;
  const inRoom = route.name === 'room';
  const retryStream = useCallback(() => {
    document.getElementById(inRoom ? 'room-title' : 'room-list-title')?.focus();
    announce('다시 연결하는 중이에요.');
    restart();
  }, [inRoom, announce, restart]);

  if (checking || !isLoggedIn) {
    const returnTo = window.location.origin + window.location.pathname + window.location.search;
    return <LoginRequired checking={checking} stalled={loginStalled} unverified={loginUnverified} onRetry={retryLogin} onLogin={() => redirectToLogin(AUTH_UI_URL, returnTo)} />;
  }

  const notice = streamNotice(stream.status);

  return (
    <div className="app-layout">
      <AppHeader
        logo="N"
        serviceName={APP_NAME}
        activeService="notify"
        onBrandClick={() => navigate('/')}
        moreChildren={(
          <div className="more-settings">
            <ThemeModeControl mode={mode} onChange={setMode} />
            <WindowsAppLink />
          </div>
        )}
        moreActions={[
          { key: 'logout', label: '로그아웃', onClick: logout },
          { key: 'withdraw', label: '회원 탈퇴', onClick: () => setShowWithdrawal(true) },
        ]}
      />
      {showWithdrawal && (
        <WithdrawalDialog api={api} onClose={() => setShowWithdrawal(false)}
                          onWithdrawn={() => { setShowWithdrawal(false); expire(); }} />
      )}
      <div className={`stream-status${notice ? ' stream-status-on' : ''}`}>
        <p className="stream-status-text" role="status">{notice?.text}</p>
        {notice?.canRetry && <button type="button" className="btn btn-secondary btn-small" onClick={retryStream}>다시 연결</button>}
      </div>
      <main className="messenger" data-view={route.name}>
        <h1 className="visually-hidden">{APP_NAME}</h1>
        <RoomList ref={listRef} rooms={rooms} activeService={route.name === 'room' ? route.service : null} />
        {route.name === 'room' ? (
          <RoomView key={route.service} notify={notify} service={route.service} serviceUrls={SERVICE_URLS} stream={stream} announce={announce}
                    onChanged={rooms.reload} />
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
