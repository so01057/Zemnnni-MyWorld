import './pendingStatus.css';

/**
 * @파일명 : PendingStatus
 * @설명 : 기다리는 동작을 스크린 리더에 한 번 알리는 숨은 칸. 글이 바뀔 때 읽히도록 기다리는 것이 없어도(label이 빈 글) 늘 그려 둔다.
 */
export default function PendingStatus({ label = '' }) {
  return <p className="mw-pending-status" role="status">{label}</p>;
}
