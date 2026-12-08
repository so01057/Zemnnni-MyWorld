/**
 * @파일명 : router
 * @설명 : 화면이 두 개(목록, 글)뿐이라 라우터 라이브러리 없이 history API로 주소를 다룬다.
 *        글 주소(/posts/<slug>)를 그대로 공유할 수 있어야 해서 해시가 아닌 경로를 쓴다.
 */
import { useEffect, useState } from 'react';

const EVENT = 'blog:navigate';

export function navigate(to) {
  if (to === window.location.pathname + window.location.search) return;
  window.history.pushState(null, '', to);
  window.dispatchEvent(new Event(EVENT));
  window.scrollTo(0, 0);
}

export function useLocation() {
  const read = () => ({ path: window.location.pathname, query: new URLSearchParams(window.location.search) });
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

/* 목록 필터를 주소 쿼리로 만든다. 빈 값은 뺀다 */
export function listPath(filters) {
  const params = new URLSearchParams();
  Object.entries(filters).forEach(([k, v]) => { if (v) params.set(k, v); });
  const qs = params.toString();
  return qs ? `/?${qs}` : '/';
}
