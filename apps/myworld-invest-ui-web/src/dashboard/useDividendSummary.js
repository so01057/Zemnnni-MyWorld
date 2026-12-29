/**
 * @작성자 : zemnnni
 * @파일명 : useDividendSummary
 * @작성일 : 2026-12-29
 * @설명 : 고른 해에 받은 배당의 요약을 읽는다. 서버가 모으는 중이면 잠시 뒤 다시 묻고, 떠난 해의 늦은 답은 버린다.
 */
import { useEffect, useState } from 'react';
import { errorMessage } from '@myworld/ui-common';
import { withTimeLimit } from '../common/timeLimit.js';

/* 서버가 아직 모으는 중이라고 하면 이만큼 뒤에 다시 묻는다. 끝없이 묻지는 않는다 */
export const COLLECTING_RETRY_MS = 5000;
export const COLLECTING_RETRIES = 12;

/* summary는 읽기 전과 읽지 못한 때 null이다. retry()는 처음부터 다시 읽는다 */
export function useDividendSummary(investApi, year) {
  const [summary, setSummary] = useState(null);
  const [error, setError] = useState('');
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    let timer = null;
    const read = async (retries) => {
      try {
        const got = await withTimeLimit((limited) => investApi.getDividendSummary(year, { signal: limited }), signal);
        if (signal.aborted) return;
        setSummary(got);
        if (got?.collecting && retries > 0) timer = setTimeout(() => read(retries - 1), COLLECTING_RETRY_MS);
      } catch (err) {
        if (!signal.aborted) setError(errorMessage(err, '받은 배당을 불러오지 못했어요.'));
      }
    };
    setSummary(null);
    setError('');
    read(COLLECTING_RETRIES);
    return () => { controller.abort(); clearTimeout(timer); };
  }, [investApi, year, attempt]);

  return { summary, error, retry: () => setAttempt((n) => n + 1) };
}
