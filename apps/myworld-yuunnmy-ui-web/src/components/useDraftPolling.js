/**
 * @파일명 : useDraftPolling
 * @설명 : 초안 생성·의견 반영이 돌고 있으면(draftingYn = Y) 끝날 때까지 리뷰를 다시 읽는다(간격은 lib/draftPoller.js). 화면을 떠나면 멈춘다.
 *        리뷰 화면(초안 만들기)과 초안 보기(의견대로 다시 쓰기)가 같이 쓴다. 새 초안이 생기면 onDone(새 리뷰)을 부른다.
 *        poll.outcome은 lib/review.js pollStep 값('wait'·'failed'·'done'·'idle')이고, poll.slow는 5분을 넘겼는지다(안내 글이 바뀐다).
 */
import { useEffect, useRef, useState } from 'react';
import { createDraftPoller } from '../lib/draftPoller.js';
import { usePageVisible } from './usePageVisible.js';

export function useDraftPolling(reviews, review, setReview, onDone) {
  const [poll, setPoll] = useState(null); /* { startVersion, outcome, slow } */
  const drafting = review?.draftingYn === 'Y';
  const reviewId = review?.reviewId;
  const done = useRef(onDone);
  done.current = onDone;
  const poller = useRef(null);
  const visible = usePageVisible();

  useEffect(() => {
    if (drafting && !poll) setPoll({ startVersion: review.latestDraftVersion ?? 0, outcome: 'wait', slow: false });
  }, [drafting, poll, review]);

  const waiting = poll?.outcome === 'wait';
  const startVersion = poll?.startVersion;
  useEffect(() => {
    if (!waiting || !reviewId) return undefined;
    const mine = createDraftPoller({
      read: () => reviews.get(reviewId),
      startVersion,
      onReview: setReview,
      onSlow: () => setPoll((p) => p && { ...p, slow: true }),
      onEnd: (outcome, next) => {
        setPoll((p) => p && { ...p, outcome });
        if (outcome === 'done') done.current(next);
      },
    });
    poller.current = mine;
    return () => { mine.stop(); poller.current = null; };
  }, [waiting, startVersion, reviewId, reviews, setReview]);

  /* 위에서 만든 것을 켜고 끈다. 만든 바로 뒤에도 돌게 같은 값을 함께 본다 */
  useEffect(() => { poller.current?.show(visible); }, [visible, waiting, startVersion, reviewId, reviews, setReview]);

  const restart = () => setPoll(null);
  return { poll, restart };
}
