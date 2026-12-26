/**
 * @파일명 : useLoginNotice
 * @설명 : 로그인 확인 안내의 때맞춤. LoginRequired와 자기 안내를 그리는 화면(블로그 운영 관리)이 같이 쓴다.
 */
import { useEffect, useState } from 'react';
import { LOGIN_RETRY_FAILED_BODY } from './session.js';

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

/* 다시 시도를 누른 뒤 "확인 중"을 보이는 가장 짧은 시간. 요청 없이 바로 실패해도 눌린 것이 보인다 */
export const RETRY_PENDING_MIN_MS = 500;

/* "연결하지 못했어요" 안내의 다시 확인. 단추는 retry를 부르고, pending이면 "확인 중"이다. failedAgain이면 본문을 바꾸고,
   announcement는 늘 그려 두는 PendingStatus에 넣는다. 확인하는 동안에는 비워(단추 이름과 겹쳐 읽히지 않게) 몇 번을
   실패해도 그때마다 읽힌다. pending은 화면 표시일 뿐이라, 확인이 되면(unverified가 false) 기다리지 않고 바로 넘어간다 */
export function useRetryNotice(unverified, checking, onRetry) {
  const [held, setHeld] = useState(false);
  const [retried, setRetried] = useState(false);
  const [failedAgain, setFailedAgain] = useState(false);
  const [announcement, setAnnouncement] = useState('');
  const pending = checking || held;
  useEffect(() => {
    if (!held) return undefined;
    if (!unverified) {
      setHeld(false);
      return undefined;
    }
    const timer = setTimeout(() => setHeld(false), RETRY_PENDING_MIN_MS);
    return () => clearTimeout(timer);
  }, [unverified, held]);
  useEffect(() => {
    if (!unverified) return undefined;
    if (pending) {
      setRetried(true);
      setAnnouncement('');
      return undefined;
    }
    if (!retried) return undefined;
    setFailedAgain(true);
    const timer = setTimeout(() => setAnnouncement(LOGIN_RETRY_FAILED_BODY), ANNOUNCE_DELAY_MS);
    return () => clearTimeout(timer);
  }, [unverified, pending, retried]);
  const retry = () => {
    if (pending) return;
    setHeld(true);
    onRetry();
  };
  /* effect가 비우기 전의 렌더에서도 단추 이름과 지난 실패 글이 함께 보이지 않게 여기서도 비운다 */
  return { pending, retry, failedAgain, announcement: pending ? '' : announcement };
}
