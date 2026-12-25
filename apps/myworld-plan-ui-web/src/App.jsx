/**
 * @작성자 : jaemin.shin
 * @파일명 : App
 * @작성일 : 2026-07-03
 * @설명 : myworld 공유 캘린더(TODO) — TimeTree 벤치마킹 월간 캘린더 대시보드
 */
import React, { useState, useEffect, useCallback, useId, useLayoutEffect, useMemo, useRef } from 'react';
import { flushSync } from 'react-dom';
import { AppHeader, AuthorizedImage, DatePicker, FOCUSABLE, LoginRequired, OnboardingGuide, ProgressBar, SegmentedControl, ThemeColorPicker, ThemeModeControl, closeUnlessBusy, useAccentColor, useThemePreference, useAuthSession, WithdrawalDialog, darkenHex, decodeJwtPayload, pad2, redirectToLogin, resolveAccentColor } from '@myworld/ui-common';
import { createSingleFlight, loadKakaoSdk, shareInviteViaKakao } from './kakaoSdk.js';
import { compareDayEvents, eventTimeLabel, formatEventTime, isBarEvent, useCompactLayout } from './eventDisplay.js';
import { displayName, mergeDayCovers, monthGridRange, replaceDayCover } from './dayPhotos.js';
import { DayPhotoSheet } from './DayPhotoSheet.jsx';
import PlanModal from './PlanModal.jsx';
import DayDetailSheet from './DayDetailSheet.jsx';
import { dropdownPlacement } from './dropdownPlacement.js';
import { eventReturnTarget, focusLost } from './eventFocus.js';

const GATEWAY_URL = import.meta.env.VITE_GATEWAY_URL ?? 'http://localhost:8080';
const AUTH_UI_URL = import.meta.env.VITE_AUTH_UI_URL ?? 'http://localhost:5173';
const PLAN_PATH   = '/api/v1/plan';
const KAKAO_JS_KEY = import.meta.env.VITE_KAKAO_JS_KEY ?? '';

const CALENDAR_COLORS = ['#3172E0', '#2F9E44', '#E03131', '#6741D9', '#E67700', '#0CA678', '#F06595', '#495057'];

/* 온보딩 가이드 — 실제 화면 흐름 순서대로. 대상이 없는 단계(빈 상태 등)는 자동으로 건너뜀 */
const PLAN_TOUR_STEPS = [
  {
    selector: '[data-tour="new-event"]',
    title: '새 일정 만들기',
    description: '이 버튼을 누르면 오늘 날짜로 새 일정을 바로 만들 수 있어요.',
  },
  {
    selector: '[data-tour="calendar-grid"]',
    title: '원하는 날짜 클릭',
    description: '달력의 아무 날짜나 클릭해도 그 날짜로 새 일정이 만들어져요.',
  },
  {
    selector: '[data-tour="calendar-nav"]',
    title: '월 이동',
    description: '화살표로 이전/다음 달로 이동하고, "오늘" 버튼으로 바로 돌아올 수 있어요.',
  },
  {
    selector: '[data-tour="add-calendar"]',
    openSelector: '[aria-label="캘린더 옵션"]',
    title: '캘린더 공유',
    description: '이 버튼으로 새 캘린더를 만들거나, 받은 초대 코드로 참여할 수 있어요.',
  },
];
const WEEKDAY_LABELS  = ['일', '월', '화', '수', '목', '금', '토'];

/* 가임기/배란일 계산 로직(PeriodService)은 그대로 두고 화면 표시만 임시로 끔 */
const SHOW_FERTILE_OVULATION = false;

const PERIOD_ALGORITHM_TEXT =
  '최근 N주기(기본 6, 설정에서 조정 가능) 간격의 평균으로 다음 Pink 예정일을 예측해요 (21~45일로 제한).\n\n' +
  '배란일 = 다음 Pink 예정일 - 14일로 역산하고, 가임기는 배란일 앞 5일 ~ 뒤 1일로 표시돼요.\n\n' +
  '"고정값 사용"으로 전환하면 평균 대신 직접 입력한 주기 길이를 항상 사용해요. Pink 기간 길이 평균은 어느 모드든 최근 N주기 확정 기록으로 계산돼요.';

/* 화살표를 폰트 글리프(‹›) 대신 SVG로 그려 기기/폰트에 상관없이 동일하게 렌더링 */
function ChevronIcon({ direction = 'left' }) {
  const points = direction === 'left' ? '15 18 9 12 15 6'
    : direction === 'right' ? '9 18 15 12 9 6'
    : '6 9 12 15 18 9'; /* down */
  return (
    <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.4" strokeLinecap="round" strokeLinejoin="round">
      <polyline points={points} />
    </svg>
  );
}

/* ── 더하기 아이콘 (휴대폰 월 이동 줄의 새 일정 버튼) ── */
function PlusIcon() {
  return (
    <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.4" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <line x1="12" y1="5" x2="12" y2="19" />
      <line x1="5" y1="12" x2="19" y2="12" />
    </svg>
  );
}

/* ── 알림 벨 아이콘 (이모지 대신 다른 아이콘들과 통일된 stroke 스타일로) ── */
function BellIcon() {
  return (
    <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.1" strokeLinecap="round" strokeLinejoin="round">
      <path d="M18 8a6 6 0 1 0-12 0c0 7-3 9-3 9h18s-3-2-3-9" />
      <path d="M13.73 21a2 2 0 0 1-3.46 0" />
    </svg>
  );
}

/* ── 사진 아이콘 (월 칸의 사진 보기 버튼) ── */
function PhotoIcon() {
  return (
    <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <rect x="3" y="5" width="18" height="14" rx="2" />
      <circle cx="9" cy="10" r="1.6" />
      <path d="M21 16l-5-5-9 8" />
    </svg>
  );
}

/* ── 날짜 유틸 ── */
const dateKey = (d) => `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`;
const isSameDay = (a, b) => dateKey(a) === dateKey(b);
/* "YYYY-MM-DD" → "M/D" - 공유 생리 칩에 기간을 한 줄로 압축해서 보여주기 위함 */
const shortDate = (dateStr) => { const [, m, d] = dateStr.split('-'); return `${parseInt(m, 10)}/${parseInt(d, 10)}`; };

/* datetime-local(<input>) 값 ↔ 서버 LocalDateTime 문자열 상호 변환 (초 단위 보정).
   서버에서 그대로 내려온 값(수정 모달 초기값 등)은 이미 초까지 포함돼 있을 수 있어 중복 부착을 막는다 */
const toServerValue = (inputVal) => {
  if (!inputVal) return null;
  const colonCount = (inputVal.match(/:/g) || []).length;
  return colonCount >= 2 ? inputVal : `${inputVal}:00`;
};

/* "YYYY-MM-DD[THH:mm]" 로컬 문자열 ↔ Date 객체 상호 변환 (UTC 파싱 오차 방지 위해 직접 조립) */
function stringToDate(s) {
  if (!s) return null;
  const [datePart, timePart] = s.split('T');
  const [y, m, d] = datePart.split('-').map(Number);
  if (timePart) {
    const [hh, mi] = timePart.split(':').map(Number);
    return new Date(y, m - 1, d, hh, mi);
  }
  return new Date(y, m - 1, d);
}
function dateToString(date, mode) {
  if (!date) return '';
  const y = date.getFullYear(), m = pad2(date.getMonth() + 1), d = pad2(date.getDate());
  if (mode === 'date') return `${y}-${m}-${d}`;
  return `${y}-${m}-${d}T${pad2(date.getHours())}:${pad2(date.getMinutes())}`;
}

function buildMonthGrid(year, month) {
  const first = new Date(year, month, 1);
  const gridStart = new Date(first);
  gridStart.setDate(first.getDate() - first.getDay());

  const days = [];
  for (let i = 0; i < 42; i++) {
    const d = new Date(gridStart);
    d.setDate(gridStart.getDate() + i);
    days.push(d);
  }
  return days;
}

/* ── API 헬퍼 — 공용 클라이언트(useAuthSession의 api)에 plan 경로만 붙인다.
   성공이면 data, 실패면 ApiError(message = 서버 detail). 401은 silent 재발급 후 1회 재시도 ── */
function usePlanApi(api) {
  return useCallback((path, options = {}) => api.request(`${PLAN_PATH}${path}`, options), [api]);
}

/* ── iOS 스타일 토글 스위치 ── */
function ToggleRow({ label, checked, onChange }) {
  return (
    <label className="toggle-row">
      <span className="toggle-row-label">{label}</span>
      <span className="toggle-switch">
        <input type="checkbox" checked={checked} onChange={onChange} />
        <span className="toggle-switch-track"><span className="toggle-switch-thumb" /></span>
      </span>
    </label>
  );
}

/* VAPID 공개키(base64url) -> pushManager.subscribe에 필요한 Uint8Array 변환 */
function urlBase64ToUint8Array(base64String) {
  const padding = '='.repeat((4 - (base64String.length % 4)) % 4);
  const base64 = (base64String + padding).replace(/-/g, '+').replace(/_/g, '/');
  const rawData = window.atob(base64);
  const outputArray = new Uint8Array(rawData.length);
  for (let i = 0; i < rawData.length; i++) outputArray[i] = rawData.charCodeAt(i);
  return outputArray;
}

