/**
 * @작성자 : zemnnni
 * @파일명 : PhoneStreamNotice
 * @작성일 : 2026-12-28
 * @설명 : 폰 폭에서 실시간 연결이 다시 붙는 중이거나 값이 늦어진 것을 알리는 한 줄. 머리말의 표시는 그 폭에서 숨는다.
 *        다시 붙는 동안은 RECONNECT_NOTICE_MS 넘게 이어질 때만 보여 잠깐 끊긴 것에 깜빡이지 않는다.
 *        화면 읽기 프로그램에는 본문의 숨은 알림 칸(nextStreamAnnouncement)이 이미 알리므로 숨긴다.
 */
import { useEffect, useState } from 'react';
import { LATE_TEXT, STREAM_ANNOUNCEMENT, STREAM_STATUS } from './streamStatus.js';

export const RECONNECT_NOTICE_MS = 5000;

/* updatedText는 마지막으로 대시보드를 받은 시각의 글(머리말의 늦음 글과 같다. lateTimeText) */
export default function PhoneStreamNotice({ status, updatedText }) {
  const reconnecting = status === STREAM_STATUS.RECONNECTING;
  const [lasting, setLasting] = useState(false);

  useEffect(() => {
    if (!reconnecting) return undefined;
    const timer = setTimeout(() => setLasting(true), RECONNECT_NOTICE_MS);
    return () => { clearTimeout(timer); setLasting(false); };
  }, [reconnecting]);

  if (status === STREAM_STATUS.LATE) {
    return <p className="stream-phone-notice" aria-hidden="true">{updatedText ? `${LATE_TEXT} (${updatedText} 기준)` : LATE_TEXT}</p>;
  }
  if (reconnecting && lasting) return <p className="stream-phone-notice" aria-hidden="true">{STREAM_ANNOUNCEMENT.RECONNECTING}</p>;
  return null;
}
