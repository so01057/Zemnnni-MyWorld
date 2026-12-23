/**
 * @파일명 : router
 * @설명 : 화면이 둘(/, /rooms/<service>)뿐이라 라우터 라이브러리 없이 history API로 주소를 다룬다.
 *        앱 안에서 옮긴 기록에는 state { inApp: true }를 남겨, 방 화면의 뒤로 가기 버튼이 브라우저 뒤로 가기와 같게 동작한다.
 */
import { useEffect, useState } from 'react';

const EVENT = 'notify:navigate';

export function navigate(to, { replace = false } = {}) {
  if (to === window.location.pathname + window.location.search) return;
  if (replace) window.history.replaceState(window.history.state, '', to);
  else window.history.pushState({ inApp: true }, '', to);
  window.dispatchEvent(new Event(EVENT));
}

/* 앱 안에서 들어온 화면이면 브라우저 뒤로 가기, 주소로 바로 연 화면이면 fallback으로 바꿔 간다 */
export function goBack(fallback) {
  if (window.history.state?.inApp) window.history.back();
  else navigate(fallback, { replace: true });
}

export const cameFromApp = () => !!window.history.state?.inApp;

export function useLocation() {
  const read = () => ({ path: window.location.pathname });
  const [location, setLocation] = useState(read);
  useEffect(() => {
    const update = () => setLocation(read());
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
