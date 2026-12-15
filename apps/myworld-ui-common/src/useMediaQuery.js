import { useEffect, useState } from 'react';
import { matchesMediaQuery, subscribeMediaQuery } from './mediaQuery.js';

/**
 * @파일명 : useMediaQuery
 * @설명 : CSS 미디어 쿼리가 지금 맞는지(boolean). 화면 폭이 바뀌면 다시 그리고, query가 바뀌면 다시 구독한다.
 */
export function useMediaQuery(query) {
  const [matches, setMatches] = useState(() => matchesMediaQuery(query));
  useEffect(() => {
    setMatches(matchesMediaQuery(query));
    return subscribeMediaQuery(query, setMatches);
  }, [query]);
  return matches;
}
