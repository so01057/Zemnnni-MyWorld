/**
 * @파일명 : useLoginNotice
 * @설명 : 로그인 확인 안내의 때맞춤. LoginRequired와 자기 안내를 그리는 화면(블로그 운영 관리)이 같이 쓴다.
 */
import { useEffect, useState } from 'react';
import { LOGIN_RETRY_FAILED_BODY, LOGIN_RETRY_PENDING_LABEL } from './session.js';

export const SLOW_CHECK_MS = 4000;

/* 낭독기가 비운 것과 채운 것을 따로 알아차리도록, 실패가 아주 빨리 와도 이만큼 뒤에 알린다 */
export const ANNOUNCE_DELAY_MS = 200;

/* active인 채로 SLOW_CHECK_MS가 지나면 true */
export function useSlowCheck(active) {
  const [slow, setSlow] = useState(false);
  useEffect(() => {
    if (!active) return undefined;
    const timer = setTimeout(() => setSlow(true), SLOW_CHECK_MS);
    return () => {
      clearTimeout(timer);
      setSlow(false);
    };
  }, [active]);
  return active && slow;
}

/* "연결하지 못했어요" 안내에서 다시 확인한 결과. failedAgain이면 본문을 바꾸고, announcement는 늘 그려 두는 PendingStatus에 넣는다.
   확인할 때마다 announcement가 바뀌므로 몇 번을 실패해도 그때마다 읽힌다 */
export function useRetryNotice(unverified, checking) {
  const [retried, setRetried] = useState(false);
  const [failedAgain, setFailedAgain] = useState(false);
  const [announcement, setAnnouncement] = useState('');
  useEffect(() => {
    if (!unverified) return undefined;
    if (checking) {
      setRetried(true);
      setAnnouncement(LOGIN_RETRY_PENDING_LABEL);
      return undefined;
    }
    if (!retried) return undefined;
    setFailedAgain(true);
    const timer = setTimeout(() => setAnnouncement(LOGIN_RETRY_FAILED_BODY), ANNOUNCE_DELAY_MS);
    return () => clearTimeout(timer);
  }, [unverified, checking, retried]);
  return { failedAgain, announcement };
}
