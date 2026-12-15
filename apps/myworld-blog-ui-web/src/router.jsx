/**
 * @파일명 : router
 * @설명 : 화면이 몇 개뿐이라 라우터 라이브러리 없이 history API로 주소를 다룬다.
 *        글 주소(/posts/<slug>)를 그대로 공유할 수 있어야 해서 해시가 아닌 경로를 쓴다.
 *        글 편집기처럼 저장하지 않은 내용이 있는 화면은 setLeaveGuard로 떠나기 전에 묻는다.
 */
import { useEffect, useState } from 'react';

const EVENT = 'blog:navigate';
const here = () => window.location.pathname + window.location.search;

let leaveGuard = null;
let lastUrl = null;

/* guard가 false를 돌려주면 앱 안 이동(링크, 뒤로 가기)을 멈춘다. 돌려준 함수로 푼다 */
export function setLeaveGuard(guard) {
  leaveGuard = guard;
  return () => { if (leaveGuard === guard) leaveGuard = null; };
}

const mayLeave = () => !leaveGuard || leaveGuard();

/* replace는 기록을 바꿔 쓰고, force는 떠나기 확인을 건너뛴다(방금 저장해 남은 변경이 없을 때) */
export function navigate(to, { replace = false, force = false } = {}) {
  if (to === here()) return;
  if (!force && !mayLeave()) return;
  if (replace) window.history.replaceState(null, '', to);
  else window.history.pushState(null, '', to);
  lastUrl = to;
  window.dispatchEvent(new Event(EVENT));
  if (!replace) window.scrollTo(0, 0);
}

export function useLocation() {
  const read = () => ({ path: window.location.pathname, query: new URLSearchParams(window.location.search) });
  const [location, setLocation] = useState(read);
  useEffect(() => {
    lastUrl = here();
    const update = (e) => {
      /* 뒤로 가기를 멈추면 주소를 있던 곳으로 되돌린다 */
      if (e.type === 'popstate' && lastUrl !== here() && !mayLeave()) {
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

/* 같은 앱 안 링크. 새 탭(ctrl/cmd 클릭)은 브라우저 기본 동작에 맡긴다 */
export function Link({ to, children, ...rest }) {
  const onClick = (e) => {
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    navigate(to);
  };
  return <a href={to} onClick={onClick} {...rest}>{children}</a>;
}

/* 목록 필터를 주소 쿼리로 만든다. 빈 값은 뺀다 */
export function listPath(filters) {
  const params = new URLSearchParams();
  Object.entries(filters).forEach(([k, v]) => { if (v) params.set(k, v); });
  const qs = params.toString();
  return qs ? `/?${qs}` : '/';
}
