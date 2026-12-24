/**
 * @파일명 : RoomView
 * @설명 : 방 하나의 알림 목록. 메신저처럼 새것이 아래에 있고, 위로 올리면(또는 "이전 알림 더 보기") before로 더 읽는다.
 *        방을 열거나 새 알림을 받으면 가장 새 알림까지 읽음으로 바꾼다(POST read, 탭이 보일 때만).
 *        제목·본문은 글자로만 그린다(HTML로 넣지 않는다). 본문은 줄바꿈을 지킨다(CSS white-space).
 *        알림을 누르면 그 서비스 화면으로 간다. 주소를 만들 수 없는 알림(lib/link.js)은 링크 없이 글만 보인다.
 */
import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';
import { ProgressBar } from '@myworld/ui-common';
import { notificationHref } from '../lib/link.js';
import { roomLabel } from '../lib/rooms.js';
import { EMPTY_ROOM, groupByDay, mergeNewest, prependOlder, readUpTo, timeLabel } from '../lib/timeline.js';
import { errorText } from '../lib/messages.js';
import { Link, cameFromApp, goBack } from '../router.jsx';
import { useAutoRefresh } from '../useAutoRefresh.js';
import { Notice } from './Notice.jsx';

/* 이만큼 가까우면 "맨 아래에 있다", "맨 위에 닿았다"로 본다 */
const EDGE_PX = 80;

function Notification({ item, href, deleting, onDelete }) {
  const important = item.level === 'important';
  const content = (
    <>
      <span className="noti-head">
        {important && <span className="noti-tag noti-tag-important"><span aria-hidden="true">!</span> 중요</span>}
        {item.readYn !== 'Y' && <span className="noti-tag">새 알림</span>}
        <span className="noti-title">{item.title}</span>
      </span>
      {item.body && <span className="noti-body">{item.body}</span>}
      <span className="noti-foot">
        <time dateTime={item.occurredAt}>{timeLabel(item.occurredAt)}</time>
        {href && <span className="noti-go">열기 <span aria-hidden="true">›</span></span>}
      </span>
    </>
  );
  return (
    <li className={`noti${important ? ' noti-important' : ''}`}>
      {href ? <a className="noti-content noti-link" href={href}>{content}</a> : <div className="noti-content">{content}</div>}
      <button type="button" className="btn btn-secondary btn-small noti-delete" aria-label={`${item.title} 알림 지우기`}
              aria-disabled={deleting ? 'true' : undefined} onClick={() => { if (!deleting) onDelete(item); }}>
        지우기
      </button>
    </li>
  );
}

