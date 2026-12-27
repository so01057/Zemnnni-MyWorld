/**
 * @파일명 : draftPoller
 * @설명 : 초안이 끝날 때까지 리뷰를 다시 읽는다(T-128d). 처음 5분은 3초마다, 그 뒤로는 20초마다 읽고, 시간으로 멈추지 않는다.
 *        읽기가 실패해도 이어 간다. show(false)면 멈추고(숨은 탭), 다시 show(true)면 바로 한 번 읽은 뒤 이어 간다. 숨은 시간은 5분에 넣지 않는다.
 *        멈춘 뒤에 온 답은 버린다. React 없이 가짜 시계로 시험하려고 useDraftPolling에서 떼어 두었다.
 */
import { POLL_SLOW_AFTER_MS, pollDelay, pollStep } from './review.js';

/* onReview(읽은 리뷰), onSlow() 5분을 넘긴 때 한 번, onEnd(pollStep 값, 리뷰) 끝난 때 한 번 */
export function createDraftPoller({ read, startVersion, onReview, onSlow, onEnd }) {
  let waited = 0;
  let since = null; /* 읽고 있는 동안의 시작 때. 멈췄으면 null */
  let shownBefore = false;
  let slow = false;
  let ended = false;
  let run = 0;
  let timer = null;

  const elapsed = () => waited + (since === null ? 0 : Date.now() - since);
  const pause = () => {
    if (since === null) return;
    waited = elapsed();
    since = null;
    run += 1;
    clearTimeout(timer);
  };
  const tick = async () => {
    const mine = run;
    let review = null;
    try { review = await read(); } catch { /* 다음 차례에 다시 읽는다 */ }
    if (mine !== run) return;
    if (review) {
      onReview(review);
      const outcome = pollStep({ review, startVersion });
      if (outcome !== 'wait') {
        ended = true;
        pause();
        onEnd(outcome, review);
        return;
      }
    }
    if (!slow && elapsed() >= POLL_SLOW_AFTER_MS) {
      slow = true;
      onSlow();
    }
    timer = setTimeout(tick, pollDelay(elapsed()));
  };

  return {
    show(visible) {
      if (!visible) { pause(); shownBefore = true; return; }
      if (ended || since !== null) return;
      since = Date.now();
      timer = setTimeout(tick, shownBefore ? 0 : pollDelay(waited));
      shownBefore = true;
    },
    stop() { ended = true; pause(); },
  };
}
