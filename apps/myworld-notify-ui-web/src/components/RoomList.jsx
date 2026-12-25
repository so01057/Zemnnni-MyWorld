/**
 * @파일명 : RoomList
 * @설명 : 방 목록. 서버가 준 순서(마지막 알림이 새로운 방부터)와 안 읽은 수를 그대로 보인다. 알림이 없는 방은 서버가 주지 않는다.
 *        방마다 이름, 마지막 알림 제목 한 줄과 시각, 안 읽은 수 배지. 배지는 숫자와 함께 "안 읽은 알림 n개"로 읽힌다.
 */
import { forwardRef } from 'react';
import { ProgressBar } from '@myworld/ui-common';
import { roomLabel, roomPath } from '../lib/rooms.js';
import { lastLabel } from '../lib/timeline.js';
import { errorText } from '../lib/messages.js';
import { Link } from '../router.jsx';
import { Notice } from './Notice.jsx';

function Room({ room, active }) {
  const unread = room.unreadCount > 0;
  return (
    <li>
      <Link to={roomPath(room.service)} className={`room${active ? ' room-active' : ''}`} data-service={room.service}
            aria-current={active ? 'page' : undefined}>
        <span className="room-main">
          <span className="room-name">{roomLabel(room.service)}</span>
          <span className="room-last">{room.last?.title}</span>
        </span>
        <span className="room-side">
          {room.last?.occurredAt && <time className="room-time" dateTime={room.last.occurredAt}>{lastLabel(room.last.occurredAt)}</time>}
          {unread && (
            <span className="badge">
              <span aria-hidden="true">{room.unreadCount}</span>
              <span className="visually-hidden">안 읽은 알림 {room.unreadCount}개</span>
            </span>
          )}
        </span>
      </Link>
    </li>
  );
}

export const RoomList = forwardRef(function RoomList({ rooms, activeService }, ref) {
  const list = rooms.data?.rooms ?? [];
  let body;
  if (rooms.status === 'loading') {
    body = (
      <div className="pane-state" aria-busy="true">
        <ProgressBar label="방 목록 불러오는 중" placement="inline" />
        <p className="muted">불러오고 있어요…</p>
      </div>
    );
  } else if (rooms.status === 'error') {
    body = (
      <Notice action={<button type="button" className="btn btn-secondary" onClick={rooms.retry}>다시 시도</button>}>
        방 목록을 불러오지 못했어요. {errorText(rooms.error)}
      </Notice>
    );
  } else if (list.length === 0) {
    body = (
      <div className="pane-state">
        <p className="empty-title">아직 알림이 없어요</p>
        <p className="muted">일정, 투자, 포트폴리오, 블로그, 노트에서 알릴 일이 생기면 여기에 방이 생겨요.</p>
      </div>
    );
  } else {
    body = (
      <ul className="room-list">
        {list.map((room) => <Room key={room.service} room={room} active={room.service === activeService} />)}
      </ul>
    );
  }

  return (
    <nav className="room-list-pane" aria-labelledby="room-list-title" ref={ref}>
      <h2 className="pane-title" id="room-list-title" tabIndex={-1}>알림 방</h2>
      {rooms.data && rooms.error && (
        <Notice tone="info" action={<button type="button" className="btn btn-secondary btn-small" onClick={rooms.retry}>다시 시도</button>}>
          새 알림을 확인하지 못했어요. {errorText(rooms.error)}
        </Notice>
      )}
      {body}
    </nav>
  );
});
