/**
 * @작성자 : zemnnni
 * @파일명 : useCalendarView
 * @작성일 : 2026-12-26
 * @설명 : 지금 보기(월간·주간)와 바꾸는 함수. 뒤로·앞으로 가기로 주소가 바뀌면 보기도 따라간다. 규칙은 calendarView.js에 있다.
 */
import { useCallback, useEffect, useState } from 'react';
import { getSafeLocalStorage } from '@myworld/ui-common';
import { pushView, resolveView } from './calendarView.js';

const read = () => resolveView(window.location.search, getSafeLocalStorage());

export function useCalendarView() {
  const [view, setView] = useState(read);

  useEffect(() => {
    const onPop = () => setView(read());
    window.addEventListener('popstate', onPop);
    return () => window.removeEventListener('popstate', onPop);
  }, []);

  const changeView = useCallback((next) => {
    if (next === view) return;
    pushView({ history: window.history, location: window.location, storage: getSafeLocalStorage() }, view, next);
    setView(next);
  }, [view]);

  return [view, changeView];
}