export function RoomView({ notify, service, serviceUrls, onChanged }) {
  const [room, setRoom] = useState(EMPTY_ROOM);
  const [status, setStatus] = useState('loading');
  const [error, setError] = useState(null);
  const [older, setOlder] = useState({ status: 'idle', error: null });
  const [deletingId, setDeletingId] = useState(null);
  const [actionError, setActionError] = useState(null);

  const scroller = useRef(null);
  const titleRef = useRef(null);
  const roomRef = useRef(room);
  roomRef.current = room;
  /* 다음 그리기 뒤에 맞출 스크롤: { to: 'bottom' } 또는 앞에 붙인 만큼 밀기 { keepFrom: 이전 높이 } */
  const pendingScroll = useRef(null);
  const pendingFocus = useRef(null);
  const olderBusy = useRef(false);
  const seq = useRef(0);
  /* 읽음으로 보낸 마지막 위치 */
  const sentUpTo = useRef(null);
  const alive = useRef(true);
  useEffect(() => {
    alive.current = true;
    return () => { alive.current = false; };
  }, []);

  /* 앱 안에서 방을 골라 들어왔으면 포커스를 방 제목으로 옮긴다(화면 읽기 프로그램이 바뀐 화면을 읽게) */
  useEffect(() => {
    if (cameFromApp()) titleRef.current?.focus();
  }, []);

  const markRead = useCallback(async (timeline) => {
    const upTo = readUpTo(timeline, sentUpTo.current);
    if (!upTo || document.visibilityState !== 'visible') return;
    try {
      await notify.read(service, upTo);
      sentUpTo.current = upTo;
      onChanged();
    } catch {
      /* 읽음 처리 실패는 화면을 막지 않는다. 다음에 다시 읽을 때 한 번 더 한다 */
    }
  }, [notify, service, onChanged]);

  const loadNewest = useCallback(async () => {
    const mine = ++seq.current;
    try {
      const page = await notify.notifications(service);
      if (!alive.current || mine !== seq.current) return;
      const el = scroller.current;
      const first = roomRef.current.timeline.length === 0;
      const atBottom = !el || el.scrollHeight - el.scrollTop - el.clientHeight < EDGE_PX;
      const next = mergeNewest(roomRef.current, page);
      if (first || atBottom) pendingScroll.current = { to: 'bottom' };
      setRoom(next);
      setStatus('ready');
      setError(null);
      markRead(next.timeline);
    } catch (e) {
      if (!alive.current || mine !== seq.current) return;
      setError(e);
      setStatus((prev) => (prev === 'ready' ? 'ready' : 'error'));
    }
  }, [notify, service, markRead]);

  useAutoRefresh(loadNewest);

  const loadOlder = useCallback(async () => {
    const { hasNext, nextBefore } = roomRef.current;
    if (!hasNext || !nextBefore || olderBusy.current) return;
    olderBusy.current = true;
    setOlder({ status: 'loading', error: null });
    try {
      const page = await notify.notifications(service, nextBefore);
      if (!alive.current) return;
      pendingScroll.current = { keepFrom: scroller.current?.scrollHeight ?? 0 };
      setRoom(prependOlder(roomRef.current, page));
      setOlder({ status: 'idle', error: null });
    } catch (e) {
      if (alive.current) setOlder({ status: 'error', error: e });
    } finally {
      olderBusy.current = false;
    }
  }, [notify, service]);

  /* 위에 닿으면 더 읽는다. 실패한 뒤에는 저절로 다시 하지 않고 버튼으로만 한다 */
  const olderFailed = older.status === 'error';
  const maybeLoadOlder = useCallback(() => {
    const el = scroller.current;
    if (!el || olderFailed) return;
    if (el.scrollTop < EDGE_PX) loadOlder();
  }, [loadOlder, olderFailed]);

  useLayoutEffect(() => {
    const el = scroller.current;
    if (!el) return;
    const want = pendingScroll.current;
    pendingScroll.current = null;
    if (want?.to === 'bottom') el.scrollTop = el.scrollHeight;
    else if (want?.keepFrom !== undefined) el.scrollTop += el.scrollHeight - want.keepFrom;
    if (pendingFocus.current !== null) {
      const buttons = el.querySelectorAll('.noti-delete');
      const target = buttons[Math.min(pendingFocus.current, buttons.length - 1)] ?? titleRef.current;
      pendingFocus.current = null;
      target?.focus();
    }
    /* 받은 알림이 칸을 다 채우지 못했는데 더 있으면 이어서 읽는다 */
    if (status === 'ready' && el.scrollHeight <= el.clientHeight + 1) maybeLoadOlder();
  }, [room, status, maybeLoadOlder]);

  const remove = async (item) => {
    setDeletingId(item.id);
    setActionError(null);
    try {
      await notify.remove(item.id);
    } catch (e) {
      /* 이미 지워진 알림(404)은 지운 것으로 본다 */
      if (e?.status !== 404) {
        if (alive.current) {
          setActionError(e);
          setDeletingId(null);
        }
        return;
      }
    }
    if (!alive.current) return;
    const index = roomRef.current.timeline.findIndex((n) => n.id === item.id);
    pendingFocus.current = Math.max(index, 0);
    setRoom((prev) => ({ ...prev, timeline: prev.timeline.filter((n) => n.id !== item.id) }));
    setDeletingId(null);
    onChanged();
  };

  const label = roomLabel(service);
  const groups = groupByDay(room.timeline);
  const onBack = (e) => {
    if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    goBack('/');
  };

  let body;
  if (status === 'loading') {
    body = (
      <div className="pane-state" aria-busy="true">
        <ProgressBar label="알림 불러오는 중" placement="inline" />
        <p className="muted">불러오고 있어요…</p>
      </div>
    );
  } else if (status === 'error') {
    body = (
      <Notice action={<button type="button" className="btn btn-secondary" onClick={() => { setStatus('loading'); loadNewest(); }}>다시 시도</button>}>
        알림을 불러오지 못했어요. {errorText(error)}
      </Notice>
    );
  } else if (room.timeline.length === 0) {
    body = (
      <div className="pane-state">
        <p className="empty-title">이 방에는 알림이 없어요</p>
        <p><Link to="/" className="text-link">방 목록으로</Link></p>
      </div>
    );
  } else {
    body = (
      <>
        {room.hasNext && (
          <div className="older">
            {older.status === 'loading' ? (
              <div className="older-loading" role="status">
                <ProgressBar label="이전 알림 불러오는 중" placement="inline" />
                <span className="muted small">이전 알림을 불러오는 중…</span>
              </div>
            ) : (
              <>
                {olderFailed && <Notice>이전 알림을 불러오지 못했어요. {errorText(older.error)}</Notice>}
                <button type="button" className="btn btn-secondary btn-small" onClick={loadOlder}>
                  {olderFailed ? '다시 시도' : '이전 알림 더 보기'}
                </button>
              </>
            )}
          </div>
        )}
        {groups.map((group) => (
          <section key={group.key} className="day" aria-label={group.label}>
            <h3 className="day-divider"><span>{group.label}</span></h3>
            <ul className="noti-list">
              {group.items.map((item) => (
                <Notification key={item.id} item={item} href={notificationHref(serviceUrls, item.service, item.path)}
                              deleting={deletingId === item.id} onDelete={remove} />
              ))}
            </ul>
          </section>
        ))}
      </>
    );
  }

  return (
    <section className="room-pane" aria-labelledby="room-title">
      <header className="room-head">
        <a href="/" className="room-back" onClick={onBack} aria-label="방 목록으로 돌아가기">
          <span aria-hidden="true">←</span>
        </a>
        <h2 className="room-title" id="room-title" tabIndex={-1} ref={titleRef}>{label}</h2>
      </header>
      {status === 'ready' && error && <Notice>새 알림을 확인하지 못했어요. {errorText(error)}</Notice>}
      {actionError && <Notice>알림을 지우지 못했어요. {errorText(actionError)}</Notice>}
      <div className="timeline" ref={scroller} onScroll={maybeLoadOlder}>
        {body}
      </div>
    </section>
  );
}