/* ── 헤더 알림 벨 - 마감일 알림 목록 + 브라우저 푸시 구독 켜기. plan 앱 헤더에만 붙는다(AppHeader 자체는 안 건드림) ── */
function NotificationBell({ api }) {
  const [open, setOpen] = useState(false);
  const [notifications, setNotifications] = useState([]);
  const [unreadCount, setUnreadCount] = useState(0);
  const [permission, setPermission] = useState(typeof Notification !== 'undefined' ? Notification.permission : 'unsupported');
  const [hasSubscription, setHasSubscription] = useState(null); /* null=확인 전, true/false - 브라우저 알림 "권한"과는 별개로 실제 구독 존재 여부를 따로 추적 */
  const [subscribing, setSubscribing] = useState(false);
  const rootRef = useRef(null);
  const bellBtnRef = useRef(null);

  /* 권한(Notification.permission)은 한 번 허용하면 영구히 'granted'로 남아서, 그것만 보고 버튼을 숨기면
     "권한은 있는데 구독은 없는"(예: 재구독 필요) 상태에서 다시 구독할 방법이 없어진다 - 그래서 실제
     pushManager.getSubscription()으로 진짜 구독 여부를 따로 확인한다 */
  useEffect(() => {
    if (!('serviceWorker' in navigator) || !('PushManager' in window)) {
      setHasSubscription(false);
      return;
    }
    navigator.serviceWorker.ready
      .then((registration) => registration.pushManager.getSubscription())
      .then((sub) => setHasSubscription(!!sub))
      .catch(() => setHasSubscription(false));
  }, []);

  const loadUnreadCount = useCallback(async () => {
    try {
      const { count } = await api('/notifications/unread-count');
      setUnreadCount(count);
    } catch { /* 무시 - 배지 갱신 실패는 조용히 넘어감 */ }
  }, [api]);

  useEffect(() => {
    loadUnreadCount();
    const timer = setInterval(loadUnreadCount, 120000); /* 2분마다 폴링 */
    return () => clearInterval(timer);
  }, [loadUnreadCount]);

  /* Escape와 닫기 버튼이 함께 쓴다 - 닫은 뒤 포커스를 벨 버튼으로 돌려 키보드 사용자가 위치를 잃지 않게 한다 */
  const closeAndFocusBell = useCallback(() => {
    setOpen(false);
    bellBtnRef.current?.focus();
  }, []);

  useEffect(() => {
    if (!open) return;
    const handleOutside = (e) => { if (rootRef.current && !rootRef.current.contains(e.target)) setOpen(false); };
    /* capture 단계에서 받고 전파를 멈춰, 패널을 감싼 더보기 메뉴가 같은 Escape로 함께 닫히지 않게 한다 */
    const handleKey = (e) => {
      if (e.key !== 'Escape' || e.isComposing) return;
      e.stopPropagation();
      closeAndFocusBell();
    };
    document.addEventListener('mousedown', handleOutside);
    document.addEventListener('keydown', handleKey, true);
    return () => {
      document.removeEventListener('mousedown', handleOutside);
      document.removeEventListener('keydown', handleKey, true);
    };
  }, [open, closeAndFocusBell]);

  const toggleOpen = async () => {
    const next = !open;
    setOpen(next);
    if (next) {
      try {
        setNotifications(await api('/notifications'));
      } catch { /* 무시 */ }
    }
  };

  const handleClickNotification = async (n) => {
    if (n.readYn === 'Y') return;
    try {
      await api(`/notifications/${n.id}/read`, { method: 'PUT' });
      setNotifications((list) => list.map((x) => (x.id === n.id ? { ...x, readYn: 'Y' } : x)));
      setUnreadCount((c) => Math.max(0, c - 1));
    } catch { /* 무시 */ }
  };

  const markAllRead = async () => {
    try {
      await api('/notifications/read-all', { method: 'PUT' });
      setNotifications((list) => list.map((x) => ({ ...x, readYn: 'Y' })));
      setUnreadCount(0);
    } catch { /* 무시 */ }
  };

  const enablePush = async () => {
    if (!('serviceWorker' in navigator) || !('PushManager' in window) || typeof Notification === 'undefined') {
      window.alert('이 브라우저는 푸시 알림을 지원하지 않아요.');
      return;
    }
    if (Notification.permission === 'denied') {
      window.alert('이 브라우저에서 알림이 차단돼 있어요. 브라우저 설정(사이트 정보 → 알림)에서 직접 허용으로 바꿔주세요.');
      return;
    }
    setSubscribing(true);
    try {
      /* 이미 'granted'였어도 requestPermission()은 그냥 즉시 'granted'를 반환할 뿐이라 다시 불러도 안전 */
      const result = await Notification.requestPermission();
      setPermission(result);
      if (result !== 'granted') return;

      const registration = await navigator.serviceWorker.ready;
      const { publicKey } = await api('/push/public-key');
      if (!publicKey) {
        window.alert('서버에 푸시 설정이 아직 안 돼있어요. 잠시 후 다시 시도해주세요.');
        return;
      }
      const subscription = await registration.pushManager.subscribe({
        userVisibleOnly: true,
        applicationServerKey: urlBase64ToUint8Array(publicKey),
      });
      const json = subscription.toJSON();
      await api('/push/subscribe', {
        method: 'POST',
        body: JSON.stringify({ endpoint: json.endpoint, p256dh: json.keys.p256dh, auth: json.keys.auth }),
      });
      setHasSubscription(true);
      window.alert('브라우저 알림이 켜졌어요. "테스트 알림"으로 확인해보세요.');
    } catch (e) {
      window.alert('알림 켜기에 실패했어요: ' + e.message);
    } finally {
      setSubscribing(false);
    }
  };

  /* 실제 발송 로직(NotificationService.notify)을 그대로 태워 샘플 알림을 즉시 보내본다 - 푸시가 켜져 있으면 진짜 푸시도 옴 */
  const sendTest = async () => {
    try {
      await api('/notifications/test', { method: 'POST' });
      setNotifications(await api('/notifications'));
      loadUnreadCount();
    } catch (e) {
      window.alert('테스트 알림 발송에 실패했어요: ' + e.message);
    }
  };

  return (
    <div className="notif-bell-wrap" ref={rootRef}>
      <button type="button" ref={bellBtnRef} className="app-header-icon-btn notif-bell-btn" onClick={toggleOpen} aria-expanded={open} aria-haspopup="true" aria-label={unreadCount > 0 ? `알림, 읽지 않음 ${unreadCount}개` : '알림'} title="알림">
        <BellIcon />
        {unreadCount > 0 && <span className="notif-bell-badge">{unreadCount > 9 ? '9+' : unreadCount}</span>}
      </button>
      {open && (
        <div className="notif-bell-dropdown">
          <div className="notif-bell-header">
            <span>알림</span>
            <div className="notif-bell-header-actions">
              <button type="button" className="btn-ghost" onClick={sendTest}>테스트 알림</button>
              {notifications.length > 0 && <button type="button" className="btn-ghost" onClick={markAllRead}>모두 읽음</button>}
              <button type="button" className="notif-bell-close" onClick={closeAndFocusBell} aria-label="알림 닫기">✕</button>
            </div>
          </div>
          {permission !== 'unsupported' && hasSubscription === false && (
            <div className="notif-bell-permission">
              <button type="button" className="btn-secondary" onClick={enablePush} disabled={subscribing}>
                {subscribing ? '설정 중...' : '🔔 브라우저 알림 켜기'}
              </button>
            </div>
          )}
          {hasSubscription === true && (
            <p className="notif-bell-subscribed">🔔 브라우저 알림 켜짐</p>
          )}
          <div className="notif-bell-list">
            {notifications.length === 0 && <p className="notif-bell-empty">알림이 없습니다.</p>}
            {notifications.map((n) => (
              <div
                key={n.id}
                className={`notif-bell-item${n.readYn !== 'Y' ? ' unread' : ''}`}
                onClick={() => handleClickNotification(n)}
              >
                <p className="notif-bell-item-title">{n.title}</p>
                <p className="notif-bell-item-body">{n.body}</p>
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}

/* ── 정보 툴팁 - 클릭/탭으로 열고 닫혀 모바일에서도 동작(hover 전용 title 속성 대체) ── */
function InfoTooltip({ text }) {
  const [open, setOpen] = useState(false);
  const rootRef = useRef(null);

  useEffect(() => {
    if (!open) return;
    const handleOutside = (e) => { if (rootRef.current && !rootRef.current.contains(e.target)) setOpen(false); };
    /* preventDefault로 이 Escape는 쓰였다고 알려, 감싼 모달(PlanModal)이 함께 닫히지 않게 한다 */
    const handleEscape = (e) => { if (e.key === 'Escape') { e.preventDefault(); setOpen(false); } };
    document.addEventListener('mousedown', handleOutside);
    document.addEventListener('keydown', handleEscape);
    return () => {
      document.removeEventListener('mousedown', handleOutside);
      document.removeEventListener('keydown', handleEscape);
    };
  }, [open]);

  return (
    <span className="info-tooltip" ref={rootRef}>
      <button type="button" className="info-tooltip-trigger" aria-label="설명 보기" onClick={() => setOpen((v) => !v)}>ⓘ</button>
      {open && <div className="info-tooltip-panel">{text}</div>}
    </span>
  );
}

/* ── 캘린더 옵션 메뉴 - 캘린더 선택/표시 설정/반복 일정 관리를 전부 하나의 "더보기" 스타일
   패널로 묶었다. 예전엔 이 셋이 툴바에 각각 트리거 버튼으로 늘어서 있어서 달력이 차지할 수
   있는 세로/가로 공간을 잠식했는데, 실사용 빈도가 월 이동/새 일정보다 낮은 "옵션"성 조작이라
   아이콘 버튼 하나로 접어도 무방하다고 판단 ── */
const PLAN_OPTIONS_PANEL_WIDTH = 320;

function PlanOptionsMenu({
  calendars, visibleIds, onToggleVisible, onSolo, onShowAll, activeCalendarId, onSelectSettings, onAdd,
  showHolidays, onToggleShowHolidays, showAnniversaries, onToggleShowAnniversaries,
  showPeriod, onToggleShowPeriod,
  dueDateNotification, onToggleDueDateNotification, notificationTime, onChangeNotificationTime,
  onShowRecurrenceManager,
}) {
  const [open, setOpen] = useState(false);
  const rootRef = useRef(null);
  const triggerRef = useRef(null);
  /* 항목이 메뉴를 닫기 전에 포커스를 메뉴 버튼으로 옮긴다. 모달이 API 응답 뒤에 늦게 떠도 연 요소(메뉴 버튼)를 잃지 않는다 */
  const closeToTrigger = () => { triggerRef.current?.focus(); setOpen(false); };
  /* 패널 가로 위치. 버튼 오른쪽 끝에 맞추되 좁은 화면(320px)에서도 보이는 화면 좌우 12px 안에 들어오게 민다 */
  const [panelStyle, setPanelStyle] = useState(null);

  useLayoutEffect(() => {
    if (!open) return undefined;
    const place = () => {
      const root = rootRef.current;
      if (!root) return;
      const vv = window.visualViewport;
      const { right, width } = dropdownPlacement({
        anchorRight: root.getBoundingClientRect().right,
        viewportLeft: vv?.offsetLeft ?? 0,
        viewportWidth: vv?.width ?? document.documentElement.clientWidth,
        preferredWidth: PLAN_OPTIONS_PANEL_WIDTH,
      });
      setPanelStyle({ right, width });
    };
    place();
    const vv = window.visualViewport;
    window.addEventListener('resize', place);
    vv?.addEventListener('resize', place);
    vv?.addEventListener('scroll', place);
    return () => {
      window.removeEventListener('resize', place);
      vv?.removeEventListener('resize', place);
      vv?.removeEventListener('scroll', place);
    };
  }, [open]);

  useEffect(() => {
    if (!open) return;
    const handleOutside = (e) => { if (rootRef.current && !rootRef.current.contains(e.target)) setOpen(false); };
    /* preventDefault로 이 Escape는 쓰였다고 알려, 감싼 모달(PlanModal)이 함께 닫히지 않게 한다 */
    const handleEscape = (e) => { if (e.key === 'Escape') { e.preventDefault(); setOpen(false); } };
    document.addEventListener('mousedown', handleOutside);
    document.addEventListener('keydown', handleEscape);
    return () => {
      document.removeEventListener('mousedown', handleOutside);
      document.removeEventListener('keydown', handleEscape);
    };
  }, [open]);

  const visibleCount = calendars.filter((c) => visibleIds.includes(c.id)).length;

  return (
    <div className="calendar-dropdown" ref={rootRef} data-menu-root>
      <button type="button" ref={triggerRef} className="icon-btn" onClick={() => setOpen((v) => !v)} aria-label="캘린더 옵션" title="캘린더 옵션" data-menu-trigger>
        <span aria-hidden="true">⚙</span>
      </button>

      {open && (
        <div className="calendar-dropdown-panel plan-options-panel" style={panelStyle ?? undefined}>
          <p className="plan-options-section-label">내 캘린더 {calendars.length > 0 ? `(${visibleCount}/${calendars.length})` : ''}</p>
          {calendars.length === 0 && (
            <p style={{ fontSize: '0.82rem', color: 'var(--color-text-3)', margin: '4px 8px' }}>아직 캘린더가 없어요.</p>
          )}
          {calendars.length > 1 && visibleCount < calendars.length && (
            <button type="button" className="btn-ghost calendar-dropdown-showall" onClick={() => onShowAll()}>전체 캘린더 다시 보기</button>
          )}
          {calendars.map((cal) => (
            <div
              key={cal.id}
              className={`calendar-item${activeCalendarId === cal.id ? ' active' : ''}`}
              onClick={() => onToggleVisible(cal.id)}
            >
              <span
                className="calendar-dot"
                style={{ background: visibleIds.includes(cal.id) ? cal.color : 'transparent', border: `2px solid ${cal.color}` }}
              />
              <span className="calendar-item-name">{cal.calendarName}</span>
              <span className="calendar-item-role">{cal.myRole === 'OWNER' ? '오너' : '멤버'}</span>
              {calendars.length > 1 && (
                <button
                  type="button"
                  className="btn-ghost calendar-item-solo"
                  title="이 캘린더만 보기"
                  onClick={(e) => { e.stopPropagation(); onSolo(cal.id); }}
                >이것만</button>
              )}
              <button
                type="button"
                className="btn-ghost"
                style={{ padding: '2px 6px' }}
                title="캘린더 설정"
                onClick={(e) => { e.stopPropagation(); closeToTrigger(); onSelectSettings(cal.id); }}
              >⚙</button>
            </div>
          ))}
          <button type="button" className="btn-secondary" data-tour="add-calendar" onClick={() => { closeToTrigger(); onAdd(); }}>+ 캘린더 추가</button>

          <div className="calendar-dropdown-divider" />
          <p className="plan-options-section-label">표시 설정</p>
          <ToggleRow label="공휴일 표시" checked={showHolidays} onChange={onToggleShowHolidays} />
          <ToggleRow label="기념일 표시" checked={showAnniversaries} onChange={onToggleShowAnniversaries} />
          <ToggleRow label="Pink 주기 표시" checked={showPeriod} onChange={onToggleShowPeriod} />
          <ToggleRow label="마감일 알림" checked={dueDateNotification} onChange={onToggleDueDateNotification} />
          {dueDateNotification && (
            <label className="notif-time-setting">
              알림 시각
              <input type="time" className="form-input" value={notificationTime} onChange={onChangeNotificationTime} />
            </label>
          )}

          <div className="calendar-dropdown-divider" />
          <button type="button" className="btn-secondary" onClick={() => { closeToTrigger(); onShowRecurrenceManager(); }}>🔁 반복 일정 관리</button>
        </div>
      )}
    </div>
  );
}

/* ── 공유 생리 기간을 시작일~종료일에 걸친 막대 하나로 이어 붙이기 위한 좌표 계산.
   달력 그리드가 항상 6주×7일 고정이라는 점을 이용해, 각 기간을 주(week) 경계에서 잘라
   세그먼트로 나누고(주가 바뀌면 막대도 끊어서 다음 줄에 이어 그림), 같은 줄에서 겹치는
   막대는 레인(최대 2단)을 나눠 배정한다. 위치는 CSS Grid의 grid-row/grid-column에
   그대로 얹으므로 셀 높이가 콘텐츠에 따라 들쭉날쭉해도 항상 정확히 정렬된다.

   주의: 막대가 명시적 grid-row/grid-column을 갖는 순간, CSS Grid는 그 칸들을 먼저
   점유된 것으로 취급하고 나서야 나머지(day cell)를 자동 배치한다 - DOM 순서상 day cell이
   먼저 나와도 예외 없음. day cell에 explicit grid 좌표를 안 주면 막대가 걸친 칸의 day cell이
   자기 자리를 뺏기고 뒤로 밀려버린다(실제로 겪은 버그). 그래서 CalendarGrid/PeriodCalendarGrid
   양쪽 다 각 .calendar-cell에도 반드시 동일한 방식의 gridRow/gridColumn을 명시해야 한다 ── */
/* 본인 생리 기록도 공유받은 상대와 동일하게 시작일~종료일이 이어진 막대로 보이도록,
   하루 단위로 내려오는 periodDays(PERIOD 타입) 중 연속된 날짜(predicted 여부도 같아야 함)를
   하나의 구간으로 묶는다 - computeSharedPeriodBars가 기대하는 {startDate, endDate, predicted} 형태 */
function groupOwnPeriodRanges(periodDays) {
  const sorted = periodDays
    .filter((p) => p.type === 'PERIOD')
    .map((p) => ({ date: p.date, predicted: !!p.predicted }))
    .sort((a, b) => a.date.localeCompare(b.date));

  const ranges = [];
  for (const d of sorted) {
    const last = ranges[ranges.length - 1];
    let expectedNext = null;
    if (last) {
      const [y, m, day] = last.endDate.split('-').map(Number);
      expectedNext = dateKey(new Date(y, m - 1, day + 1));
    }
    if (last && last.predicted === d.predicted && expectedNext === d.date) {
      last.endDate = d.date;
    } else {
      ranges.push({ startDate: d.date, endDate: d.date, predicted: d.predicted });
    }
  }
  return ranges;
}

function computeSharedPeriodBars(days, entries) {
  const gridStartKey = dateKey(days[0]);
  const gridEndKey = dateKey(days[days.length - 1]);
  const indexOf = new Map(days.map((d, i) => [dateKey(d), i]));

  const segments = [];
  for (const entry of entries) {
    const start = entry.startDate < gridStartKey ? gridStartKey : entry.startDate;
    const end = entry.endDate > gridEndKey ? gridEndKey : entry.endDate;
    if (start > end) continue;
    const startIdx = indexOf.get(start);
    const endIdx = indexOf.get(end);
    if (startIdx == null || endIdx == null) continue;

    let cursor = startIdx;
    while (cursor <= endIdx) {
      const rowIndex = Math.floor(cursor / 7);
      const rowLastIdx = rowIndex * 7 + 6;
      const segEndIdx = Math.min(endIdx, rowLastIdx);
      /* 기간이 주(週) 경계를 넘어가면 막대가 여러 세그먼트로 끊기는데, 세그먼트마다 "8/1~8/5"
         같은 전체 구간 라벨을 반복해서 넣으면 마치 같은 기록이 여러 번 찍힌 것처럼 보인다 -
         라벨은 실제 시작일이 포함된 첫 세그먼트에만 달고 나머지는 이어지는 막대만 표시 */
      segments.push({ rowIndex, colStart: cursor % 7, colEnd: segEndIdx % 7, entry, isFirstSegment: cursor === startIdx });
      cursor = segEndIdx + 1;
    }
  }

  const byRow = {};
  for (const seg of segments) (byRow[seg.rowIndex] ??= []).push(seg);

  const bars = [];
  for (const rowSegs of Object.values(byRow)) {
    rowSegs.sort((a, b) => a.colStart - b.colStart);
    const laneEnds = []; /* laneEnds[lane] = 그 레인에 마지막으로 놓인 막대의 colEnd */
    for (const seg of rowSegs) {
      let lane = laneEnds.findIndex((end) => end < seg.colStart);
      if (lane === -1) lane = Math.min(laneEnds.length, 1); /* 최대 2레인 - 3개 이상 겹치면 드물게 살짝 겹쳐 보임 */
      laneEnds[lane] = seg.colEnd;
      bars.push({ ...seg, lane });
    }
  }
  return bars;
}

/* 막대가 차지하는 행별 최대 레인 수 - 날짜 칸의 예약 트랙 높이를 "실제로 막대가 있는 주"에만
   내주기 위해 사용 (막대가 없는 주까지 매번 빈 자리를 예약해 달력이 통째로 밀려 보이는 것 방지) */
function maxLanesByRow(bars) {
  const m = {};
  for (const bar of bars) m[bar.rowIndex] = Math.max(m[bar.rowIndex] ?? 0, bar.lane + 1);
  return m;
}

/* ── 공유 생리 기간 막대 - 시작일 칸부터 종료일 칸까지 이어진 한 줄로 표시. 생리 관련 표시는
   전부 빨간 계열로 통일(본인 기록의 period-label과 동일 톤). 1:1 코드로 연결된 상대 한 명당
   기록 하나라 별도 그룹핑 없이 nickname 하나만 그대로 씀 ── */
function SharedPeriodBars({ bars }) {
  return bars.map((bar) => {
    const { entry, rowIndex, colStart, colEnd, lane, isFirstSegment } = bar;
    const rangeLabel = entry.startDate === entry.endDate ? shortDate(entry.startDate) : `${shortDate(entry.startDate)}~${shortDate(entry.endDate)}`;
    return (
      <div
        key={`${entry.userId}-${entry.startDate}-${rowIndex}`}
        className={`shared-period-bar${entry.predicted ? ' predicted' : ''}`}
        style={{
          gridRow: rowIndex + 1,
          gridColumn: `${colStart + 1} / ${colEnd + 2}`,
          marginBottom: lane === 0 ? 17 : 0,
        }}
        title={`${entry.nickname} Pink${entry.predicted ? ' 예정' : ''} ${rangeLabel}`}
      >
        {isFirstSegment ? `${entry.nickname} Pink ${rangeLabel}${entry.predicted ? ' 예정' : ''}` : ''}
      </div>
    );
  });
}

/* ── 본인 생리 기록 막대 - SharedPeriodBars와 같은 시각 언어(이어진 한 줄)를 쓰되,
   상대 닉네임 없이 "Pink" 하나로만 표시 ── */
function OwnPeriodBars({ bars }) {
  return bars.map((bar) => {
    const { entry, rowIndex, colStart, colEnd, lane, isFirstSegment } = bar;
    const rangeLabel = entry.startDate === entry.endDate ? shortDate(entry.startDate) : `${shortDate(entry.startDate)}~${shortDate(entry.endDate)}`;
    return (
      <div
        key={`own-${entry.startDate}-${rowIndex}`}
        className={`shared-period-bar${entry.predicted ? ' predicted' : ''}`}
        style={{
          gridRow: rowIndex + 1,
          gridColumn: `${colStart + 1} / ${colEnd + 2}`,
          marginBottom: lane === 0 ? 17 : 0,
        }}
        title={`Pink${entry.predicted ? ' 예정' : ''} ${rangeLabel}`}
      >
        {isFirstSegment ? `Pink ${rangeLabel}${entry.predicted ? ' 예정' : ''}` : ''}
      </div>
    );
  });
}

/* ── 공휴일/기념일/생리주기 표시 설정 - 툴바에 인라인으로 배치되는 토글 그룹 ── */
/* 토글 4개 + 시각 입력을 한 줄에 인라인으로 늘어놓으면 좁은 화면에서 줄바꿈되며
   툴바 전체가 여러 줄로 쌓여 모바일에서 캘린더 도달까지 스크롤이 길어진다 -
   CalendarDropdown과 동일한 트리거+패널 패턴으로 접어서 화면 폭과 무관하게 한 줄을 유지 */
/* ── 월간 캘린더 그리드 ── */
function CalendarGrid({ year, month, eventsByDay, holidaysByDay, periodByDay, sharedPeriodByDay, photosByDay, accessToken, onDayClick, onOutsideDayClick, onEventClick, onPhotoClick, compact, selectedKey, loading }) {
  const today = new Date();
  const days = useMemo(() => buildMonthGrid(year, month), [year, month]);
  const sharedEntries = useMemo(() => Object.values(sharedPeriodByDay).flat(), [sharedPeriodByDay]);
  const sharedBars = useMemo(() => computeSharedPeriodBars(days, sharedEntries), [days, sharedEntries]);
  const rowLanes = useMemo(() => maxLanesByRow(sharedBars), [sharedBars]);

  return (
    <div className={`calendar-grid${compact ? ' compact' : ''}`} data-tour="calendar-grid" aria-busy={loading}>
      {loading && <ProgressBar label="일정 불러오는 중" />}
      <div className="calendar-weekdays">
        {WEEKDAY_LABELS.map((w, i) => (
          <div key={w} className={`calendar-weekday${i === 0 ? ' sun' : i === 6 ? ' sat' : ''}`}>{w}</div>
        ))}
      </div>
      <div className="calendar-weeks">
        {days.map((d, i) => {
          const key = dateKey(d);
          const dayEvents = eventsByDay[key] ?? [];
          const dayHolidays = holidaysByDay[key] ?? [];
          const dayPeriod = periodByDay[key] ?? [];
          const dayPhoto = photosByDay[key];
          const trackLanes = rowLanes[Math.floor(i / 7)] ?? 0;
          const isRedDay = dayHolidays.some((h) => h.isHoliday === 'Y');
          const periodEntry = dayPeriod.find((p) => p.type === 'PERIOD');
          const fertileEntry = SHOW_FERTILE_OVULATION ? dayPeriod.find((p) => p.type === 'FERTILE') : undefined;
          const ovulationEntry = SHOW_FERTILE_OVULATION ? dayPeriod.find((p) => p.type === 'OVULATION') : undefined;
          const outside = d.getMonth() !== month;
          const isToday = isSameDay(d, today);
          const dow = d.getDay();
          /* today/공휴일 스타일이 있을 땐 그쪽 색을 우선 - 굳이 겹쳐 표시하지 않음 */
          const weekendClass = !isToday && !isRedDay ? (dow === 0 ? ' sun' : dow === 6 ? ' sat' : '') : '';
          /* 예측(미래) 구간은 실제 기록과 구분되게 채움 없이 점선 테두리로만 표시 (Flo 방식) -
             "이미 있었던 일"처럼 보이지 않도록 */
          const periodCellClass = periodEntry
            ? ` period-day${periodEntry.predicted ? ' predicted' : ''}`
            : fertileEntry
            ? ` fertile-day${fertileEntry.predicted ? ' predicted' : ''}`
            : '';

          /* 생리 기간은 이제 이어진 막대(OwnPeriodBars/SharedPeriodBars)로만 표시 - 공유받은
             상대 기록과 동일한 형태로 보이도록, 시작/종료/구간 전체에 대한 날짜별 "Pink" 칩은
             전부 생략. 배란일/가임기처럼 그 날짜 자체가 의미를 갖는 표시만 남긴다 */
          let periodLabel = null;
          if (ovulationEntry) {
            periodLabel = { text: '배란일', kind: 'ovulation', predicted: ovulationEntry.predicted };
          } else if (fertileEntry) {
            periodLabel = { text: '가임기', kind: 'fertile', predicted: fertileEntry.predicted };
          }

          return (
            <div
              key={key}
              className={`calendar-cell${outside ? ' outside' : ''}${compact && key === selectedKey ? ' selected' : ''}${periodCellClass}${dayPhoto?.coverUrl ? ' has-photo' : ''}`}
              style={{ gridRow: Math.floor(i / 7) + 1, gridColumn: (i % 7) + 1 }}
              data-day={key}
              onClick={() => (outside ? onOutsideDayClick(d) : onDayClick(d))}
              {...(compact ? {
                /* 좁은 화면에서는 날짜 칸이 그날 창을 여는 유일한 길이라 키보드로도 고를 수 있어야 한다 */
                role: 'button',
                tabIndex: 0,
                'aria-pressed': key === selectedKey,
                'aria-label': `${d.getMonth() + 1}월 ${d.getDate()}일${dayEvents.length ? `, 일정 ${dayEvents.length}개` : ''}${dayPhoto ? `, 사진 ${dayPhoto.photoCount}장` : ''}`,
                onKeyDown: (e) => {
                  if (e.key !== 'Enter' && e.key !== ' ') return;
                  e.preventDefault();
                  if (outside) onOutsideDayClick(d); else onDayClick(d);
                },
              } : {})}
            >
              {/* 기념일은 참고용 데이터라 일정 표시 영역 크기에 전혀 영향을 주면 안 됨 - 날짜 숫자 옆에
                  작은 점 표시(+title 툴팁)로만 얹어서, 있든 없든 이 줄의 높이가 늘 동일하게 유지되도록 함 */}
              {/* 대표사진은 칸 배경으로 깔고 날짜 쪽에 스크림을 얹는다. 칸 클릭(새 일정·날 고르기)은 그대로 둔다 */}
              {dayPhoto?.coverUrl && (
                <>
                  <AuthorizedImage placeholder="blank" className="calendar-cell-photo" url={dayPhoto.coverUrl} accessToken={accessToken} alt="" />
                  <span className="calendar-cell-scrim" aria-hidden="true" />
                </>
              )}
              <div className="calendar-cell-top-row">
                <span className={`calendar-cell-date${isToday ? ' today' : ''}${isRedDay ? ' holiday' : ''}${weekendClass}`}>{d.getDate()}</span>
                {dayHolidays.length > 0 && (
                  <span
                    className="calendar-cell-holiday-dot"
                    title={dayHolidays.map((h) => h.dateName).join(', ')}
                  />
                )}
                {!compact && !outside && (
                  /* 데스크톱에서 시트를 여는 길. 사진 없는 칸은 hover·focus 때만 보인다 */
                  <button
                    type="button"
                    className={`calendar-cell-photo-btn${dayPhoto ? ' has-photos' : ''}`}
                    aria-label={`${d.getMonth() + 1}월 ${d.getDate()}일 사진${dayPhoto ? ` ${dayPhoto.photoCount}장` : ''} 보기`}
                    title="사진 보기"
                    onClick={(e) => { e.stopPropagation(); onPhotoClick(d); }}
                  >
                    <PhotoIcon />
                    {dayPhoto?.photoCount >= 2 && <span className="calendar-cell-photo-count">{dayPhoto.photoCount}</span>}
                  </button>
                )}
              </div>
              {compact && dayPhoto?.photoCount >= 2 && <span className="calendar-cell-photo-count corner" aria-hidden="true">{dayPhoto.photoCount}</span>}
              {periodLabel && (
                <span className={`period-label period-label-${periodLabel.kind}${periodLabel.predicted ? ' predicted' : ''}`}>
                  {periodLabel.text}
                </span>
              )}
              {compact ? (
                /* 좁은 화면: 칸에는 일정 점만(최대 3개). 일정 내용은 달력 아래 고른 날 목록에서 본다 */
                dayEvents.length > 0 && (
                  <div className="calendar-cell-dots" aria-hidden="true">
                    {dayEvents.slice(0, 3).map((ev) => (
                      <span key={ev.id} className="calendar-cell-dot" style={{ background: ev.color }} />
                    ))}
                  </div>
                )
              ) : (
                <div className="calendar-cell-events">
                  {dayEvents.slice(0, 3).map((ev) => {
                    const assigneeNames = ev.assignees?.length ? ev.assignees.map((a) => a.nickname).join(', ') : '';
                    const tooltip = assigneeNames ? `${ev.title} · ${assigneeNames}` : ev.title;
                    const openEvent = (e) => { e.stopPropagation(); onEventClick(ev, key); };
                    /* 막대는 키보드로도 열고, 누르면 포커스를 받아 수정 창을 닫을 때 이 막대로 돌아온다(data-event-id는 다시 그려진 뒤 찾을 때) */
                    const barProps = {
                      role: 'button',
                      tabIndex: 0,
                      'aria-label': tooltip,
                      'data-event-id': ev.id,
                      onClick: openEvent,
                      onKeyDown: (e) => {
                        if (e.key !== 'Enter' && e.key !== ' ') return;
                        e.preventDefault();
                        openEvent(e);
                      },
                    };
                    if (isBarEvent(ev)) {
                      /* 여러 날 일정은 날마다 막대를 이어 그리고, 제목은 시작일과 각 주의 첫 칸에만 단다 */
                      const isStart = String(ev.startDt).slice(0, 10) === key;
                      const isEnd = String(ev.endDt).slice(0, 10) === key;
                      const showTitle = isStart || dow === 0;
                      return (
                        <div
                          key={ev.id}
                          className={`event-pill${isStart ? '' : ' cont-left'}${isEnd ? '' : ' cont-right'}`}
                          style={{ background: ev.color }}
                          title={tooltip}
                          {...barProps}
                        >
                          {showTitle ? ev.title : ' '}
                        </div>
                      );
                    }
                    return (
                      <div key={ev.id} className="event-timed" title={tooltip} {...barProps}>
                        <span className="event-timed-dot" style={{ background: ev.color }} />
                        <span className="event-timed-time">{formatEventTime(ev.startDt)}</span>
                        <span className="event-timed-title">{ev.title}</span>
                      </div>
                    );
                  })}
                  {dayEvents.length > 3 && <span className="event-pill-more">+{dayEvents.length - 3}개</span>}
                </div>
              )}
              {trackLanes > 0 && <div className="calendar-cell-period-track" style={{ height: trackLanes === 1 ? 17 : 34 }} />}
            </div>
          );
        })}
        <SharedPeriodBars bars={sharedBars} />
      </div>
    </div>
  );
}

/* ── 생리 주기 전용 캘린더 그리드 -일정 캘린더와 완전히 분리된 화면에서 "내" 생리 기록만 관리.
   다른 멤버의 공유 생리 기간은 여기서 보여주지 않는다 - 이 탭은 개인용 관리 화면이고, 다른 사람
   기록은 일정 캘린더(병합 대시보드) 쪽에만 노출하는 게 맞다.
   날짜를 클릭하면 그 날짜에 실제 마커가 있으면 수정, 없으면 그 날짜로 새 기록 추가 모달이 뜬다 ── */
function PeriodCalendarGrid({ year, month, periodByDay, onDayClick, onOutsideDayClick }) {
  const today = new Date();
  const days = useMemo(() => buildMonthGrid(year, month), [year, month]);
  /* 공유받은 상대와 같은 방식으로, 본인 기록도 시작일~종료일이 이어진 막대 하나로 보이도록 구성 */
  const ownEntries = useMemo(() => groupOwnPeriodRanges(Object.values(periodByDay).flat()), [periodByDay]);
  const ownBars = useMemo(() => computeSharedPeriodBars(days, ownEntries), [days, ownEntries]);
  const rowLanes = useMemo(() => maxLanesByRow(ownBars), [ownBars]);

  return (
    <div className="calendar-grid" data-tour="period-calendar-grid">
      <div className="calendar-weekdays">
        {WEEKDAY_LABELS.map((w, i) => (
          <div key={w} className={`calendar-weekday${i === 0 ? ' sun' : i === 6 ? ' sat' : ''}`}>{w}</div>
        ))}
      </div>
      <div className="calendar-weeks">
        {days.map((d, i) => {
          const key = dateKey(d);
          const dayPeriod = periodByDay[key] ?? [];
          const periodEntry = dayPeriod.find((p) => p.type === 'PERIOD');
          const fertileEntry = SHOW_FERTILE_OVULATION ? dayPeriod.find((p) => p.type === 'FERTILE') : undefined;
          const ovulationEntry = SHOW_FERTILE_OVULATION ? dayPeriod.find((p) => p.type === 'OVULATION') : undefined;
          const periodMarkerEntry = dayPeriod.find((p) => p.type === 'PERIOD' && p.markerId);
          const outside = d.getMonth() !== month;
          const isToday = isSameDay(d, today);
          const dow = d.getDay();
          const weekendClass = !isToday ? (dow === 0 ? ' sun' : dow === 6 ? ' sat' : '') : '';
          const periodCellClass = periodEntry
            ? ` period-day${periodEntry.predicted ? ' predicted' : ''}`
            : fertileEntry
            ? ` fertile-day${fertileEntry.predicted ? ' predicted' : ''}`
            : '';

          /* 생리 기간은 이어진 막대(OwnPeriodBars)로만 표시 - 공유받은 상대 기록과 동일한
             형태로 보이도록 시작/종료/구간에 대한 날짜별 "Pink" 칩은 전부 생략(markerId는
             onClick에서 여전히 써서 클릭 시 해당 마커 수정으로 진입함). 배란일/가임기처럼
             그 날짜 자체가 의미를 갖는 표시만 남긴다 */
          let periodLabel = null;
          if (ovulationEntry) {
            periodLabel = { text: '배란일', kind: 'ovulation', predicted: ovulationEntry.predicted };
          } else if (fertileEntry) {
            periodLabel = { text: '가임기', kind: 'fertile', predicted: fertileEntry.predicted };
          }

          const trackLanes = rowLanes[Math.floor(i / 7)] ?? 0;

          return (
            <div
              key={key}
              className={`calendar-cell${outside ? ' outside' : ''}${periodCellClass}`}
              style={{ gridRow: Math.floor(i / 7) + 1, gridColumn: (i % 7) + 1 }}
              onClick={() => (outside ? onOutsideDayClick(d) : onDayClick(d, periodMarkerEntry?.markerId ?? null))}
            >
              <span className={`calendar-cell-date${isToday ? ' today' : ''}${weekendClass}`}>{d.getDate()}</span>
              {periodLabel && (
                <span className={`period-label period-label-${periodLabel.kind}${periodLabel.predicted ? ' predicted' : ''} clickable`}>
                  {periodLabel.text}
                </span>
              )}
              {trackLanes > 0 && <div className="calendar-cell-period-track" style={{ height: trackLanes === 1 ? 17 : 34 }} />}
            </div>
          );
        })}
        <OwnPeriodBars bars={ownBars} />
      </div>
    </div>
  );
}

const KANBAN_STATUS_COLUMNS = [
  { key: 'TODO', label: '예정' },
  { key: 'IN_PROGRESS', label: '진행중' },
  { key: 'DONE', label: '완료' },
];

/* ── 칸반 보드 - 캘린더 탭에서 이미 로드해둔 events(현재 cursor 월 기준 앞뒤 약 3개월 범위)를
   상태별로 나눠 보여준다. 반복 일정의 가상 회차도 그대로 포함됨(합성 id라 드래그해서 옮기면
   서버가 알아서 실체화 후 상태를 저장). 드래그앤드롭은 별도 라이브러리 없이 HTML5 네이티브 API로 처리 ── */
function KanbanBoard({ events, calendars, visibleIds, onCardClick, onStatusChange, compact }) {
  const [dragOverStatus, setDragOverStatus] = useState(null);
  /* 좁은 화면에서는 상태 탭으로 한 번에 한 열만 보인다(데스크톱은 3열 그대로) */
  const [activeStatus, setActiveStatus] = useState('TODO');
  const colorOf = (calId) => calendars.find((c) => c.id === calId)?.color ?? '#3172E0';

  const columns = useMemo(() => {
    const visible = events.filter((ev) => visibleIds.includes(ev.calendarId));
    const grouped = { TODO: [], IN_PROGRESS: [], DONE: [] };
    for (const ev of visible) {
      const status = grouped[ev.status] ? ev.status : 'TODO';
      grouped[status].push(ev);
    }
    for (const key of Object.keys(grouped)) {
      grouped[key].sort((a, b) => new Date(a.startDt) - new Date(b.startDt));
    }
    return grouped;
  }, [events, visibleIds]);

  const handleDrop = (e, status) => {
    e.preventDefault();
    setDragOverStatus(null);
    const id = e.dataTransfer.getData('text/plain');
    if (!id) return;
    onStatusChange(id, status);
  };

  const shownColumns = compact ? KANBAN_STATUS_COLUMNS.filter(({ key }) => key === activeStatus) : KANBAN_STATUS_COLUMNS;

  return (
    <>
    {compact && (
      <SegmentedControl
        label="일정 상태"
        options={KANBAN_STATUS_COLUMNS.map(({ key, label }) => ({ value: key, label, count: columns[key].length }))}
        value={activeStatus}
        onChange={setActiveStatus}
        stretch
      />
    )}
    <div className={`kanban-board${compact ? ' compact' : ''}`}>
      {shownColumns.map(({ key, label }) => (
        <div
          key={key}
          className={`kanban-column${dragOverStatus === key ? ' drag-over' : ''}`}
          onDragOver={(e) => { e.preventDefault(); setDragOverStatus(key); }}
          onDragLeave={() => setDragOverStatus((s) => (s === key ? null : s))}
          onDrop={(e) => handleDrop(e, key)}
        >
          {!compact && (
            <div className="kanban-column-header">
              <span>{label}</span>
              <span className="kanban-column-count">{columns[key].length}</span>
            </div>
          )}
          <div className="kanban-cards">
            {columns[key].length === 0 && <p className="kanban-empty">일정이 없어요.</p>}
            {columns[key].map((ev) => {
              const d = new Date(ev.startDt);
              return (
                <div
                  key={ev.id}
                  className="kanban-card"
                  draggable
                  onDragStart={(e) => e.dataTransfer.setData('text/plain', ev.id)}
                  onClick={() => onCardClick(ev)}
                >
                  <div className="kanban-card-title">
                    <span className="kanban-card-dot" style={{ background: ev.color || colorOf(ev.calendarId) }} />
                    {(ev.recurrenceGroupId || ev.recurrenceRuleId) && '🔁 '}
                    {ev.title}
                  </div>
                  <div className="kanban-card-date">{d.getMonth() + 1}/{d.getDate()}</div>
                </div>
              );
            })}
          </div>
        </div>
      ))}
    </div>
    </>
  );
}

/* 반복 규칙 하나를 사람이 읽을 수 있는 문장으로 요약 - "매월 며칠"처럼 회차를 미리 만들지 않고
   조회 시점에만 가상으로 전개하는 구조라, 이 요약 문장이 유일하게 "그 반복 자체"를 보여주는 곳이다 */
function describeRecurrence(rule) {
  const anchor = new Date(rule.anchorStartDt);
  if (rule.recurrenceType === 'WEEKLY') {
    const days = (rule.weekdays ?? '').split(',').filter(Boolean).map((i) => WEEKDAY_LABELS[Number(i)]);
    return `매주 ${days.join(', ')}요일`;
  }
  if (rule.recurrenceType === 'MONTHLY') {
    if (rule.monthlyMode === 'NTH_WEEKDAY') {
      const weekLabel = rule.weekOfMonth === -1 ? '마지막' : `${rule.weekOfMonth}번째`;
      return `매월 ${weekLabel} ${WEEKDAY_LABELS[rule.dayOfWeek]}요일`;
    }
    return `매월 ${anchor.getDate()}일`;
  }
  if (rule.recurrenceType === 'YEARLY') {
    return `매년 ${anchor.getMonth() + 1}월 ${anchor.getDate()}일`;
  }
  return rule.recurrenceType;
}

/* ── 반복 일정 관리 모달 - 반복 등록은 회차를 미리 안 만들고 조회 시점에만 가상으로 전개하는 구조라,
   등록해 둔 "규칙 자체"를 확인/삭제할 수 있는 곳이 캘린더 어디에도 없었다. 여기서 한 번에 모아서 본다. ── */
function RecurrenceRuleManagerModal({ api, onClose, onGoToRule, onDeleted }) {
  const [rules, setRules] = useState(null);
  const [error, setError] = useState('');

  const load = () => {
    api('/events/recurrence-rules').then(setRules).catch((e) => setError(e.message));
  };
  useEffect(load, []);

  const remove = async (rule) => {
    if (!window.confirm(`"${rule.title}" 반복 일정을 삭제할까요? 이 시리즈의 모든 회차가 삭제됩니다.`)) return;
    await api(`/events/recurrence-rules/${rule.id}`, { method: 'DELETE' });
    setRules((r) => r.filter((x) => x.id !== rule.id));
    onDeleted();
  };

  return (
    <PlanModal title="반복 일정 관리" onClose={onClose}>
        {error && <p style={{ color: '#E03131', fontSize: '0.82rem' }}>{error}</p>}
        {rules === null ? (
          <p style={{ fontSize: '0.85rem', color: 'var(--color-text-3)' }}>불러오는 중...</p>
        ) : rules.length === 0 ? (
          <p style={{ fontSize: '0.85rem', color: 'var(--color-text-3)' }}>등록된 반복 일정이 없어요.</p>
        ) : (
          <div style={{ display: 'flex', flexDirection: 'column', gap: 8, maxHeight: '55vh', overflowY: 'auto' }}>
            {rules.map((rule) => (
              <div key={rule.id} className="invite-code-box" style={{ flexDirection: 'column', alignItems: 'stretch', gap: 6 }}>
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                  <strong>{rule.title}</strong>
                  <span style={{ fontSize: '0.75rem', color: 'var(--color-text-3)' }}>{rule.calendarName}</span>
                </div>
                <div style={{ fontSize: '0.82rem', color: 'var(--color-text-2)' }}>
                  {describeRecurrence(rule)}
                  {rule.untilDate ? ` · ~${rule.untilDate}까지` : ' · 끝없이 반복'}
                </div>
                <div style={{ display: 'flex', gap: 6, justifyContent: 'flex-end' }}>
                  <button type="button" className="btn-ghost" onClick={() => onGoToRule(rule)}>캘린더에서 보기</button>
                  <button type="button" className="btn-danger" onClick={() => remove(rule)}>삭제</button>
                </div>
              </div>
            ))}
          </div>
        )}
        <div className="modal-actions">
          <button type="button" className="btn-secondary" onClick={onClose}>닫기</button>
        </div>
    </PlanModal>
  );
}

/* ── 캘린더 추가 모달 - "새로 만들기"/"초대 코드로 참여" 탭 하나로 통합 ── */
function AddCalendarModal({ initialTab, initialCode, onClose, onCreate, onJoin }) {
  const [tab, setTab] = useState(initialTab || 'create');
  const [name, setName] = useState('');
  const [color, setColor] = useState(CALENDAR_COLORS[0]);
  const [code, setCode] = useState(initialCode || '');
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);

  const switchTab = (t) => { setTab(t); setError(''); };

  const submitCreate = async () => {
    if (!name.trim()) return;
    setSaving(true);
    setError('');
    try {
      await onCreate({ calendarName: name.trim(), color });
      onClose();
    } catch (e) {
      setError(e.message);
    } finally {
      setSaving(false);
    }
  };

  const submitJoin = async () => {
    if (!code.trim()) return;
    setSaving(true);
    setError('');
    try {
      await onJoin(code.trim().toUpperCase());
      onClose();
    } catch (e) {
      setError(e.message);
    } finally {
      setSaving(false);
    }
  };

  return (
    <PlanModal title="캘린더 추가" onClose={onClose} busy={saving}>
        <div className="modal-tabs">
          <button type="button" className={`modal-tab${tab === 'create' ? ' active' : ''}`} onClick={() => switchTab('create')}>새로 만들기</button>
          <button type="button" className={`modal-tab${tab === 'join' ? ' active' : ''}`} onClick={() => switchTab('join')}>초대 코드로 참여</button>
        </div>

        {tab === 'create' ? (
          <>
            <div className="form-row">
              <label className="form-label">캘린더 이름</label>
              <input className="form-input" value={name} onChange={(e) => setName(e.target.value)} placeholder="예: 우리 가족, 팀 프로젝트" autoFocus />
            </div>
            <div className="form-row">
              <label className="form-label">색상</label>
              <div className="color-swatches">
                {CALENDAR_COLORS.map((c) => (
                  <div key={c} className={`color-swatch${color === c ? ' selected' : ''}`} style={{ background: c }} onClick={() => setColor(c)} />
                ))}
              </div>
            </div>
          </>
        ) : (
          <div className="form-row">
            <label className="form-label">초대 코드</label>
            <input className="form-input" value={code} onChange={(e) => setCode(e.target.value)} placeholder="8자리 코드 입력" autoFocus />
          </div>
        )}

        {error && <p style={{ color: '#E03131', fontSize: '0.82rem' }}>{error}</p>}

        <div className="modal-actions">
          <button type="button" className="btn-secondary" aria-disabled={saving} onClick={() => closeUnlessBusy(onClose, saving)?.()}>취소</button>
          {tab === 'create' ? (
            <button type="button" className="btn-primary" onClick={submitCreate} disabled={saving || !name.trim()}>{saving ? '생성 중...' : '생성'}</button>
          ) : (
            <button type="button" className="btn-primary" onClick={submitJoin} disabled={saving || !code.trim()}>{saving ? '참여 중...' : '참여하기'}</button>
          )}
        </div>
    </PlanModal>
  );
}

/* ── 생리 기록 모달 - 시작/종료를 각각 독립된 마커로 기록(추가/수정) + 평균 주기 수동 설정 + 최근 기록 목록/삭제.
   기간(음영)은 저장되는 값이 아니라 시작·종료 마커 사이를 계산해서만 보여주는 파생값이라, 여기서 다루는 건
   항상 "마커 하나(날짜+종류)" 단위다 ── */
function PeriodMarkerModal({ markers, defaultCycleLength, historyCycleCount, initialEditId, initialDate, onSaveCycleSettings, onClose, onSubmit, onUpdate, onDelete }) {
  const initialEditMarker = initialEditId ? markers.find((m) => m.id === initialEditId) : null;
  const [editingId, setEditingId] = useState(initialEditId ?? null);
  const [date, setDate] = useState(initialEditMarker?.date ?? initialDate ?? dateKey(new Date()));
  const dateLabelId = useId();
  const [type, setType] = useState(initialEditMarker?.type ?? 'START');
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  const startEdit = (m) => {
    setEditingId(m.id);
    setDate(m.date);
    setType(m.type);
    setError('');
  };

  const cancelEdit = () => {
    setEditingId(null);
    setDate(initialDate ?? dateKey(new Date()));
    setType('START');
    setError('');
  };

  /* AVERAGE: 최근 N주기 간격 평균으로 다음 예정일 계산 / FIXED: 항상 지정한 고정 주기 길이 사용.
     historyCycleCount(최근 N주기 개수)는 생리 기간 길이 평균에는 모드와 무관하게 항상 쓰이므로 별도 유지 */
  const [cycleMode, setCycleMode] = useState(defaultCycleLength != null ? 'FIXED' : 'AVERAGE');
  const [cycleInput, setCycleInput] = useState(defaultCycleLength != null ? String(defaultCycleLength) : '');
  const [historyInput, setHistoryInput] = useState(historyCycleCount != null ? String(historyCycleCount) : '');
  const [cycleSaving, setCycleSaving] = useState(false);
  const [cycleError, setCycleError] = useState('');
  useEffect(() => {
    setCycleMode(defaultCycleLength != null ? 'FIXED' : 'AVERAGE');
    setCycleInput(defaultCycleLength != null ? String(defaultCycleLength) : '');
  }, [defaultCycleLength]);
  useEffect(() => { setHistoryInput(historyCycleCount != null ? String(historyCycleCount) : ''); }, [historyCycleCount]);

  const saveCycleSettings = async () => {
    setCycleError('');

    const historyTrimmed = historyInput.trim();
    const historyValue = historyTrimmed === '' ? null : parseInt(historyTrimmed, 10);
    if (historyValue !== null && (Number.isNaN(historyValue) || historyValue < 2 || historyValue > 24)) {
      setCycleError('평균 낼 주기 개수는 2~24개 사이로 입력해주세요.');
      return;
    }

    let cycleValue = null;
    if (cycleMode === 'FIXED') {
      const trimmed = cycleInput.trim();
      cycleValue = trimmed === '' ? null : parseInt(trimmed, 10);
      if (cycleValue === null || Number.isNaN(cycleValue) || cycleValue < 15 || cycleValue > 60) {
        setCycleError('고정 주기 길이는 15~60일 사이로 입력해주세요.');
        return;
      }
    }

    setCycleSaving(true);
    try {
      await onSaveCycleSettings({ defaultCycleLength: cycleValue, historyCycleCount: historyValue });
    } catch (e) {
      setCycleError(e.message);
    } finally {
      setCycleSaving(false);
    }
  };

  const submit = async () => {
    if (!date) return;
    setSaving(true);
    setError('');
    try {
      if (editingId) {
        await onUpdate(editingId, { date, type });
        cancelEdit();
      } else {
        await onSubmit({ date, type });
      }
    } catch (e) {
      setError(e.message);
    } finally {
      setSaving(false);
    }
  };

  return (
    <PlanModal title={editingId ? 'Pink 기록 수정' : 'Pink 기록'} onClose={onClose} busy={saving || cycleSaving}>

        <div className="form-row">
          <label className="form-label">다음 예정일 계산 방식</label>
          <div className="modal-tabs" style={{ marginBottom: 12 }}>
            <button type="button" className={`modal-tab${cycleMode === 'AVERAGE' ? ' active' : ''}`} onClick={() => setCycleMode('AVERAGE')}>평균으로 계산</button>
            <button type="button" className={`modal-tab${cycleMode === 'FIXED' ? ' active' : ''}`} onClick={() => setCycleMode('FIXED')}>고정값 사용</button>
          </div>

          <label className="form-label">최근 몇 주기 평균을 낼까요?</label>
          <input
            className="form-input"
            type="number"
            min={2}
            max={24}
            placeholder="기본 6주기"
            value={historyInput}
            onChange={(e) => setHistoryInput(e.target.value)}
          />
          <p style={{ fontSize: '0.76rem', color: 'var(--color-text-3)', margin: '6px 0 0' }}>
            비워두면 기본값(6주기)을 써요. 이 개수는 Pink 기간 길이 평균에도 함께 적용돼요.
          </p>

          {cycleMode === 'FIXED' && (
            <div style={{ marginTop: 14 }}>
              <label className="form-label">고정 주기 길이 (일)</label>
              <input
                className="form-input"
                type="number"
                min={15}
                max={60}
                placeholder="예: 30"
                value={cycleInput}
                onChange={(e) => setCycleInput(e.target.value)}
              />
              <p style={{ fontSize: '0.76rem', color: 'var(--color-text-3)', margin: '6px 0 0' }}>
                평균 대신 항상 이 값으로 다음 예정일을 계산해요. 주기가 불규칙한 분께 추천해요.
              </p>
            </div>
          )}

          {cycleError && <p style={{ color: '#E03131', fontSize: '0.82rem', marginTop: 8 }}>{cycleError}</p>}
          <button type="button" className="btn-secondary" onClick={saveCycleSettings} disabled={cycleSaving} style={{ marginTop: 10 }}>
            {cycleSaving ? '저장 중...' : '저장'}
          </button>
        </div>

        <hr style={{ border: 'none', borderTop: '1px solid var(--color-border)', margin: '4px 0 16px' }} />

        <div className="form-row-inline">
          <div className="form-row">
            <label className="form-label">종류</label>
            <select className="form-select" value={type} onChange={(e) => setType(e.target.value)}>
              <option value="START">Pink 시작</option>
              <option value="END">Pink 종료</option>
            </select>
          </div>
          <div className="form-row">
            <label className="form-label" id={dateLabelId}>날짜</label>
            <DatePicker mode="date" aria-labelledby={dateLabelId} selected={stringToDate(date)} onChange={(d) => setDate(dateToString(d, 'date'))} />
          </div>
        </div>

        {error && <p style={{ color: '#E03131', fontSize: '0.82rem' }}>{error}</p>}

        <div className="modal-actions">
          {editingId ? <button type="button" className="btn-ghost" onClick={cancelEdit}>수정 취소</button> : <button type="button" className="btn-secondary" aria-disabled={saving || cycleSaving} onClick={() => closeUnlessBusy(onClose, saving || cycleSaving)?.()}>닫기</button>}
          <button type="button" className="btn-primary" onClick={submit} disabled={saving || !date}>
            {saving ? '저장 중...' : editingId ? '수정 완료' : '기록 추가'}
          </button>
        </div>

        {markers.length > 0 && (
          <div className="form-row" style={{ marginTop: 18 }}>
            <label className="form-label">최근 기록</label>
            <div className="comment-list">
              {markers.slice().reverse().slice(0, 20).map((m) => (
                <div key={m.id} className={`comment-item${editingId === m.id ? ' active' : ''}`}>
                  <div>{m.type === 'START' ? 'Pink 시작' : 'Pink 종료'} · {m.date}</div>
                  <div className="comment-meta">
                    <button type="button" className="btn-ghost" style={{ padding: '0 4px' }} onClick={() => startEdit(m)}>수정</button>
                    <button type="button" className="btn-ghost" style={{ padding: '0 4px' }} onClick={() => onDelete(m.id)}>삭제</button>
                  </div>
                </div>
              ))}
            </div>
          </div>
        )}
    </PlanModal>
  );
}

/* ── 생리 주기 1:1 공유 관리 모달 - 캘린더와 완전히 무관. 코드를 발급해서 딱 한 명에게만
   전달하거나, 남이 준 코드를 입력해서 그 사람의 기록을 내 캘린더에서 보게 된다.
   "캘린더 멤버 전체 공개" 방식이 아니라 항상 1:1로만 연결되므로 잘못 공유될 위험이 없다 ── */
function PeriodShareModal({ shares, onClose, onCreate, onRedeem, onRevoke, onUpdateLabel }) {
  const [redeemCode, setRedeemCode] = useState('');
  const [redeemError, setRedeemError] = useState('');
  const [redeeming, setRedeeming] = useState(false);
  const [creating, setCreating] = useState(false);
  const [createError, setCreateError] = useState('');
  const [editingLabelId, setEditingLabelId] = useState(null);
  const [labelInput, setLabelInput] = useState('');

  const submitRedeem = async () => {
    if (!redeemCode.trim()) return;
    setRedeeming(true);
    setRedeemError('');
    try {
      await onRedeem(redeemCode.trim().toUpperCase());
      setRedeemCode('');
    } catch (e) {
      setRedeemError(e.message);
    } finally {
      setRedeeming(false);
    }
  };

  const submitCreate = async () => {
    setCreating(true);
    setCreateError('');
    try {
      await onCreate();
    } catch (e) {
      setCreateError(e.message);
    } finally {
      setCreating(false);
    }
  };

  const startEditLabel = (share) => {
    setEditingLabelId(share.id);
    setLabelInput(share.label ?? '');
  };

  const submitLabel = async (shareId) => {
    await onUpdateLabel(shareId, labelInput.trim());
    setEditingLabelId(null);
  };

  const [copiedId, setCopiedId] = useState(null);
  const copyCode = (share) => {
    navigator.clipboard?.writeText(share.inviteCode).catch(() => {});
    setCopiedId(share.id);
    setTimeout(() => setCopiedId((cur) => (cur === share.id ? null : cur)), 1500);
  };

  const connectedCount = shares.filter((s) => s.status === 'ACTIVE').length;

  return (
    <PlanModal title="Pink 주기 공유 관리" onClose={onClose} busy={redeeming || creating}>

        <div className="form-row">
          <label className="form-label">받은 코드로 연결하기</label>
          <div style={{ display: 'flex', gap: 8 }}>
            <input
              className="form-input"
              placeholder="8자리 코드 입력"
              value={redeemCode}
              onChange={(e) => setRedeemCode(e.target.value)}
              style={{ flex: 1 }}
            />
            <button type="button" className="btn-secondary" onClick={submitRedeem} disabled={redeeming || !redeemCode.trim()}>연결</button>
          </div>
          <p style={{ fontSize: '0.76rem', color: 'var(--color-text-3)', margin: '6px 0 0' }}>
            상대가 나에게 보내준 코드를 입력하면, 그 사람의 Pink 기록이 내 일정 캘린더에 보여요.
          </p>
          {redeemError && <p style={{ color: '#E03131', fontSize: '0.82rem', marginTop: 6 }}>{redeemError}</p>}
        </div>

        <hr style={{ border: 'none', borderTop: '1px solid var(--color-border)', margin: '4px 0 16px' }} />

        <div className="form-row">
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
            <label className="form-label" style={{ margin: 0 }}>내가 공유 중인 상대 ({connectedCount})</label>
            <button type="button" className="btn-secondary" onClick={submitCreate} disabled={creating}>+ 새 코드 발급</button>
          </div>
          <p style={{ fontSize: '0.76rem', color: 'var(--color-text-3)', margin: '6px 0 0' }}>
            코드는 한 명만 입력할 수 있어요. 여러 명과 공유하려면 코드를 여러 번 발급해서 각자에게 보내세요.
          </p>
          {createError && <p style={{ color: '#E03131', fontSize: '0.82rem', marginTop: 6 }}>{createError}</p>}

          <div className="comment-list" style={{ marginTop: 10 }}>
            {shares.map((s) => (
              <div key={s.id} className="comment-item">
                <div>
                  {s.status === 'PENDING' ? (
                    <>대기중 · 코드 <strong>{s.inviteCode}</strong> (상대가 입력하면 연결돼요)</>
                  ) : editingLabelId === s.id ? (
                    <input
                      className="form-input"
                      autoFocus
                      value={labelInput}
                      placeholder={s.viewerDisplayName}
                      onChange={(e) => setLabelInput(e.target.value)}
                      onBlur={() => submitLabel(s.id)}
                      onKeyDown={(e) => { if (e.key === 'Enter') e.currentTarget.blur(); }}
                    />
                  ) : (
                    <>연결됨 · {s.label || s.viewerDisplayName}</>
                  )}
                </div>
                <div className="comment-meta">
                  {s.status === 'PENDING' && (
                    <button type="button" className="btn-ghost" style={{ padding: '0 4px' }} onClick={() => copyCode(s)}>
                      {copiedId === s.id ? '복사됨' : '복사'}
                    </button>
                  )}
                  {s.status === 'ACTIVE' && editingLabelId !== s.id && (
                    <button type="button" className="btn-ghost" style={{ padding: '0 4px' }} onClick={() => startEditLabel(s)}>표시명 수정</button>
                  )}
                  <button type="button" className="btn-ghost" style={{ padding: '0 4px' }} onClick={() => onRevoke(s.id)}>
                    {s.status === 'PENDING' ? '코드 취소' : '연결 끊기'}
                  </button>
                </div>
              </div>
            ))}
            {shares.length === 0 && (
              <p style={{ fontSize: '0.82rem', color: 'var(--color-text-3)' }}>아직 공유 중인 상대가 없어요.</p>
            )}
          </div>
        </div>

        <div className="modal-actions">
          <span />
          <button type="button" className="btn-secondary" aria-disabled={redeeming || creating} onClick={() => closeUnlessBusy(onClose, redeeming || creating)?.()}>닫기</button>
        </div>
    </PlanModal>
  );
}

/* ── 캘린더 설정(멤버/초대/삭제) 모달 ── */
function CalendarSettingsModal({ calendar, myUserId, onClose, onUpdate, onDelete, onRemoveMember, onRegenerateInvite, onUpdateNickname }) {
  const [name, setName] = useState(calendar.calendarName);
  const isOwner = calendar.myRole === 'OWNER';
  const isMe = (userId) => userId === myUserId;
  const myMember = (calendar.members ?? []).find((m) => isMe(m.userId));
  const [nickname, setNickname] = useState(myMember?.nickname ?? '');
  useEffect(() => { setNickname(myMember?.nickname ?? ''); }, [myMember?.nickname]);

  const copyInvite = () => {
    navigator.clipboard?.writeText(calendar.inviteCode).catch(() => {});
  };

  const [kakaoError, setKakaoError] = useState('');
  /* 카카오톡 공유 - SDK는 이 설정 창이 열릴 때 미리 불러 두고(첫 화면은 기다리지 않음), 버튼을 누르면 한 번만 불러온 것을 쓴다.
     본인 카카오톡이 떠서 원하는 상대에게 직접 보내는 방식이라 별도 로그인/동의가 없다 */
  const [kakaoBusy, setKakaoBusy] = useState(Boolean(KAKAO_JS_KEY));
  useEffect(() => {
    if (!KAKAO_JS_KEY) return undefined;
    let alive = true;
    loadKakaoSdk().finally(() => { if (alive) setKakaoBusy(false); });
    return () => { alive = false; };
  }, []);
  const [shareOnce] = useState(() => createSingleFlight(shareInviteViaKakao));
  const shareViaKakao = async () => {
    setKakaoError('');
    setKakaoBusy(true);
    const ok = await shareOnce(calendar.calendarName, calendar.inviteCode, { jsKey: KAKAO_JS_KEY });
    setKakaoBusy(false);
    if (!ok) setKakaoError('카카오톡 공유를 열지 못했어요. 초대 코드를 복사해 보내 주세요.');
  };

  return (
    <PlanModal title="캘린더 설정" onClose={onClose}>

        <div className="form-row">
          <label className="form-label">캘린더 이름</label>
          <input
            className="form-input"
            value={name}
            onChange={(e) => setName(e.target.value)}
            disabled={!isOwner}
            onBlur={() => { if (isOwner && name.trim() && name !== calendar.calendarName) onUpdate({ calendarName: name.trim() }); }}
          />
        </div>

        <div className="form-row">
          <label className="form-label">초대 코드 (공유해서 함께 사용하세요)</label>
          <div className="invite-code-box invite-code-row">
            <span className="invite-code-value">{calendar.inviteCode}</span>
            <div className="invite-code-actions">
              <button type="button" className="btn-ghost" onClick={copyInvite}>복사</button>
              <button type="button" className="btn-ghost" onClick={shareViaKakao} disabled={kakaoBusy} aria-busy={kakaoBusy}>카카오톡 공유</button>
              {isOwner && <button type="button" className="btn-ghost" onClick={onRegenerateInvite}>재발급</button>}
            </div>
          </div>
          {kakaoError && (
            <p className="invite-share-warning" role="alert">
              <span className="invite-share-warning-icon" aria-hidden="true">!</span>
              {kakaoError}
            </p>
          )}
        </div>

        <div className="form-row">
          <label className="form-label">내 별명 (이 캘린더에서만 표시됩니다)</label>
          <input
            className="form-input"
            value={nickname}
            placeholder={myUserId}
            onChange={(e) => setNickname(e.target.value)}
            onBlur={() => { if (nickname !== (myMember?.nickname ?? '')) onUpdateNickname(nickname.trim()); }}
          />
        </div>

        <div className="form-row">
          <label className="form-label">멤버 ({calendar.members?.length ?? 0}명)</label>
          {(calendar.members ?? []).map((m) => (
            <div key={m.userId} className="member-row">
              <span style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                <span className="calendar-dot" style={{ background: m.color ?? '#3172E0', border: `2px solid ${m.color ?? '#3172E0'}` }} />
                {m.displayName || displayName(m.userId, m.nickname)}{isMe(m.userId) ? ' (나)' : ''}
              </span>
              <span style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                <span className="calendar-item-role">{m.memberRole === 'OWNER' ? '오너' : '멤버'}</span>
                {m.memberRole !== 'OWNER' && (isOwner || isMe(m.userId)) && (
                  <button type="button" className="btn-ghost" style={{ padding: '2px 6px' }} onClick={() => onRemoveMember(m.userId)}>
                    {isMe(m.userId) ? '나가기' : '제외'}
                  </button>
                )}
              </span>
            </div>
          ))}
        </div>

        <div className="modal-actions-split">
          {isOwner ? (
            <button type="button" className="btn-danger" onClick={onDelete}>캘린더 삭제</button>
          ) : (
            <button type="button" className="btn-danger" onClick={() => onRemoveMember(myUserId)}>캘린더 나가기</button>
          )}
          <button type="button" className="btn-secondary" onClick={onClose}>닫기</button>
        </div>
    </PlanModal>
  );
}

/* ── 일정 생성/수정 모달 ── */
function EventModal({ mode, initial, calendars, myUserId, api, onClose, onSaved, onDeleted }) {
  const [form, setForm] = useState(initial);
  const [comments, setComments] = useState([]);
  const [commentText, setCommentText] = useState('');
  const startLabelId = useId();
  const endLabelId = useId();
  const untilLabelId = useId();
  const [todos, setTodos] = useState([]);
  const [todoText, setTodoText] = useState('');
  const [todoDueDate, setTodoDueDate] = useState(null);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [members, setMembers] = useState([]);

  useEffect(() => {
    if (mode === 'edit') {
      api(`/events/${initial.id}/comments`).then(setComments).catch(() => {});
      api(`/events/${initial.id}/todos`).then(setTodos).catch(() => {});
    }
  }, [mode, initial.id, api]);

  useEffect(() => {
    if (!form.calendarId) { setMembers([]); return; }
    api(`/calendars/${form.calendarId}`).then((d) => setMembers(d.members ?? [])).catch(() => setMembers([]));
  }, [form.calendarId, api]);

  const set = (key, val) => setForm((f) => ({ ...f, [key]: val }));

  const toggleAssignee = (userId) => {
    setForm((f) => {
      const cur = f.assigneeUserIds ?? [];
      const next = cur.includes(userId) ? cur.filter((id) => id !== userId) : [...cur, userId];
      return { ...f, assigneeUserIds: next };
    });
  };

  const isRecurring = mode === 'create' && !!form.recurrenceType;

  /* 반복 유형을 바꾸는 순간 세부 옵션(요일/몇째주)을 시작일 기준 기본값으로 초기화 */
  const setRecurrenceType = (value) => {
    setForm((f) => {
      const start = stringToDate(f.startDt);
      if (value === 'WEEKLY') {
        return { ...f, recurrenceType: value, weekdays: start ? [start.getDay()] : [] };
      }
      if (value === 'MONTHLY') {
        const weekOfMonth = start ? Math.min(4, Math.ceil(start.getDate() / 7)) : 1;
        const dayOfWeek = start ? start.getDay() : 0;
        return { ...f, recurrenceType: value, monthlyMode: f.monthlyMode || 'DAY_OF_MONTH', weekOfMonth, dayOfWeek };
      }
      return { ...f, recurrenceType: value };
    });
  };

  const submit = async () => {
    if (!form.title?.trim() || !form.calendarId) return;
    if (isRecurring && !form.noEndDate && !form.recurrenceUntil) { setError('반복 종료일을 지정하거나 "끝없이 반복"을 선택해주세요.'); return; }
    setSaving(true);
    setError('');
    try {
      const payload = {
        calendarId: form.calendarId,
        title: form.title.trim(),
        memo: form.memo ?? '',
        startDt: toServerValue(form.startDt),
        endDt: toServerValue(form.endDt),
        allDayYn: form.allDayYn ?? 'N',
        color: form.color || null,
        assigneeUserIds: form.assigneeUserIds ?? [],
      };
      /* 상태는 수정 폼에서만 고른다 - 칸반 드래그와 같은 PUT /events/{id}의 status 필드 */
      if (mode === 'edit' && form.status) payload.status = form.status;
      if (isRecurring) {
        const recurrenceExtra = {};
        if (form.recurrenceType === 'WEEKLY') {
          recurrenceExtra.weekdays = (form.weekdays && form.weekdays.length > 0)
            ? form.weekdays
            : [stringToDate(form.startDt).getDay()];
        } else if (form.recurrenceType === 'MONTHLY') {
          recurrenceExtra.monthlyMode = form.monthlyMode ?? 'DAY_OF_MONTH';
          if (recurrenceExtra.monthlyMode === 'NTH_WEEKDAY') {
            recurrenceExtra.weekOfMonth = form.weekOfMonth ?? 1;
            recurrenceExtra.dayOfWeek = form.dayOfWeek ?? 0;
          }
        }
        await api('/events/recurrence-rules', {
          method: 'POST',
          body: JSON.stringify({
            ...payload,
            recurrenceType: form.recurrenceType,
            recurrenceUntil: form.noEndDate ? null : form.recurrenceUntil,
            ...recurrenceExtra,
            avoidWeekendYn: form.avoidWeekendYn ?? 'N',
            avoidHolidayYn: form.avoidHolidayYn ?? 'N',
            adjustDirection: form.adjustDirection ?? 'BEFORE',
          }),
        });
      } else if (mode === 'create') {
        await api('/events', { method: 'POST', body: JSON.stringify(payload) });
      } else {
        await api(`/events/${initial.id}`, { method: 'PUT', body: JSON.stringify(payload) });
      }
      onSaved();
      onClose();
    } catch (e) {
      setError(e.message);
    } finally {
      setSaving(false);
    }
  };

  const remove = async () => {
    if (!window.confirm(form.recurrenceGroupId ? '이 회차만 삭제할까요?' : '이 일정을 삭제할까요?')) return;
    await api(`/events/${initial.id}`, { method: 'DELETE' });
    onDeleted();
    onClose();
  };

  const removeSeries = async () => {
    if (!window.confirm('반복 일정 전체를 삭제할까요? 이 시리즈의 모든 회차가 삭제됩니다.')) return;
    const path = form.recurrenceRuleId
      ? `/events/recurrence-rules/${form.recurrenceRuleId}`
      : `/events/series/${form.recurrenceGroupId}`;
    await api(path, { method: 'DELETE' });
    onDeleted();
    onClose();
  };

  const addComment = async () => {
    if (!commentText.trim()) return;
    const saved = await api(`/events/${initial.id}/comments`, { method: 'POST', body: JSON.stringify({ content: commentText.trim() }) });
    setComments((c) => [...c, saved]);
    setCommentText('');
  };

  const deleteComment = async (commentId) => {
    await api(`/events/${initial.id}/comments/${commentId}`, { method: 'DELETE' });
    setComments((c) => c.filter((x) => x.id !== commentId));
  };

  const addTodo = async () => {
    if (!todoText.trim()) return;
    const saved = await api(`/events/${initial.id}/todos`, {
      method: 'POST',
      body: JSON.stringify({ content: todoText.trim(), dueDate: todoDueDate ? dateToString(todoDueDate, 'date') : null }),
    });
    setTodos((t) => [...t, saved]);
    setTodoText('');
    setTodoDueDate(null);
  };

  const toggleTodo = async (todo) => {
    const nextDoneYn = todo.doneYn === 'Y' ? 'N' : 'Y';
    const saved = await api(`/events/${initial.id}/todos/${todo.id}`, { method: 'PUT', body: JSON.stringify({ doneYn: nextDoneYn }) });
    setTodos((t) => t.map((x) => (x.id === todo.id ? saved : x)));
  };

  const deleteTodo = async (todoId) => {
    await api(`/events/${initial.id}/todos/${todoId}`, { method: 'DELETE' });
    setTodos((t) => t.filter((x) => x.id !== todoId));
  };

  return (
    <PlanModal
      onClose={onClose}
      busy={saving}
      wide
      title={(
        <>
          {mode === 'create' ? '새 일정' : '일정 수정'}
          {(form.recurrenceGroupId || form.recurrenceRuleId) && (
            <span style={{ marginLeft: 8, fontSize: '0.75rem', fontWeight: 600, color: 'var(--color-text-3)' }}>🔁 반복 일정</span>
          )}
        </>
      )}
    >

        <div className="form-row">
          <label className="form-label">캘린더</label>
          <select className="form-select" value={form.calendarId} onChange={(e) => set('calendarId', e.target.value)}>
            {calendars.map((c) => <option key={c.id} value={c.id}>{c.calendarName}</option>)}
          </select>
        </div>

        <div className="form-row">
          <label className="form-label">제목</label>
          <input className="form-input" value={form.title ?? ''} onChange={(e) => set('title', e.target.value)} autoFocus />
        </div>

        {mode === 'edit' && (
          <div className="form-row">
            <label className="form-label" htmlFor="event-status">상태</label>
            <select id="event-status" className="form-select" value={form.status ?? 'TODO'} onChange={(e) => set('status', e.target.value)}>
              {KANBAN_STATUS_COLUMNS.map(({ key, label }) => <option key={key} value={key}>{label}</option>)}
            </select>
          </div>
        )}

        <div className="form-row">
          <label className="form-label">라벨 색상</label>
          <div className="color-swatches">
            <div
              className={`color-swatch color-swatch-default${!form.color ? ' selected' : ''}`}
              title="캘린더 기본 색상"
              onClick={() => set('color', '')}
            >
              ✕
            </div>
            {CALENDAR_COLORS.map((c) => (
              <div
                key={c}
                className={`color-swatch${form.color === c ? ' selected' : ''}`}
                style={{ background: c }}
                onClick={() => set('color', c)}
              />
            ))}
          </div>
        </div>

        <div className="form-row">
          <label className="form-label">멤버</label>
          {members.length === 0 ? (
            <p className="form-assignee-empty">캘린더 멤버가 없습니다.</p>
          ) : (
            <div className="form-assignee-list">
              {members.map((m) => {
                const checked = (form.assigneeUserIds ?? []).includes(m.userId);
                return (
                  <label key={m.userId} className={`form-assignee-chip${checked ? ' checked' : ''}`}>
                    <input type="checkbox" checked={checked} onChange={() => toggleAssignee(m.userId)} />
                    {m.displayName || displayName(m.userId, m.nickname)}{m.userId === myUserId ? ' (나)' : ''}
                  </label>
                );
              })}
            </div>
          )}
        </div>

        <div className="form-row">
          <label className="form-check">
            <input type="checkbox" checked={form.allDayYn === 'Y'} onChange={(e) => set('allDayYn', e.target.checked ? 'Y' : 'N')} />
            하루 종일
          </label>
        </div>

        <div className="form-row-inline">
          <div className="form-row">
            <label className="form-label" id={startLabelId}>시작</label>
            <DatePicker
              aria-labelledby={startLabelId}
              mode={form.allDayYn === 'Y' ? 'date' : 'datetime'}
              selected={stringToDate(form.startDt)}
              onChange={(date) => set('startDt', form.allDayYn === 'Y'
                ? `${dateToString(date, 'date')}T00:00`
                : dateToString(date, 'datetime'))}
            />
          </div>
          <div className="form-row">
            <label className="form-label" id={endLabelId}>종료</label>
            <DatePicker
              aria-labelledby={endLabelId}
              mode={form.allDayYn === 'Y' ? 'date' : 'datetime'}
              selected={stringToDate(form.endDt)}
              onChange={(date) => set('endDt', form.allDayYn === 'Y'
                ? `${dateToString(date, 'date')}T23:59`
                : dateToString(date, 'datetime'))}
            />
          </div>
        </div>

        <div className="form-row">
          <label className="form-label">메모</label>
          <textarea className="form-textarea" value={form.memo ?? ''} onChange={(e) => set('memo', e.target.value)} placeholder="자세한 내용을 적어보세요" />
        </div>

        {mode === 'create' && (
          <div className="form-row">
            <label className="form-label">반복</label>
            <select className="form-select" value={form.recurrenceType ?? ''} onChange={(e) => setRecurrenceType(e.target.value)}>
              <option value="">반복 안 함</option>
              <option value="WEEKLY">매주</option>
              <option value="MONTHLY">매월</option>
              <option value="YEARLY">매년</option>
            </select>
          </div>
        )}

        {isRecurring && form.recurrenceType === 'WEEKLY' && (
          <div className="form-row">
            <label className="form-label">반복 요일</label>
            <div className="form-assignee-list">
              {WEEKDAY_LABELS.map((label, idx) => {
                const checked = (form.weekdays ?? []).includes(idx);
                return (
                  <label key={idx} className={`form-assignee-chip${checked ? ' checked' : ''}`}>
                    <input
                      type="checkbox"
                      checked={checked}
                      onChange={() => setForm((f) => {
                        const cur = f.weekdays ?? [];
                        const next = cur.includes(idx) ? cur.filter((w) => w !== idx) : [...cur, idx];
                        return { ...f, weekdays: next };
                      })}
                    />
                    {label}
                  </label>
                );
              })}
            </div>
          </div>
        )}

        {isRecurring && form.recurrenceType === 'MONTHLY' && (
          <div className="form-row" style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
            <label className="form-label">반복 기준</label>
            <label className="form-check">
              <input
                type="radio"
                name="monthlyMode"
                checked={(form.monthlyMode ?? 'DAY_OF_MONTH') === 'DAY_OF_MONTH'}
                onChange={() => set('monthlyMode', 'DAY_OF_MONTH')}
              />
              매월 {form.startDt ? stringToDate(form.startDt).getDate() : ''}일
            </label>
            <label className="form-check">
              <input
                type="radio"
                name="monthlyMode"
                checked={form.monthlyMode === 'NTH_WEEKDAY'}
                onChange={() => set('monthlyMode', 'NTH_WEEKDAY')}
              />
              매월
              <select
                className="form-select"
                style={{ marginLeft: 6 }}
                value={form.weekOfMonth ?? 1}
                onChange={(e) => setForm((f) => ({ ...f, monthlyMode: 'NTH_WEEKDAY', weekOfMonth: Number(e.target.value) }))}
              >
                <option value={1}>첫째주</option>
                <option value={2}>둘째주</option>
                <option value={3}>셋째주</option>
                <option value={4}>넷째주</option>
                <option value={-1}>마지막주</option>
              </select>
              <select
                className="form-select"
                style={{ marginLeft: 6 }}
                value={form.dayOfWeek ?? 0}
                onChange={(e) => setForm((f) => ({ ...f, monthlyMode: 'NTH_WEEKDAY', dayOfWeek: Number(e.target.value) }))}
              >
                {WEEKDAY_LABELS.map((label, idx) => <option key={idx} value={idx}>{label}요일</option>)}
              </select>
            </label>
          </div>
        )}

        {isRecurring && (
          <>
            <div className="form-row">
              <label className="form-label" id={untilLabelId}>반복 종료일</label>
              {form.noEndDate ? (
                <p style={{ fontSize: '0.85rem', color: 'var(--color-text-3)' }}>끝없이 반복돼요.</p>
              ) : (
                <DatePicker
                  mode="date"
                  aria-labelledby={untilLabelId}
                  selected={form.recurrenceUntil ? stringToDate(form.recurrenceUntil) : null}
                  onChange={(date) => set('recurrenceUntil', dateToString(date, 'date'))}
                />
              )}
              <label className="form-check" style={{ marginTop: 6 }}>
                <input type="checkbox" checked={!!form.noEndDate} onChange={(e) => set('noEndDate', e.target.checked)} />
                끝없이 반복
              </label>
            </div>
            <div className="form-row" style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
              <label className="form-check">
                <input type="checkbox" checked={form.avoidWeekendYn === 'Y'} onChange={(e) => set('avoidWeekendYn', e.target.checked ? 'Y' : 'N')} />
                주말과 겹치면 피하기
              </label>
              <label className="form-check">
                <input type="checkbox" checked={form.avoidHolidayYn === 'Y'} onChange={(e) => set('avoidHolidayYn', e.target.checked ? 'Y' : 'N')} />
                공휴일과 겹치면 피하기
              </label>
            </div>
            {(form.avoidWeekendYn === 'Y' || form.avoidHolidayYn === 'Y') && (
              <div className="form-row">
                <label className="form-label">이동 방향</label>
                <select className="form-select" value={form.adjustDirection ?? 'BEFORE'} onChange={(e) => set('adjustDirection', e.target.value)}>
                  <option value="BEFORE">이전 영업일로 (예: 월급일)</option>
                  <option value="AFTER">이후 영업일로</option>
                </select>
              </div>
            )}
          </>
        )}

        {error && <p style={{ color: '#E03131', fontSize: '0.82rem' }}>{error}</p>}

        {mode === 'edit' && (
          <div className="form-row">
            <label className="form-label">할 일</label>
            <div className="todo-list">
              {todos.map((t) => {
                const overdue = t.dueDate && t.doneYn !== 'Y' && t.dueDate < dateKey(new Date());
                return (
                  <div key={t.id} className={`todo-item${t.doneYn === 'Y' ? ' done' : ''}`}>
                    <label className="todo-item-check">
                      <input type="checkbox" checked={t.doneYn === 'Y'} onChange={() => toggleTodo(t)} />
                      <span className="todo-item-content">{t.content}</span>
                      {t.dueDate && (
                        <span className={`todo-item-due${overdue ? ' overdue' : ''}`}>~{shortDate(t.dueDate)}까지</span>
                      )}
                    </label>
                    <button type="button" className="btn-ghost" style={{ padding: '0 4px' }} onClick={() => deleteTodo(t.id)}>삭제</button>
                  </div>
                );
              })}
              {todos.length === 0 && <p style={{ fontSize: '0.8rem', color: 'var(--color-text-3)' }}>할 일이 없습니다.</p>}
            </div>
            <div className="comment-input-row">
              <input className="form-input" value={todoText} onChange={(e) => setTodoText(e.target.value)} placeholder="할 일 추가" onKeyDown={(e) => e.key === 'Enter' && addTodo()} />
              <DatePicker mode="date" aria-label="할 일 마감일" selected={todoDueDate} onChange={setTodoDueDate} />
              <button type="button" className="btn-secondary" onClick={addTodo}>추가</button>
            </div>
          </div>
        )}

        {mode === 'edit' && (
          <div className="form-row">
            <label className="form-label">댓글</label>
            <div className="comment-list">
              {comments.map((c) => (
                <div key={c.id} className="comment-item">
                  <div>{c.content}</div>
                  <div className="comment-meta">
                    {c.creator}
                    {c.creator === myUserId && (
                      <button type="button" className="btn-ghost" style={{ padding: '0 4px', marginLeft: 6 }} onClick={() => deleteComment(c.id)}>삭제</button>
                    )}
                  </div>
                </div>
              ))}
              {comments.length === 0 && <p style={{ fontSize: '0.8rem', color: 'var(--color-text-3)' }}>댓글이 없습니다.</p>}
            </div>
            <div className="comment-input-row">
              <input className="form-input" value={commentText} onChange={(e) => setCommentText(e.target.value)} placeholder="댓글 남기기" onKeyDown={(e) => e.key === 'Enter' && addComment()} />
              <button type="button" className="btn-secondary" onClick={addComment}>등록</button>
            </div>
          </div>
        )}

        <div className="modal-actions-split">
          {mode === 'edit' ? (
            (form.recurrenceGroupId || form.recurrenceRuleId) ? (
              <div style={{ display: 'flex', gap: 8 }}>
                <button type="button" className="btn-danger" onClick={remove}>이 일정만 삭제</button>
                <button type="button" className="btn-danger" onClick={removeSeries}>반복 전체 삭제</button>
              </div>
            ) : (
              <button type="button" className="btn-danger" onClick={remove}>삭제</button>
            )
          ) : <span />}
          <div style={{ display: 'flex', gap: 8 }}>
            <button type="button" className="btn-secondary" aria-disabled={saving} onClick={() => closeUnlessBusy(onClose, saving)?.()}>취소</button>
            <button type="button" className="btn-primary" onClick={submit} disabled={saving}>{saving ? '저장 중...' : '저장'}</button>
          </div>
        </div>
    </PlanModal>
  );
}

/* ── 메인 앱 ── */
export default function App() {
  /* 액세스 토큰은 메모리(state)에만 둔다. URL 파라미터 → SSO 자동 로그인(silent) 순으로 채우고,
     만료·로그아웃 처리는 4개 앱 공용 세션 훅이 맡는다 */
  const { accessToken, checking: ssoChecking, loginStalled, api: sessionApi, logout: handleLogout, expire: expireSession } = useAuthSession(GATEWAY_URL);
  const [showWithdrawal, setShowWithdrawal] = useState(false);
  /* 화면 테마(시스템/라이트/다크)는 계정 단위 설정이다. 훅이 <html>에 data-theme와 color-scheme을 붙이고,
     설정 API가 없거나 실패하면 SYSTEM으로 동작한다 */
  const { mode: themeMode, resolved: resolvedTheme, setMode: setThemeMode } = useThemePreference({ accessToken, api: sessionApi });
  /* 표시 토글/생리 주기 수동값은 개인화 설정으로 DB(pl_user_settings)에 저장 - 기기 바뀌어도 유지됨.
     로드 전까지는 전부 켠 상태를 기본값으로 사용(백엔드 defaults()와 동일) */
  const [showHolidays, setShowHolidays] = useState(true);
  const [showAnniversaries, setShowAnniversaries] = useState(true);
  const [showPeriod, setShowPeriod] = useState(true);
  const [defaultCycleLength, setDefaultCycleLength] = useState(null);
  const [historyCycleCount, setHistoryCycleCount] = useState(null);
  const [dueDateNotification, setDueDateNotification] = useState(true);
  const [notificationTime, setNotificationTime] = useState('09:00');
  const [calendars, setCalendars] = useState([]);
  const [visibleIds, setVisibleIds] = useState([]);
  const [events, setEvents] = useState([]);
  /* 칸반 보드는 캘린더 탭의 cursor(보고 있는 달)와 무관하게 독립된 기간 검색조건을 가진다.
     기본값: 오늘 기준 -1개월(밀린 할 일 포함) ~ +3개월 */
  const [kanbanFrom, setKanbanFrom] = useState(() => { const d = new Date(); d.setMonth(d.getMonth() - 1); return d; });
  const [kanbanTo, setKanbanTo] = useState(() => { const d = new Date(); d.setMonth(d.getMonth() + 3); return d; });
  const [kanbanEvents, setKanbanEvents] = useState([]);
  const [holidays, setHolidays] = useState([]);
  const [periodDays, setPeriodDays] = useState([]);
  const [periodMarkers, setPeriodMarkers] = useState([]);
  const [sharedPeriodDays, setSharedPeriodDays] = useState([]);
  const [periodShares, setPeriodShares] = useState([]);
  const [showShareModal, setShowShareModal] = useState(false);
  const [cursor, setCursor] = useState(() => { const d = new Date(); d.setDate(1); return d; });
  const [activeView, setActiveView] = useState('events'); /* 'events' | 'period' - 일정 캘린더와 생리 캘린더를 완전히 분리된 화면으로 전환 */
  const [eventModal, setEventModal] = useState(null); /* { mode, initial } | null */
  const [addCalModal, setAddCalModal] = useState(null); /* null | 'create' | 'join' */
  const [showRecurrenceManager, setShowRecurrenceManager] = useState(false);
  const [showPeriodModal, setShowPeriodModal] = useState(false);
  const [periodEditId, setPeriodEditId] = useState(null);
  const [periodCreateDate, setPeriodCreateDate] = useState(null); /* 생리 캘린더에서 날짜를 클릭해 새 기록을 추가할 때 그 날짜를 prefill */
  const [settingsCalId, setSettingsCalId] = useState(null);
  const [loading, setLoading] = useState(false);
  const [eventsLoading, setEventsLoading] = useState(false);
  const compact = useCompactLayout();
  /* 좁은 화면에서 강조할 고른 날. 보고 있는 달 밖이면 오늘(같은 달일 때) 또는 1일로 대신한다 */
  const [selectedDay, setSelectedDay] = useState(() => new Date());
  /* 좁은 화면에서 날짜를 눌러 연 그날 창의 날(null이면 닫힘) */
  const [daySheetDay, setDaySheetDay] = useState(null);
  /* 캘린더 목록을 못 받았을 때 "참여 중인 캘린더가 없어요"를 보이면 사용자가 캘린더를 또 만들게 된다 */
  const [calendarsFailed, setCalendarsFailed] = useState(false);
  /* 날짜 사진: 보이는 캘린더별 photo-covers 응답({ [calendarId]: CoverResponse[] | null })과 연 시트의 날 */
  const [photoCovers, setPhotoCovers] = useState({});
  const [photoSheetDay, setPhotoSheetDay] = useState(null);

  /* 테마 포인트 컬러 - 다크모드와 무관한 별도 축. myworld-auth의 전역 개인화 설정(UserPreference)에
     저장되어 기기가 바뀌어도 유지된다 (4개 앱 공용 훅) */
  const [accentColor, handleChangeAccentColor] = useAccentColor(GATEWAY_URL, accessToken, 'planAccentColor');
  const [logoIconUrl, setLogoIconUrl] = useState(null);

  const api = usePlanApi(sessionApi);
  const myUserId = useMemo(() => decodeJwtPayload(accessToken)?.sub ?? '', [accessToken]);

  /* 웹앱 아이콘 - plan은 사용자별 업로드 없이 관리자가 설정한 전역 기본 아이콘만 쓰지만,
     manifest link는 여전히 사용자별 동적 엔드포인트를 가리켜야 한다(같은 백엔드 fallback 체인을 타므로
     관리자가 아이콘을 올리면 여기서도 그대로 반영됨) - blob: URL은 안드로이드 WebAPK 백그라운드
     갱신이 원래 manifest URL을 재조회하는 방식이라 반드시 실 네트워크 URL이어야 함 */
  useEffect(() => {
    if (!myUserId) return;
    const manifestLink = document.querySelector('link[rel="manifest"]');
    const manifestUrl = `${GATEWAY_URL}/api/v1/users/${myUserId}/icon/manifest?app=plan`;
    if (manifestLink) manifestLink.href = manifestUrl;

    /* apple-touch-icon(iOS)은 manifest를 안 보므로, manifest가 고른 아이콘을 그대로 재사용해 교체.
       헤더 로고도 같은 아이콘(관리자가 설정한 전역 기본 아이콘)으로 맞춘다 - SVG 정적 폴백까지는
       굳이 헤더에 반영하지 않고, 실제 업로드된 PNG가 있을 때만 로고를 바꾼다 */
    fetch(manifestUrl)
      .then((res) => (res.ok ? res.json() : null))
      .then((manifest) => {
        const icon192 = manifest?.icons?.find((i) => i.sizes === '192x192');
        if (icon192?.type === 'image/png') {
          const touchIcon = document.querySelector('link[rel="apple-touch-icon"]');
          if (touchIcon) touchIcon.href = icon192.src;
          setLogoIconUrl(icon192.src);
        }
      })
      .catch(() => {});
  }, [myUserId]);

  useEffect(() => {
    if (!accessToken) return;
    api('/settings').then((s) => {
      setShowHolidays(s.showHolidaysYn !== 'N');
      setShowAnniversaries(s.showAnniversariesYn !== 'N');
      setShowPeriod(s.showPeriodYn !== 'N');
      setDefaultCycleLength(s.defaultCycleLength ?? null);
      setHistoryCycleCount(s.historyCycleCount ?? null);
      setDueDateNotification(s.dueDateNotificationYn !== 'N');
      setNotificationTime(s.notificationTime ? s.notificationTime.slice(0, 5) : '09:00');
    }).catch(() => {});
  }, [accessToken, api]);

  /* 표시 토글/생리 주기/알림 개인화 설정을 DB에 저장 - 바뀐 필드만 override로 넘기고 나머지는 현재 상태값 그대로 전송 */
  const saveSettings = useCallback(async (overrides) => {
    return api('/settings', {
      method: 'PUT',
      body: JSON.stringify({
        showHolidaysYn: showHolidays ? 'Y' : 'N',
        showAnniversariesYn: showAnniversaries ? 'Y' : 'N',
        showPeriodYn: showPeriod ? 'Y' : 'N',
        defaultCycleLength,
        historyCycleCount,
        dueDateNotificationYn: dueDateNotification ? 'Y' : 'N',
        notificationTime,
        ...overrides,
      }),
    });
  }, [api, showHolidays, showAnniversaries, showPeriod, defaultCycleLength, historyCycleCount, dueDateNotification, notificationTime]);

  const year = cursor.getFullYear();
  const month = cursor.getMonth();

  const loadCalendars = useCallback(async () => {
    const data = await api('/calendars');
    setCalendars(data);
    setVisibleIds((prev) => {
      const ids = data.map((c) => c.id);
      const merged = prev.filter((id) => ids.includes(id));
      const newOnes = ids.filter((id) => !prev.includes(id));
      return prev.length === 0 ? ids : [...merged, ...newOnes];
    });
  }, [api]);

  const loadEvents = useCallback(async () => {
    const rangeStart = new Date(year, month - 1, 25);
    const rangeEnd   = new Date(year, month + 2, 5);
    const from = `${dateKey(rangeStart)}T00:00:00`;
    const to   = `${dateKey(rangeEnd)}T23:59:59`;
    const data = await api(`/events?from=${from}&to=${to}`);
    setEvents(data);
  }, [api, year, month]);

  const loadKanbanEvents = useCallback(async () => {
    const from = `${dateKey(kanbanFrom)}T00:00:00`;
    const to   = `${dateKey(kanbanTo)}T23:59:59`;
    const data = await api(`/events?from=${from}&to=${to}`);
    setKanbanEvents(data);
  }, [api, kanbanFrom, kanbanTo]);

  const resetKanbanRange = () => {
    const from = new Date(); from.setMonth(from.getMonth() - 1);
    const to = new Date(); to.setMonth(to.getMonth() + 3);
    setKanbanFrom(from);
    setKanbanTo(to);
  };

  const loadHolidays = useCallback(async () => {
    const rangeStart = new Date(year, month - 1, 25);
    const rangeEnd   = new Date(year, month + 2, 5);
    const data = await api(`/holidays?from=${dateKey(rangeStart)}&to=${dateKey(rangeEnd)}`);
    setHolidays(data);
  }, [api, year, month]);

  const loadPeriodDays = useCallback(async () => {
    const rangeStart = new Date(year, month - 1, 25);
    const rangeEnd   = new Date(year, month + 2, 5);
    const data = await api(`/period/predictions?from=${dateKey(rangeStart)}&to=${dateKey(rangeEnd)}`);
    setPeriodDays(data);
  }, [api, year, month]);

  const loadPeriodMarkers = useCallback(async () => {
    const data = await api('/period/markers');
    setPeriodMarkers(data);
  }, [api]);

  const loadPeriodShares = useCallback(async () => {
    const data = await api('/period/shares');
    setPeriodShares(data);
  }, [api]);

  /* 캘린더와 무관하게, 1:1 코드로 나와 연결된 상대들의 생리 기간을 그대로 받아온다 */
  const loadSharedPeriods = useCallback(async () => {
    const rangeStart = new Date(year, month - 1, 25);
    const rangeEnd   = new Date(year, month + 2, 5);
    const from = dateKey(rangeStart);
    const to   = dateKey(rangeEnd);
    const data = await api(`/period/shared?from=${from}&to=${to}`).catch(() => []);
    setSharedPeriodDays(data);
  }, [api, year, month]);

  useEffect(() => {
    if (!accessToken) return;
    setLoading(true);
    setCalendarsFailed(false);
    loadCalendars()
      .catch(() => setCalendarsFailed(true))
      .finally(() => setLoading(false));
  }, [accessToken, loadCalendars]);

  const retryCalendars = () => {
    setLoading(true);
    setCalendarsFailed(false);
    loadCalendars()
      .catch(() => setCalendarsFailed(true))
      .finally(() => setLoading(false));
  };

  useEffect(() => {
    if (!accessToken || calendars.length === 0) return;
    setEventsLoading(true);
    loadEvents()
      .catch(() => {})
      .finally(() => setEventsLoading(false));
  }, [accessToken, calendars.length, loadEvents]);

  useEffect(() => {
    if (!accessToken || calendars.length === 0) return;
    loadKanbanEvents().catch(() => {});
  }, [accessToken, calendars.length, loadKanbanEvents]);

  useEffect(() => {
    if (!accessToken) return;
    loadHolidays().catch(() => {});
  }, [accessToken, loadHolidays]);

  useEffect(() => {
    if (!accessToken) return;
    loadPeriodDays().catch(() => {});
    loadPeriodMarkers().catch(() => {});
    loadPeriodShares().catch(() => {});
  }, [accessToken, loadPeriodDays, loadPeriodMarkers, loadPeriodShares]);

  useEffect(() => {
    if (!accessToken) return;
    loadSharedPeriods().catch(() => {});
  }, [accessToken, loadSharedPeriods]);

  /* 보고 있는 달의 격자 범위로 보이는 캘린더마다 대표사진을 받는다. 실패한 캘린더는 null로 두고 건너뛴다 -
     사진은 곁들이는 정보라 실패해도 화면 오류를 만들지 않는다 */
  useEffect(() => {
    if (!accessToken || visibleIds.length === 0) { setPhotoCovers({}); return undefined; }
    let active = true;
    const { from, to } = monthGridRange(year, month);
    Promise.all(visibleIds.map((id) => api(`/calendars/${id}/photo-covers?from=${from}&to=${to}`)
      .then((covers) => [id, covers], () => [id, null])))
      .then((entries) => { if (active) setPhotoCovers(Object.fromEntries(entries)); });
    return () => { active = false; };
  }, [accessToken, api, visibleIds, year, month]);

  /* 시트에서 사진을 올리거나 대표를 바꾸거나 지운 뒤: 그 캘린더의 그날 대표만 다시 받아 월 칸을 바꾼다 */
  const refreshDayCover = useCallback((calendarId, date) => {
    const day = dateKey(date);
    api(`/calendars/${calendarId}/photo-covers?from=${day}&to=${day}`)
      .then((fresh) => setPhotoCovers((prev) => ({ ...prev, [calendarId]: replaceDayCover(prev[calendarId], day, fresh) })))
      .catch(() => {});
  }, [api]);

  /* 같은 날 대표가 여럿이면 /calendars 응답 순서에서 앞선 캘린더 것 */
  const visibleCalendars = useMemo(() => calendars.filter((c) => visibleIds.includes(c.id)), [calendars, visibleIds]);
  const photosByDay = useMemo(
    () => mergeDayCovers(visibleCalendars.map((c) => c.id), photoCovers, GATEWAY_URL),
    [visibleCalendars, photoCovers],
  );

  const eventsByDay = useMemo(() => {
    const map = {};
    const colorOf = (calId) => calendars.find((c) => c.id === calId)?.color ?? '#3172E0';
    for (const ev of events) {
      if (!visibleIds.includes(ev.calendarId)) continue;
      const start = new Date(ev.startDt);
      const end   = new Date(ev.endDt);
      const cursorD = new Date(start.getFullYear(), start.getMonth(), start.getDate());
      const endD    = new Date(end.getFullYear(), end.getMonth(), end.getDate());
      const withColor = { ...ev, color: ev.color || colorOf(ev.calendarId) };
      while (cursorD <= endD) {
        const key = dateKey(cursorD);
        (map[key] ??= []).push(withColor);
        cursorD.setDate(cursorD.getDate() + 1);
      }
    }
    for (const key of Object.keys(map)) {
      map[key].sort(compareDayEvents);
    }
    return map;
  }, [events, visibleIds, calendars]);

  const holidaysByDay = useMemo(() => {
    const map = {};
    for (const h of holidays) {
      if (h.isHoliday === 'Y' && !showHolidays) continue;
      if (h.isHoliday !== 'Y' && !showAnniversaries) continue;
      /* getRestDeInfo/getHoliDeInfo가 같은 날짜를 중복 제공하는 경우가 있어 이름 기준으로 중복 제거 */
      const list = (map[h.locdate] ??= []);
      if (!list.some((x) => x.dateName === h.dateName)) list.push(h);
    }
    return map;
  }, [holidays, showHolidays, showAnniversaries]);

  const periodByDay = useMemo(() => {
    const map = {};
    if (!showPeriod) return map;
    for (const p of periodDays) {
      (map[p.date] ??= []).push(p);
    }
    return map;
  }, [periodDays, showPeriod]);

  /* 1:1 코드로 연결된 상대의 생리 기간을 시작일 칸 하나에만 한 줄로 얹는다.
     캘린더와 무관하므로 visibleIds(솔로 뷰) 필터링은 더 이상 적용하지 않는다 */
  const sharedPeriodByDay = useMemo(() => {
    const map = {};
    if (!showPeriod) return map;
    for (const p of sharedPeriodDays) {
      (map[p.startDate] ??= []).push(p);
    }
    return map;
  }, [sharedPeriodDays, showPeriod]);

  /* 생리 캘린더 탭 전용 - 일정 캘린더의 "생리 주기 표시" 토글과 무관하게 항상 보여줘야 하므로 showPeriod로 걸러내지 않음 */
  const periodByDayAll = useMemo(() => {
    const map = {};
    for (const p of periodDays) {
      (map[p.date] ??= []).push(p);
    }
    return map;
  }, [periodDays]);

  const toggleVisible = (id) => setVisibleIds((v) => (v.includes(id) ? v.filter((x) => x !== id) : [...v, id]));
  const soloCalendar = (id) => setVisibleIds([id]); /* 이 캘린더만 남기고 나머지는 숨김 - "관리 화면"처럼 단독으로 보기 위함 */
  const showAllCalendars = () => setVisibleIds(calendars.map((c) => c.id));

  /* 그리드 가장자리에 채워지는 전월말/익월초 날짜를 클릭했을 때 - 그 날짜로 새 일정을 만들지 않고 해당 월로 이동만 시킨다 */
  const gotoMonth = (date) => setCursor(new Date(date.getFullYear(), date.getMonth(), 1));

  /* 칸반 보드에서 카드를 다른 칸으로 드롭했을 때 - id가 가상 회차여도 서버가 알아서 실체화 후 상태를 저장한다 */
  const updateEventStatus = async (eventId, status) => {
    await api(`/events/${eventId}`, { method: 'PUT', body: JSON.stringify({ status }) });
    await loadKanbanEvents();
  };

  /* 일정 모달은 캘린더/칸반 어느 쪽에서 열렸든 저장·삭제 시 두 목록을 함께 새로고침한다 */
  const refreshEvents = async () => {
    await Promise.all([loadEvents(), loadKanbanEvents()]);
  };

  const openCreateEvent = (date) => {
    if (calendars.length === 0) { setAddCalModal('create'); return; }
    const dstr = dateKey(date);
    /* 캘린더 하나만 단독으로 보고 있는 중이면 새 일정도 그 캘린더로 기본 지정 */
    const defaultCalendarId = visibleIds.length === 1 ? visibleIds[0] : calendars[0].id;
    setEventModal({
      mode: 'create',
      initial: {
        calendarId: defaultCalendarId, title: '', memo: '', startDt: `${dstr}T09:00`, endDt: `${dstr}T10:00`, allDayYn: 'N', color: '',
        assigneeUserIds: [],
        recurrenceType: '', recurrenceUntil: '', noEndDate: false, avoidWeekendYn: 'N', avoidHolidayYn: 'N', adjustDirection: 'BEFORE',
        weekdays: [], monthlyMode: 'DAY_OF_MONTH', weekOfMonth: 1, dayOfWeek: 0,
      },
    });
  };

  /* 좁은 화면: 날짜를 누르면 그 날을 고르고 그날 창을 연다 */
  const openDaySheet = (d) => { setSelectedDay(d); setDaySheetDay(d); };
  /* 그날 창이 사라지면 누른 날짜 칸으로 포커스를 돌려준다. 다른 달 칸이었으면 달을 넘긴 뒤의 같은 날 칸이다 */
  const focusDayCell = (d) => {
    document.querySelector(`.calendar-cell[data-day="${dateKey(d)}"]`)?.focus();
  };
  /*
   * 그날 창을 먼저 닫아(포커스가 날짜 칸으로 돌아온 뒤) 일정 모달을 연다. 그래야 모달이 날짜 칸을
   * 연 요소로 기억해 닫을 때 그 칸으로 포커스를 돌려준다
   */
  const closeDaySheetThen = (open) => {
    flushSync(() => setDaySheetDay(null));
    open();
  };

  /*
   * 달력 막대로 연 수정 창이면 닫은 뒤 포커스를 둘 일정 id·날짜 칸을 기억한다. 닫을 때는 PlanModal이 연 막대로 돌려주고,
   * 저장·삭제로 막대가 다시 그려져 포커스가 BODY로 빠지면 같은 일정의 새 막대(없으면 그 날짜 칸)로 옮긴다.
   * 그날 창·칸반·딥링크로 열면 기억하지 않는다(그날 창은 날짜 칸으로 돌아가는 기존 규칙 그대로)
   */
  const eventReturnRef = useRef(null);
  const [eventRefocusTick, setEventRefocusTick] = useState(0);
  const openEditEventFromGrid = (ev, key) => {
    openEditEvent(ev);
    eventReturnRef.current = { eventId: ev.id, dayKey: key };
  };
  const refreshAfterEventChange = async () => {
    try {
      await refreshEvents();
    } finally {
      setEventRefocusTick((n) => n + 1);
    }
  };

  useEffect(() => {
    const target = eventReturnRef.current;
    if (eventModal || !target || !focusLost(document.activeElement, document.body)) return;
    eventReturnTarget(document, target.eventId, target.dayKey, FOCUSABLE)?.focus();
  }, [eventModal, eventRefocusTick]);

  const openEditEvent = (ev) => {
    eventReturnRef.current = null;
    setEventModal({ mode: 'edit', initial: { ...ev, assigneeUserIds: (ev.assignees ?? []).map((a) => a.userId) } });
  };

  /* 푸시 알림 클릭(?eventId=...) 딥링크 - 로그인 완료 후 한 번만 해당 일정을 열어준다 */
  useEffect(() => {
    if (!accessToken) return;
    const targetEventId = new URLSearchParams(window.location.search).get('eventId');
    if (!targetEventId) return;
    window.history.replaceState({}, '', window.location.pathname);
    api(`/events/${targetEventId}`).then(openEditEvent).catch(() => {});
  }, [accessToken, api]);

  /* 카카오톡 공유 링크(?joinCode=...) 딥링크 - 로그인 완료 후 참여 모달을 코드가 채워진 채로 열어준다 */
  const [joinCodePrefill, setJoinCodePrefill] = useState('');
  useEffect(() => {
    if (!accessToken) return;
    const targetJoinCode = new URLSearchParams(window.location.search).get('joinCode');
    if (!targetJoinCode) return;
    window.history.replaceState({}, '', window.location.pathname);
    setJoinCodePrefill(targetJoinCode);
    setAddCalModal('join');
  }, [accessToken]);

  const settingsCalendarFull = useMemo(() => {
    if (!settingsCalId) return null;
    return calendars.find((c) => c.id === settingsCalId) ?? null;
  }, [settingsCalId, calendars]);

  const [settingsDetail, setSettingsDetail] = useState(null);
  useEffect(() => {
    if (!settingsCalId) { setSettingsDetail(null); return; }
    api(`/calendars/${settingsCalId}`).then(setSettingsDetail).catch(() => {});
  }, [settingsCalId, api]);

  const today = new Date();
  const shownDay = selectedDay.getFullYear() === year && selectedDay.getMonth() === month
    ? selectedDay
    : today.getFullYear() === year && today.getMonth() === month ? today : new Date(year, month, 1);
  const shownDayKey = dateKey(shownDay);

  const isLoggedIn = !!accessToken;

  if (ssoChecking || !isLoggedIn) {
    const goLogin = () => redirectToLogin(AUTH_UI_URL, window.location.origin + window.location.pathname + window.location.search);
    return <LoginRequired checking={ssoChecking} stalled={loginStalled} onLogin={goLogin} />;
  }

  const primaryColor = resolveAccentColor(accentColor, resolvedTheme === 'dark');

  return (
    <div
      className="app-layout"
      style={{ '--color-primary': primaryColor, '--color-primary-hover': darkenHex(primaryColor) }}
    >
      <AppHeader
        logo="P"
        logoIconUrl={logoIconUrl}
        serviceName="Plan"
        activeService="plan"
        moreChildren={
          <div className="plan-more-extras">
            <ThemeModeControl mode={themeMode} onChange={setThemeMode} className="plan-theme-mode" />
            <div className="plan-more-icons">
              <ThemeColorPicker accentColor={accentColor} onChange={handleChangeAccentColor} />
              <NotificationBell api={api} />
            </div>
          </div>
        }
        moreActions={[
          { key: 'logout', label: '로그아웃', onClick: handleLogout },
          { key: 'withdraw', label: '회원 탈퇴', onClick: () => setShowWithdrawal(true) },
        ]}
      >
        <OnboardingGuide steps={PLAN_TOUR_STEPS} />
      </AppHeader>
      {showWithdrawal && (
        <WithdrawalDialog api={sessionApi} onClose={() => setShowWithdrawal(false)}
                          onWithdrawn={() => { setShowWithdrawal(false); expireSession(); }} />
      )}

      <main className="plan-main">
        <div className="plan-view-tabs">
          <button type="button" className={`plan-view-tab${activeView === 'events' ? ' active' : ''}`} onClick={() => setActiveView('events')}>일정 캘린더</button>
          <button type="button" className={`plan-view-tab${activeView === 'kanban' ? ' active' : ''}`} onClick={() => setActiveView('kanban')}>칸반 보드</button>
          <button type="button" className={`plan-view-tab${activeView === 'period' ? ' active' : ''}`} onClick={() => setActiveView('period')}>Pink 캘린더</button>
        </div>

        {activeView === 'events' && (
          <>
            <div className="plan-toolbar calendar-toolbar">
              <div className="plan-toolbar-left" data-tour="calendar-nav">
                <button type="button" className="icon-btn" aria-label="이전 달" onClick={() => setCursor((c) => new Date(c.getFullYear(), c.getMonth() - 1, 1))}><ChevronIcon direction="left" /></button>
                <span className="plan-month-label">{year}년 {month + 1}월</span>
                <button type="button" className="icon-btn" aria-label="다음 달" onClick={() => setCursor((c) => new Date(c.getFullYear(), c.getMonth() + 1, 1))}><ChevronIcon direction="right" /></button>
                <button type="button" className="btn-ghost" onClick={() => setCursor(() => { const d = new Date(); d.setDate(1); return d; })}>오늘</button>
              </div>
              <div className="plan-toolbar-right">
                <PlanOptionsMenu
                  calendars={calendars}
                  visibleIds={visibleIds}
                  onToggleVisible={toggleVisible}
                  onSolo={soloCalendar}
                  onShowAll={showAllCalendars}
                  activeCalendarId={settingsCalId}
                  onSelectSettings={setSettingsCalId}
                  onAdd={() => setAddCalModal('create')}
                  showHolidays={showHolidays}
                  onToggleShowHolidays={(e) => { const v = e.target.checked; setShowHolidays(v); saveSettings({ showHolidaysYn: v ? 'Y' : 'N' }).catch(() => {}); }}
                  showAnniversaries={showAnniversaries}
                  onToggleShowAnniversaries={(e) => { const v = e.target.checked; setShowAnniversaries(v); saveSettings({ showAnniversariesYn: v ? 'Y' : 'N' }).catch(() => {}); }}
                  showPeriod={showPeriod}
                  onToggleShowPeriod={(e) => { const v = e.target.checked; setShowPeriod(v); saveSettings({ showPeriodYn: v ? 'Y' : 'N' }).catch(() => {}); }}
                  dueDateNotification={dueDateNotification}
                  onToggleDueDateNotification={(e) => { const v = e.target.checked; setDueDateNotification(v); saveSettings({ dueDateNotificationYn: v ? 'Y' : 'N' }).catch(() => {}); }}
                  notificationTime={notificationTime}
                  onChangeNotificationTime={(e) => { const v = e.target.value; setNotificationTime(v); saveSettings({ notificationTime: v }).catch(() => {}); }}
                  onShowRecurrenceManager={() => setShowRecurrenceManager(true)}
                />
                {compact && (
                  <button type="button" className="icon-btn toolbar-new-event" data-tour="new-event" aria-label="새 일정" title="새 일정" onClick={() => openCreateEvent(new Date())}>
                    <PlusIcon />
                  </button>
                )}
              </div>
            </div>

            {calendarsFailed && calendars.length === 0 && !loading ? (
              <div className="empty-state" role="alert">
                <p>캘린더를 불러오지 못했어요. 잠시 후 다시 시도해 주세요.</p>
                <button type="button" className="btn-primary" onClick={retryCalendars}>다시 시도</button>
              </div>
            ) : calendars.length === 0 && sharedPeriodDays.length === 0 && !loading ? (
              <div className="empty-state">
                <p style={{ fontSize: '2rem', margin: 0 }}>📅</p>
                <p>아직 참여 중인 캘린더가 없어요.</p>
                <div style={{ display: 'flex', gap: 8 }}>
                  <button type="button" className="btn-primary" onClick={() => setAddCalModal('create')}>캘린더 만들기</button>
                  <button type="button" className="btn-secondary" onClick={() => setAddCalModal('join')}>초대 코드로 참여</button>
                </div>
              </div>
            ) : (
              <div className="calendar-wrap">
                <CalendarGrid
                  year={year} month={month}
                  eventsByDay={eventsByDay} holidaysByDay={holidaysByDay} periodByDay={periodByDay} sharedPeriodByDay={sharedPeriodByDay}
                  onDayClick={compact ? openDaySheet : openCreateEvent}
                  onOutsideDayClick={(d) => { gotoMonth(d); setSelectedDay(d); if (compact) setDaySheetDay(d); }}
                  onEventClick={openEditEventFromGrid}
                  photosByDay={photosByDay} accessToken={accessToken} onPhotoClick={setPhotoSheetDay}
                  compact={compact} selectedKey={shownDayKey} loading={loading || eventsLoading}
                />
                {!compact && (
                  <button type="button" className="fab-new-event" data-tour="new-event" aria-label="새 일정" title="새 일정" onClick={() => openCreateEvent(new Date())}>+</button>
                )}
              </div>
            )}
          </>
        )}

        {activeView === 'kanban' && (
          <>
            <div className="plan-toolbar" style={{ flexWrap: 'wrap', gap: 10 }}>
              <div className="plan-toolbar-left" style={{ flexWrap: 'wrap' }}>
                <span style={{ fontSize: '0.85rem', color: 'var(--color-text-3)' }}>기간</span>
                <DatePicker mode="date" aria-label="기간 시작" selected={kanbanFrom} onChange={setKanbanFrom} />
                <span style={{ color: 'var(--color-text-3)' }}>~</span>
                <DatePicker mode="date" aria-label="기간 끝" selected={kanbanTo} onChange={setKanbanTo} />
                <button type="button" className="btn-ghost" onClick={resetKanbanRange}>기본값</button>
              </div>
              <button type="button" className="btn-primary" onClick={() => openCreateEvent(new Date())}>+ 새 일정</button>
            </div>
            <KanbanBoard
              events={kanbanEvents}
              calendars={calendars}
              visibleIds={visibleIds}
              onCardClick={openEditEvent}
              onStatusChange={updateEventStatus}
              compact={compact}
            />
          </>
        )}

        {activeView === 'period' && (
          <>
            <div className="plan-toolbar-top">
              <button type="button" className="btn-secondary" onClick={() => { setPeriodEditId(null); setPeriodCreateDate(null); setShowPeriodModal(true); }}>+ 기록 추가</button>
              <button type="button" className="btn-secondary" onClick={() => setShowShareModal(true)}>공유 관리</button>
              <InfoTooltip text={PERIOD_ALGORITHM_TEXT} />
            </div>

            <div className="plan-toolbar">
              <div className="plan-toolbar-left">
                <button type="button" className="icon-btn" aria-label="이전 달" onClick={() => setCursor((c) => new Date(c.getFullYear(), c.getMonth() - 1, 1))}><ChevronIcon direction="left" /></button>
                <span className="plan-month-label">{year}년 {month + 1}월</span>
                <button type="button" className="icon-btn" aria-label="다음 달" onClick={() => setCursor((c) => new Date(c.getFullYear(), c.getMonth() + 1, 1))}><ChevronIcon direction="right" /></button>
                <button type="button" className="btn-ghost" onClick={() => setCursor(() => { const d = new Date(); d.setDate(1); return d; })}>오늘</button>
              </div>
            </div>

            <PeriodCalendarGrid
              year={year} month={month}
              periodByDay={periodByDayAll}
              onDayClick={(date, markerId) => {
                setPeriodEditId(markerId);
                setPeriodCreateDate(markerId ? null : dateKey(date));
                setShowPeriodModal(true);
              }}
              onOutsideDayClick={gotoMonth}
            />
          </>
        )}
      </main>

      {showPeriodModal && (
        <PeriodMarkerModal
          markers={periodMarkers}
          defaultCycleLength={defaultCycleLength}
          historyCycleCount={historyCycleCount}
          initialEditId={periodEditId}
          initialDate={periodCreateDate}
          onClose={() => { setShowPeriodModal(false); setPeriodEditId(null); setPeriodCreateDate(null); }}
          onSubmit={async (payload) => {
            await api('/period/markers', { method: 'POST', body: JSON.stringify(payload) });
            await loadPeriodMarkers();
            await loadPeriodDays();
          }}
          onUpdate={async (id, payload) => {
            await api(`/period/markers/${id}`, { method: 'PUT', body: JSON.stringify(payload) });
            await loadPeriodMarkers();
            await loadPeriodDays();
          }}
          onDelete={async (id) => {
            await api(`/period/markers/${id}`, { method: 'DELETE' });
            await loadPeriodMarkers();
            await loadPeriodDays();
          }}
          onSaveCycleSettings={async ({ defaultCycleLength: cycleValue, historyCycleCount: historyValue }) => {
            await saveSettings({ defaultCycleLength: cycleValue, historyCycleCount: historyValue });
            setDefaultCycleLength(cycleValue);
            setHistoryCycleCount(historyValue);
            await loadPeriodDays();
          }}
        />
      )}

      {showShareModal && (
        <PeriodShareModal
          shares={periodShares}
          onClose={() => setShowShareModal(false)}
          onCreate={async () => { await api('/period/shares', { method: 'POST' }); await loadPeriodShares(); }}
          onRedeem={async (inviteCode) => {
            await api('/period/shares/redeem', { method: 'POST', body: JSON.stringify({ inviteCode }) });
            await loadPeriodShares();
            await loadSharedPeriods();
          }}
          onRevoke={async (shareId) => {
            await api(`/period/shares/${shareId}`, { method: 'DELETE' });
            await loadPeriodShares();
            await loadSharedPeriods();
          }}
          onUpdateLabel={async (shareId, label) => {
            await api(`/period/shares/${shareId}/label`, { method: 'PUT', body: JSON.stringify({ label }) });
            await loadPeriodShares();
          }}
        />
      )}

      {addCalModal && (
        <AddCalendarModal
          initialTab={addCalModal}
          initialCode={joinCodePrefill}
          onClose={() => { setAddCalModal(null); setJoinCodePrefill(''); }}
          onCreate={async (payload) => { await api('/calendars', { method: 'POST', body: JSON.stringify(payload) }); await loadCalendars(); }}
          onJoin={async (code) => { await api('/calendars/join', { method: 'POST', body: JSON.stringify({ inviteCode: code }) }); await loadCalendars(); }}
        />
      )}

      {showRecurrenceManager && (
        <RecurrenceRuleManagerModal
          api={api}
          onClose={() => setShowRecurrenceManager(false)}
          onGoToRule={(rule) => { gotoMonth(new Date(rule.anchorStartDt)); setActiveView('events'); setShowRecurrenceManager(false); }}
          onDeleted={refreshEvents}
        />
      )}

      {settingsCalendarFull && settingsDetail && (
        <CalendarSettingsModal
          calendar={settingsDetail}
          myUserId={myUserId}
          onClose={() => setSettingsCalId(null)}
          onUpdate={async (patch) => { await api(`/calendars/${settingsCalId}`, { method: 'PUT', body: JSON.stringify(patch) }); await loadCalendars(); setSettingsCalId(null); }}
          onDelete={async () => {
            if (!window.confirm('캘린더를 삭제하면 모든 일정이 함께 삭제됩니다. 계속할까요?')) return;
            await api(`/calendars/${settingsCalId}`, { method: 'DELETE' });
            setSettingsCalId(null);
            await loadCalendars();
            await loadEvents();
          }}
          onRemoveMember={async (userId) => {
            await api(`/calendars/${settingsCalId}/members/${userId}`, { method: 'DELETE' });
            if (userId === myUserId) { setSettingsCalId(null); await loadCalendars(); await loadEvents(); }
            else { setSettingsDetail(await api(`/calendars/${settingsCalId}`)); }
          }}
          onRegenerateInvite={async () => { setSettingsDetail(await api(`/calendars/${settingsCalId}/invite-code/regenerate`, { method: 'POST' })); await loadCalendars(); }}
          onUpdateNickname={async (value) => {
            await api(`/calendars/${settingsCalId}/nickname`, { method: 'PUT', body: JSON.stringify({ nickname: value }) });
            setSettingsDetail(await api(`/calendars/${settingsCalId}`));
            await loadEvents();
          }}
        />
      )}

      {compact && daySheetDay && activeView === 'events' && (
        <DayDetailSheet
          date={daySheetDay}
          dayKey={dateKey(daySheetDay)}
          events={eventsByDay[dateKey(daySheetDay)] ?? []}
          holidays={holidaysByDay[dateKey(daySheetDay)] ?? []}
          loading={loading || eventsLoading}
          photo={photosByDay[dateKey(daySheetDay)]}
          accessToken={accessToken}
          onClose={() => setDaySheetDay(null)}
          returnFocus={() => focusDayCell(daySheetDay)}
          onEventClick={(ev) => closeDaySheetThen(() => openEditEvent(ev))}
          onCreate={(d) => closeDaySheetThen(() => openCreateEvent(d))}
          onOpenPhotos={setPhotoSheetDay}
        />
      )}
      {photoSheetDay && (
        <DayPhotoSheet
          date={photoSheetDay}
          calendars={visibleCalendars}
          api={api}
          accessToken={accessToken}
          gatewayUrl={GATEWAY_URL}
          onClose={() => setPhotoSheetDay(null)}
          onChanged={(calendarId) => refreshDayCover(calendarId, photoSheetDay)}
        />
      )}
      {eventModal && (
        <EventModal
          mode={eventModal.mode}
          initial={eventModal.initial}
          calendars={calendars}
          myUserId={myUserId}
          api={api}
          onClose={() => setEventModal(null)}
          onSaved={refreshAfterEventChange}
          onDeleted={refreshAfterEventChange}
        />
      )}
    </div>
  );
}
