/**
 * @파일명 : RoomView
 * @설명 : 방 하나의 알림 목록. 메신저처럼 새것이 아래에 있고, 위로 올리면(또는 "이전 알림 더 보기") before로 더 읽는다.
 *        새 알림은 실시간 연결(stream)로 받아 목록 끝에 더한다. 맨 아래를 보고 있을 때만 따라 내려가고,
 *        위를 읽는 중이면 자리를 지키고 "새 알림 n개" 버튼만 띄운다. 연결이 끊겨 있는 동안은 30초마다 가장 새 쪽을 다시 읽는다.
 *        맨 아래를 보고 있을 때 안 읽은 알림이 남아 있으면 가장 새 알림까지 읽음으로 바꾼다(POST read, 탭이 보일 때만, 1초에 한 번).
 *        들고 있는 알림은 500개까지다. 맨 아래를 보고 있을 때 넘으면 오래된 것부터 내리고, 위로 올리면 다시 받는다.
 *        위를 읽는 중에는 2,000개(안전 상한)를 넘을 때만 보는 자리에서 먼 쪽부터 내리고, 보던 알림이 제자리에 있게 스크롤을 맞춘다.
 *        새 쪽을 내렸으면(hasNewer) 맨 아래로 갈 때 가장 새 쪽을 다시 읽는다.
 *        제목·본문은 글자로만 그린다(HTML로 넣지 않는다). 본문은 줄바꿈을 지킨다(CSS white-space).
 *        알림을 누르면 그 서비스 화면으로 간다. 주소를 만들 수 없는 알림(lib/link.js)은 링크 없이 글만 보인다.
 */
import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';
import { ProgressBar } from '@myworld/ui-common';
import { createNewTally } from '../lib/arrivals.js';
import { notificationHref } from '../lib/link.js';
import { olderAnnouncement } from '../lib/live.js';
import { roomLabel } from '../lib/rooms.js';
import { needsPolling } from '../lib/stream.js';
import { createThrottle } from '../lib/throttle.js';
import {
  EMPTY_ROOM, ROOM_HARD_LIMIT, addedItems, appendLive, capAround, capNewest, groupByDay, isBeyond, mergeNewest, prependOlder, readUpTo, timeLabel,
  unreadIds,
} from '../lib/timeline.js';
import { errorText } from '../lib/messages.js';
import { Link, cameFromApp, goBack } from '../router.jsx';
import { useAutoRefresh } from '../useAutoRefresh.js';
import { Notice } from './Notice.jsx';

/* 이만큼 가까우면 "맨 아래에 있다", "맨 위에 닿았다"로 본다 */
const EDGE_PX = 80;
/* 읽음 요청(과 그 뒤의 방 목록 다시 읽기)을 묶는 시간 */
const READ_EVERY_MS = 1000;
const nearBottom = (el) => !el || el.scrollHeight - el.scrollTop - el.clientHeight < EDGE_PX;
/* 화면 맨 위에 보이는 알림과 그 자리: { anchorId, top }. 안전 상한으로 내린 뒤 이 알림을 같은 자리에 둔다 */
const viewAnchor = (el) => {
  if (!el) return null;
  const top = el.getBoundingClientRect().top;
  for (const node of el.querySelectorAll('.noti')) {
    const rect = node.getBoundingClientRect();
    if (rect.bottom > top) return { anchorId: node.dataset.id, top: rect.top - top };
  }
  return null;
};
/* 위를 읽는 중의 안전 상한. 넘지 않으면 화면을 재지 않는다. 돌려주는 scroll은 내렸을 때 맞출 자리다 */
const capInPlace = (room, el) => {
  if (room.timeline.length <= ROOM_HARD_LIMIT) return { room, scroll: null };
  const anchor = viewAnchor(el);
  const capped = capAround(room, anchor?.anchorId ?? null);
  return { room: capped, scroll: capped === room ? null : anchor };
};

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
    <li className={`noti${important ? ' noti-important' : ''}`} data-id={item.id}>
      {href ? <a className="noti-content noti-link" href={href}>{content}</a> : <div className="noti-content" tabIndex={-1}>{content}</div>}
      <button type="button" className="btn btn-secondary btn-small noti-delete" aria-label={`${item.title} 알림 지우기`}
              aria-disabled={deleting ? 'true' : undefined} onClick={() => { if (!deleting) onDelete(item); }}>
        지우기
      </button>
    </li>
  );
}

