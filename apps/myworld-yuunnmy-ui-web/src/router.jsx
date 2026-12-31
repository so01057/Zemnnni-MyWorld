/**
 * @파일명 : router
 * @설명 : 화면이 몇 개뿐이라 라우터 라이브러리 없이 history API로 주소를 다룬다.
 *        리뷰·초안 주소(/reviews/<id>/drafts/<버전>)를 그대로 다시 열 수 있게 해시가 아닌 경로를 쓴다.
 *        저장하지 않은 고침이나 올리는 중인 사진이 있는 화면은 setLeaveGuard로 떠날 때 물을 것을 알려 주고, 확인 창은 여기서 한 번만 띄운다.
 *        같은 화면 안에서 칸만 옮기는 주소(# 뒤만 다름, T-40dr)는 묻지 않고 맨 위로 올리지도 않는다. 그 칸으로 가는 일은 화면이 한다(ReviewNav.jsx useSections).
 */
import { useEffect, useState } from 'react';

const EVENT = 'yuunnmy:navigate';
const here = () => window.location.pathname + window.location.search + window.location.hash;
const pathOf = (url) => url.split(/[?#]/)[0];

const leaveGuards = new Set();
let lastUrl = null;

/*
 * guard(갈 경로)는 물을 것이 없으면 null, 있으면 { text(그것만 물을 때의 글), why(여럿일 때의 한 줄), leave(떠나기로 하면 할 일) }나 그 배열을 돌려준다.
 * 돌려준 함수로 푼다. 까닭은 나중에 건 것(안쪽 칸)부터 적는다
 */
export function setLeaveGuard(guard) {
  leaveGuards.add(guard);
  return () => { leaveGuards.delete(guard); };
}

const leaveText = (asks) => (asks.length === 1 ? asks[0].text : ['떠나면 이렇게 돼요.', ...asks.map((ask) => `· ${ask.why}`), '떠날까요?'].join('\n'));

/* to로 떠나면 물을 것들. 로그아웃처럼 앱을 떠날 때는 첫 화면으로 가는 것과 같다 */
export const leaveAsks = (to = '/') => [...leaveGuards].reverse().flatMap((guard) => guard(pathOf(to))).filter(Boolean);

/* 물을 것이 있으면 한 번 묻는다. 떠나도 되면 true. 딸린 leave는 정말 떠날 때 부르는 쪽이 한다 */
export const confirmLeave = (asks) => !asks.length || window.confirm(leaveText(asks));

/* 앱 안 이동(링크, 뒤로 가기)을 해도 되는가. "취소"면 아무것도 바꾸지 않는다 */
function mayLeave(from, to) {
  if (pathOf(from) === pathOf(to)) return true;
  const asks = leaveAsks(to);
  if (!confirmLeave(asks)) return false;
  asks.forEach((ask) => ask.leave?.());
  return true;
}

/*
 * replace는 기록을 바꿔 쓰고, force는 떠나기 확인을 건너뛴다(방금 저장해 남은 변경이 없을 때). 옮겼으면 true.
 * 이미 그 칸(#)의 주소면 기록은 두고 화면에 다시 알려 그 칸으로 가게 한다
 */
export function navigate(to, { replace = false, force = false } = {}) {
  const from = here();
  if (to === from) {
    if (!to.includes('#')) return false;
    window.dispatchEvent(new Event(EVENT));
    return true;
  }
  if (!force && !mayLeave(from, to)) return false;
  if (replace) window.history.replaceState(null, '', to);
  else window.history.pushState(null, '', to);
  lastUrl = to;
  window.dispatchEvent(new Event(EVENT));
  if (!replace && pathOf(to) !== pathOf(from)) window.scrollTo(0, 0);
  return true;
}

export function useLocation() {
  const read = () => ({ path: window.location.pathname, query: new URLSearchParams(window.location.search), hash: window.location.hash });
  const [location, setLocation] = useState(read);
  useEffect(() => {
    lastUrl = here();
    const update = (e) => {
      /* 뒤로 가기를 멈추면 주소를 있던 곳으로 되돌린다 */
      if (e.type === 'popstate' && !mayLeave(lastUrl, here())) {
        window.history.pushState(null, '', lastUrl);
        return;
      }
      lastUrl = here();
      setLocation(read());
    };
    window.addEventListener('popstate', update);
    window.addEventListener(EVENT, update);
    return () => {
      window.removeEventListener('popstate', update);
      window.removeEventListener(EVENT, update);
    };
  }, []);
  return location;
}

/* 같은 앱 안 링크. 새 탭(ctrl/cmd 클릭)은 브라우저 기본 동작에 맡긴다. onGo는 옮겨 간 뒤에 부른다(떠나기 확인에서 멈추면 부르지 않는다) */
export function Link({ to, onGo, children, ...rest }) {
  const onClick = (e) => {
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    if (navigate(to)) onGo?.();
  };
  return <a href={to} onClick={onClick} {...rest}>{children}</a>;
}

