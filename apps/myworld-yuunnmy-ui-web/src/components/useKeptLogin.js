/**
 * @파일명 : useKeptLogin
 * @설명 : 쓰던 중 로그인이 끊겼을 때 화면을 그대로 둘지 정하는 훅(T-40ee). useAuthSession이 준 것을 받아 App이 쓸 것으로 바꾼다.
 *        토큰이 비었고 떠나기 확인(router.jsx leaveAsks)에 물을 것이 있으면 holding이 true다: App은 화면을 내리지 않고 LoginEndedDialog를 띄운다.
 *        물을 것이 없으면 바로 로그인 화면으로 간다. 이 화면으로 돌아오거나 check를 부르면 refresh로 토큰을 다시 받는다.
 *        같은 사람이면 창을 닫고 초점을 돌린 뒤 알린다. 다른 사람이면 other가 true가 되고 앱의 첫 화면을 새로 불러온다.
 *        사람이 누른 로그아웃(signOut), 저장하지 않고 떠나기(abandon), 탈퇴(withdrawn) 뒤에는 화면을 남기지 않는다(leaving).
 */
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { showToast } from '@myworld/ui-common';
import { LOGIN, createLoginKeeper } from '../lib/keepLogin.js';
import { confirmLeave, leaveAsks } from '../router.jsx';

export const BACK_TEXT = '다시 로그인했어요. 저장을 눌러 주세요.';
export const NOT_YET_TEXT = '아직 로그인되지 않았어요. 새 창에서 로그인한 뒤 "로그인했어요"를 눌러 주세요.';
const UNVERIFIED_TEXT = '로그인을 확인하지 못했어요. 잠시 뒤 다시 시도해 주세요.';

/* 새로 연 첫 화면이 "다른 계정으로 로그인되어 화면을 새로 열었어요."를 알리게 하는 ui-common의 표시(auth/session.js의 같은 이름). 사용자 정보는 넣지 않는다 */
export const USER_CHANGED_NOTICE_KEY = 'myworld.userChangedNotice';

function reopenApp() {
  try {
    window.sessionStorage.setItem(USER_CHANGED_NOTICE_KEY, '1');
  } catch { /* 저장소가 막혀 있으면 알림 없이 연다 */ }
  window.location.replace('/');
}

const IDLE = { busy: false, why: '' };

export function useKeptLogin({ accessToken, checking, loginStalled, loginUnverified, api, refresh, logout, expire }) {
  const keeper = useMemo(() => createLoginKeeper(api), [api]);
  const [gone, setGone] = useState(false);
  const [signingOut, setSigningOut] = useState(false);
  const [look, setLook] = useState(IDLE);

  const other = Boolean(accessToken) && keeper.standing() === LOGIN.OTHER;
  const lastToken = useRef('');
  if (accessToken && !other) lastToken.current = accessToken;

  /* 붙잡을지는 토큰이 빈 때 한 번만 정한다. 그 뒤에 물을 것이 없어져도 창이 떠 있는 화면을 갑자기 내리지 않는다 */
  const ended = !accessToken && Boolean(lastToken.current) && !checking && !loginStalled && !loginUnverified && !gone;
  const kept = useRef(null);
  kept.current = ended ? kept.current ?? leaveAsks().length > 0 : null;
  const holding = Boolean(kept.current);
  /* 로그아웃의 답을 기다리는 동안에는 창을 띄우지 않는다. 실패하면 그때 띄운다 */
  const asking = holding && !signingOut;

  /* 저장하는 동안 disabled가 된 단추처럼, 창이 뜨기 전에 초점을 잃은 자리도 돌려줄 수 있게 기억한다 */
  const lastFocus = useRef(null);
  const holdingNow = useRef(holding);
  holdingNow.current = holding;
  useEffect(() => {
    const remember = (e) => { if (!holdingNow.current) lastFocus.current = e.target; };
    document.addEventListener('focusin', remember);
    return () => document.removeEventListener('focusin', remember);
  }, []);

  const wasAsking = useRef(false);
  useEffect(() => {
    if (asking) {
      wasAsking.current = true;
      return;
    }
    if (!accessToken || other || gone) return;
    keeper.back();
    if (!wasAsking.current) return;
    wasAsking.current = false;
    setLook(IDLE);
    const at = document.activeElement;
    if ((!at || at === document.body) && lastFocus.current?.isConnected) lastFocus.current.focus();
    showToast(BACK_TEXT);
  }, [asking, accessToken, other, gone, keeper]);

  useEffect(() => { if (other && !gone) reopenApp(); }, [other, gone]);

  const running = useRef(false);
  const check = useCallback(async () => {
    if (running.current) return;
    running.current = true;
    setLook({ busy: true, why: '' });
    let why = '';
    try {
      if (!await refresh()) why = NOT_YET_TEXT;
    } catch (e) {
      why = e?.detail || UNVERIFIED_TEXT;
    }
    running.current = false;
    setLook({ busy: false, why });
  }, [refresh]);

  /* 새 탭에서 돌아오면 visibilitychange가, 나란히 둔 새 창에서 돌아오면 focus만 온다 */
  useEffect(() => {
    if (!asking) return undefined;
    const onReturn = () => { if (document.visibilityState === 'visible') check(); };
    document.addEventListener('visibilitychange', onReturn);
    window.addEventListener('focus', onReturn);
    return () => {
      document.removeEventListener('visibilitychange', onReturn);
      window.removeEventListener('focus', onReturn);
    };
  }, [asking, check]);

  /* false로 끝나면(취소, 실패) 헤더의 더보기는 메뉴와 초점을 그대로 둔다 */
  const signOut = useCallback(async () => {
    const asks = leaveAsks();
    if (!confirmLeave(asks)) return false;
    setSigningOut(true);
    const done = await logout();
    if (done) {
      asks.forEach((ask) => ask.leave?.());
      setGone(true);
    }
    setSigningOut(false);
    return done;
  }, [logout]);

  const abandon = useCallback(() => {
    const asks = leaveAsks();
    if (!confirmLeave(asks)) return;
    asks.forEach((ask) => ask.leave?.());
    setGone(true);
  }, []);

  const withdrawn = useCallback(() => {
    setGone(true);
    expire();
  }, [expire]);

  return {
    api: keeper.api,
    sendWhenBack: keeper.sendWhenBack,
    /* 화면에 넘길 토큰. 붙잡은 동안은 앞 토큰이라 사진이 사라지거나 브라우저 저장소의 키가 바뀌지 않는다 */
    accessToken: accessToken && !other ? accessToken : holding ? lastToken.current : '',
    leaving: gone || other,
    other, holding, asking, look, check, signOut, abandon, withdrawn,
  };
}