export function RoomView({ notify, service, serviceUrls, stream, announce, onChanged }) {
  const [room, setRoom] = useState(EMPTY_ROOM);
  const [status, setStatus] = useState('loading');
  const [error, setError] = useState(null);
  const [older, setOlder] = useState({ status: 'idle', error: null });
  const [deletingId, setDeletingId] = useState(null);
  const [actionError, setActionError] = useState(null);
  /* 위를 읽는 동안 아래에 쌓인 새 알림 수 */
  const [newBelow, setNewBelow] = useState(0);
  /* 이미 센 알림과 화면에서 내린 알림. 다시 받아도 새 알림으로 세지 않는다. 방을 바꾸면 화면이 새로 만들어진다 */
  const [tally] = useState(createNewTally);

  const scroller = useRef(null);
  const titleRef = useRef(null);
  const roomRef = useRef(room);
  roomRef.current = room;
  /* 다음 그리기 뒤에 맞출 스크롤: { to: 'bottom' }, 앞에 붙인 만큼 밀기 { keepFrom: 이전 높이 }, 보던 알림을 제자리에 { anchorId, top } */
  const pendingScroll = useRef(null);
  const pendingFocus = useRef(null);
  /* "새 알림" 버튼으로 내린 새 쪽을 다시 읽는 중: 읽고 나면 포커스를 가장 새 알림으로 옮긴다 */
  const focusNewest = useRef(false);
  const olderBusy = useRef(false);
  const seq = useRef(0);
  /* 이미 읽음으로 보낸 알림 id들. 화면의 "새 알림" 표시(readYn)는 받은 그대로 두므로 따로 기억한다 */
  const sentRead = useRef(null);
  const reading = useRef(false);
  const readAgain = useRef(false);
  /* 가장 새 쪽을 읽는 중인 요청 수와, 그동안 스트림으로 온 알림(응답이 그 알림보다 옛 것일 수 있어 합친 뒤 다시 더한다) */
  const loadingNewest = useRef(0);
  const arrivedWhileLoading = useRef([]);
  const alive = useRef(true);
  useEffect(() => {
    alive.current = true;
    return () => { alive.current = false; };
  }, []);

  /* 앱 안에서 방을 골라 들어왔으면 포커스를 방 제목으로 옮긴다(화면 읽기 프로그램이 바뀐 화면을 읽게) */
  useEffect(() => {
    if (cameFromApp()) titleRef.current?.focus();
  }, []);

  /*
   * 읽음 요청. 한 번에 하나만 보낸다. 보내는 중에 새 알림이 더 오면 끝난 뒤 그때의 목록으로 한 번 더 본다.
   * 보내는 위치는 늘 목록의 가장 새 id다. 서버는 그 id까지(포함) 읽음으로 바꾸므로, id가 더 작은 늦게 온 알림도 함께 바뀐다.
   */
  const sendRead = useRef(null);
  const requestRead = async (upTo, timeline) => {
    try {
      await notify.read(service, upTo);
      /* 보낼 때의 목록에 있던 것만 보낸 것으로 친다. 기다리는 동안 온 알림은 다음 요청이 본다 */
      sentRead.current = unreadIds(timeline);
      onChanged();
    } catch {
      /* 읽음 처리 실패는 화면을 막지 않는다. 다음에 맨 아래를 볼 때 한 번 더 한다 */
    } finally {
      reading.current = false;
      if (readAgain.current && alive.current) {
        readAgain.current = false;
        readThrottle.current.call();
      }
    }
  };
  /* 요청을 보냈으면 true. 보내지 않았으면 false라 1초 묶음에 세지 않는다 */
  sendRead.current = () => {
    if (reading.current) {
      readAgain.current = true;
      return false;
    }
    const { timeline, hasNewer } = roomRef.current;
    /* 새 쪽을 내린 목록의 끝은 가장 새 알림이 아니다. 새 쪽을 다시 읽은 뒤에 보낸다 */
    if (hasNewer) return false;
    const upTo = readUpTo(timeline, sentRead.current);
    if (!upTo || document.visibilityState !== 'visible') return false;
    reading.current = true;
    requestRead(upTo, timeline);
    return true;
  };
  /* 맨 아래에서 알림을 연달아 받아도 읽음 요청과 그 뒤의 방 목록 다시 읽기(onChanged)는 1초에 한 번이다 */
  const readThrottle = useRef(null);
  if (!readThrottle.current) readThrottle.current = createThrottle(() => sendRead.current(), READ_EVERY_MS);
  useEffect(() => () => readThrottle.current.cancel(), []);
  const markRead = useCallback(() => readThrottle.current.call(), []);

  /* 맨 아래를 보고 있을 때만 상한을 넘은 옛 알림을 내린다. 위를 읽는 중에 내리면 보던 알림이 사라진다 */
  const trim = useCallback(() => {
    const capped = capNewest(roomRef.current);
    if (capped === roomRef.current) return;
    pendingScroll.current = { to: 'bottom' };
    roomRef.current = capped;
    setRoom(capped);
  }, []);

  /* 새 목록을 화면에 올린다. 맨 아래를 보고 있었으면(또는 처음이면) 따라 내려가 읽음으로 바꾸고, 아니면 자리를 지키고 새 알림 수만 센다 */
  const show = useCallback((next) => {
    const before = roomRef.current.timeline;
    const follow = before.length === 0 || nearBottom(scroller.current);
    const kept = follow ? null : capInPlace(next, scroller.current);
    const shown = follow ? capNewest(next) : kept.room;
    roomRef.current = shown;
    setRoom(shown);
    if (kept?.scroll) pendingScroll.current = kept.scroll;
    if (follow) {
      pendingScroll.current = { to: 'bottom' };
      setNewBelow(0);
      if (!shown.hasNewer) tally.clear();
      markRead();
    } else {
      const added = tally.count(addedItems(before, next.timeline));
      tally.drop(next.timeline, shown.timeline);
      if (added > 0) setNewBelow((n) => n + added);
    }
  }, [markRead, tally]);

  const loadNewest = useCallback(async () => {
    const mine = ++seq.current;
    if (loadingNewest.current === 0) arrivedWhileLoading.current = [];
    loadingNewest.current += 1;
    try {
      const page = await notify.notifications(service);
      if (!alive.current || mine !== seq.current) return;
      /* 위를 읽는 중이면 새 쪽을 내린 목록을 새 쪽부터 다시 시작하지 않는다(읽던 자리가 사라진다) */
      const keepPlace = roomRef.current.timeline.length > 0 && !nearBottom(scroller.current);
      show(arrivedWhileLoading.current.reduce(appendLive, mergeNewest(roomRef.current, page, keepPlace)));
      setStatus('ready');
      setError(null);
    } catch (e) {
      if (!alive.current || mine !== seq.current) return;
      focusNewest.current = false;
      setError(e);
      setStatus((prev) => (prev === 'ready' ? 'ready' : 'error'));
    } finally {
      loadingNewest.current -= 1;
    }
  }, [notify, service, show]);

  useAutoRefresh(loadNewest, { polling: needsPolling(stream.status) });

  /* 실시간 연결: 이 방의 새 알림은 목록에 더하고, 붙었을 때와 reset에는 가장 새 쪽을 다시 읽는다 */
  const { subscribe } = stream;
  const loaded = status === 'ready';
  useEffect(() => subscribe((message) => {
    if (message.type === 'open' || message.type === 'reset') {
      loadNewest();
      return;
    }
    if (message.type !== 'notification' || message.item.service !== service) return;
    if (loadingNewest.current > 0) arrivedWhileLoading.current.push(message.item);
    /* 처음 읽기가 끝나기 전에 온 알림은 그 읽기가 끝날 때 합쳐진다 */
    if (!loaded) return;
    const next = appendLive(roomRef.current, message.item);
    if (next !== roomRef.current) show(next);
    /* 새 쪽을 내린 목록에는 더하지 않고 수만 센다. "새 알림" 버튼이나 맨 아래로 가면 새 쪽을 다시 읽는다 */
    else if (isBeyond(next, message.item)) {
      const added = tally.count([message.item]);
      if (added > 0) setNewBelow((n) => n + added);
    }
  }), [subscribe, service, loaded, loadNewest, show, tally]);

  /* 탭이 가려진 동안 온 알림은 읽음으로 바꾸지 않았다. 다시 보이면 맨 아래를 보고 있을 때 바꾼다 */
  useEffect(() => {
    const onVisible = () => {
      if (document.visibilityState === 'visible' && nearBottom(scroller.current)) markRead();
    };
    document.addEventListener('visibilitychange', onVisible);
    return () => document.removeEventListener('visibilitychange', onVisible);
  }, [markRead]);

  const loadOlder = useCallback(async () => {
    const { hasNext, nextBefore } = roomRef.current;
    if (!hasNext || !nextBefore || olderBusy.current) return;
    olderBusy.current = true;
    setOlder({ status: 'loading', error: null });
    announce('이전 알림을 불러오는 중이에요.');
    try {
      const page = await notify.notifications(service, nextBefore);
      if (!alive.current) return;
      /* 기다리는 동안 커서가 바뀌었으면(맨 아래로 내려가 옛 알림을 내렸거나 새 쪽부터 다시 시작했다) 이 쪽은 지금 목록과 이어지지 않는다 */
      if (roomRef.current.nextBefore !== nextBefore) {
        setOlder({ status: 'idle', error: null });
        return;
      }
      const next = prependOlder(roomRef.current, page);
      announce(olderAnnouncement(next.timeline.length - roomRef.current.timeline.length, next.hasNext));
      /* 위로 계속 올려 안전 상한을 넘으면 보는 자리에서 먼 새 쪽을 내린다 */
      const kept = capInPlace(next, scroller.current);
      tally.drop(next.timeline, kept.room.timeline);
      pendingScroll.current = kept.scroll ?? { keepFrom: scroller.current?.scrollHeight ?? 0 };
      roomRef.current = kept.room;
      setRoom(kept.room);
      setOlder({ status: 'idle', error: null });
    } catch (e) {
      if (alive.current) setOlder({ status: 'error', error: e });
    } finally {
      olderBusy.current = false;
    }
  }, [notify, service, announce, tally]);

  /* 위에 닿으면 더 읽는다. 실패한 뒤에는 저절로 다시 하지 않고 버튼으로만 한다 */
  const olderFailed = older.status === 'error';
  const maybeLoadOlder = useCallback(() => {
    const el = scroller.current;
    if (!el || olderFailed) return;
    if (el.scrollTop < EDGE_PX) loadOlder();
  }, [loadOlder, olderFailed]);

  /* 새 쪽을 내린 목록의 끝에 닿았다: 가장 새 쪽을 다시 읽는다. 읽고 나면 show가 맨 아래로 내리고 읽음으로 바꾼다 */
  const loadDropped = () => {
    if (loadingNewest.current === 0) loadNewest();
  };

  /* 맨 아래에 닿으면 "새 알림" 버튼을 거두고 읽음으로 바꾼다 */
  const onScroll = () => {
    maybeLoadOlder();
    if (nearBottom(scroller.current)) {
      if (roomRef.current.hasNewer) {
        loadDropped();
        return;
      }
      setNewBelow(0);
      trim();
      markRead();
    }
  };
  const jumpToNewest = () => {
    const el = scroller.current;
    if (el) el.scrollTop = el.scrollHeight;
    if (roomRef.current.hasNewer) {
      focusNewest.current = true;
      loadDropped();
      return;
    }
    /* 버튼이 사라지므로 포커스를 가장 새 알림으로 옮긴다 */
    const all = el?.querySelectorAll('.noti-content');
    all?.[all.length - 1]?.focus({ preventScroll: true });
    setNewBelow(0);
    trim();
    markRead();
  };

  useLayoutEffect(() => {
    const el = scroller.current;
    if (!el) return;
    const want = pendingScroll.current;
    pendingScroll.current = null;
    if (want?.to === 'bottom') el.scrollTop = el.scrollHeight;
    else if (want?.keepFrom !== undefined) el.scrollTop += el.scrollHeight - want.keepFrom;
    else if (want?.anchorId !== undefined) {
      const node = [...el.querySelectorAll('.noti')].find((x) => x.dataset.id === want.anchorId);
      if (node) el.scrollTop += node.getBoundingClientRect().top - el.getBoundingClientRect().top - want.top;
    }
    if (focusNewest.current && !room.hasNewer) {
      focusNewest.current = false;
      const all = el.querySelectorAll('.noti-content');
      all[all.length - 1]?.focus({ preventScroll: true });
    }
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
    const next = { ...roomRef.current, timeline: roomRef.current.timeline.filter((n) => n.id !== item.id) };
    roomRef.current = next;
    setRoom(next);
    setDeletingId(null);
    announce('알림을 지웠어요.');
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
              <div className="older-loading">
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
          <section key={group.key} className="day">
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
      {status === 'ready' && error && <Notice tone="info">새 알림을 확인하지 못했어요. {errorText(error)}</Notice>}
      {actionError && <Notice>알림을 지우지 못했어요. {errorText(actionError)}</Notice>}
      <div className="timeline" ref={scroller} onScroll={onScroll}>
        {body}
      </div>
      {newBelow > 0 && (
        <button type="button" className="btn new-below" onClick={jumpToNewest}>
          새 알림 {newBelow}개 <span aria-hidden="true">↓</span>
        </button>
      )}
    </section>
  );
}
