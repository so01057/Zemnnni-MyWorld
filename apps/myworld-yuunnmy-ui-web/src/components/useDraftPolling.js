/**
 * @파일명 : useDraftPolling
 * @설명 : 초안 생성·의견 반영이 돌고 있으면(draftingYn = Y) 몇 초마다 리뷰를 다시 읽는다. 화면을 떠나면 멈춘다.
 *        리뷰 화면(초안 만들기)과 초안 보기(의견대로 다시 쓰기)가 같이 쓴다. 새 초안이 생기면 onDone(새 리뷰)을 부른다.
 *        poll.outcome은 lib/review.js pollStep 값('wait'·'timeout'·'failed'·'done'·'idle').
 */
import { useEffect, useRef, useState } from 'react';
import { POLL_INTERVAL_MS, pollStep } from '../lib/review.js';

export function useDraftPolling(reviews, review, setReview, onDone) {
  const [poll, setPoll] = useState(null); /* { startedAt, startVersion, outcome } */
  const drafting = review?.draftingYn === 'Y';
  const reviewId = review?.reviewId;
  const done = useRef(onDone);
  done.current = onDone;

  useEffect(() => {
    if (drafting && !poll) setPoll({ startedAt: Date.now(), startVersion: review.latestDraftVersion ?? 0, outcome: 'wait' });
  }, [drafting, poll, review]);

  useEffect(() => {
    if (!poll || poll.outcome !== 'wait' || !reviewId) return undefined;
    let active = true;
    const timer = setTimeout(async () => {
      try {
        const next = await reviews.get(reviewId);
        if (!active) return;
        setReview(next);
        const outcome = pollStep({ review: next, startedAt: poll.startedAt, now: Date.now(), startVersion: poll.startVersion });
        setPoll((p) => ({ ...p, outcome, tick: (p.tick ?? 0) + 1 }));
        if (outcome === 'done') done.current(next);
      } catch {
        if (active) setPoll((p) => ({ ...p, tick: (p.tick ?? 0) + 1 }));
      }
    }, POLL_INTERVAL_MS);
    return () => { active = false; clearTimeout(timer); };
  }, [poll, reviewId, reviews, setReview]);

  const restart = () => setPoll(null);
  return { poll, restart };
}
