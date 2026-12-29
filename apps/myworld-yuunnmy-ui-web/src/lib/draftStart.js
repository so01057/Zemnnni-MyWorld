/**
 * @파일명 : draftStart
 * @설명 : "초안 만들기"를 누른 뒤 서버가 정말 시작했는지 알아내는 규칙(T-128k). 화면(ReviewPage)은 여기서 정한 대로 그린다.
 *        답이 ANSWER_WAIT_MS 동안 없으면 요청을 끊는다(withDeadline). 초안 요청이 끊겼으면 시작했는지 모르는 것이라 다시 보내지 않고,
 *        리뷰를 다시 읽어 서버의 상태를 따른다(lib/review.js createReviewLoader.readState, 실패하면 STATE_RETRY_MS 뒤마다 한 번씩).
 */
export const ANSWER_WAIT_MS = 30_000;
/* 상태 읽기가 실패했을 때 다시 읽기까지 기다리는 시간. 차례로 한 번씩, 모두 세 번 */
export const STATE_RETRY_MS = [2000, 4000, 8000];
/* 이보다 오래 기다리면 기다리는 중이라고 글로 알린다 */
export const SLOW_ASK_MS = 1000;

export const UNREAD_TEXT = '지금 상태를 읽지 못했어요.';
export const NOT_STARTED_TEXT = '초안을 시작하지 못했어요. 다시 눌러 주세요.';
const NO_ANSWER_TEXT = '서버의 답이 없어요. 잠시 뒤 다시 해 주세요.';
const CREATE_NO_ANSWER_TEXT = '서버의 답이 없어요. 저장됐을 수 있으니 "내 리뷰"에서 확인해 주세요.';

/* send(signal)의 답을 기다린다. ms가 지나면 요청을 끊고 noAnswer 오류를 던진다. 끊기지 않는 요청이어도 기다리기는 끝난다 */
export async function withDeadline(send, { ms = ANSWER_WAIT_MS, text = NO_ANSWER_TEXT } = {}) {
  const stop = new AbortController();
  let timer;
  const late = new Promise((_, reject) => {
    timer = setTimeout(() => {
      const error = Object.assign(new Error(text), { noAnswer: true });
      reject(error);
      stop.abort(error);
    }, ms);
  });
  try {
    return await Promise.race([send(stop.signal), late]);
  } finally {
    clearTimeout(timer);
  }
}

/* 리뷰 화면의 단추가 기다리는 요청에 모두 끝이 있게 한다. 나머지 요청은 그대로다 */
export const withDeadlines = (reviews) => ({
  ...reviews,
  get: (reviewId) => withDeadline((signal) => reviews.get(reviewId, { signal })),
  drafts: (reviewId) => withDeadline((signal) => reviews.drafts(reviewId, { signal })),
  create: (body) => withDeadline((signal) => reviews.create(body, { signal }), { text: CREATE_NO_ANSWER_TEXT }),
  update: (reviewId, body) => withDeadline((signal) => reviews.update(reviewId, body, { signal })),
  startDraft: (reviewId) => withDeadline((signal) => reviews.startDraft(reviewId, { signal })),
});

const isDraftingAlready = (error) => error?.code === 'REVIEW017';

/* 이 오류만으로는 서버가 초안을 만드는 중인지 알 수 없는가. 끊김과 5xx는 시작했을 수 있고, REVIEW017은 이미 만드는 중이다. 다른 4xx는 시작하지 않은 것이 확실하다 */
export const isStartUnsure = (error) => isDraftingAlready(error) || !(error?.status >= 400 && error.status < 500);

/*
 * 초안을 요청하기 전의 리뷰(was)와 다시 읽은 리뷰(now)로 본 결과. error는 초안 요청의 오류(없으면 null)
 *   'drafting' 만드는 중  'done' 그사이 새 초안이 생겼다  'failed' 만들다 실패했다(까닭은 초안 칸이 보인다)
 *   'refused'  시작하지 않았다(refusedStart로 알린다)      'idle'   알릴 것이 없다
 */
export function startResult({ was, now, error = null }) {
  if (now.draftingYn === 'Y') return 'drafting';
  if ((now.latestDraftVersion ?? 0) > (was?.latestDraftVersion ?? 0)) return 'done';
  if (now.draftError && now.draftError !== was?.draftError) return 'failed';
  return error ? 'refused' : 'idle';
}

/* 시작하지 않은 것을 확인한 뒤에 보일 오류. "답이 없어요"와 "이미 만들고 있어요"는 이제 맞지 않는 말이다 */
export const refusedStart = (error) => (error.noAnswer || isDraftingAlready(error) ? { local: true, message: NOT_STARTED_TEXT } : error);

/* "초안 만들기"를 누를 수 없는 까닭. 누를 수 있으면 ''. 만드는 중(drafting)의 까닭은 초안 칸에 이미 보인다 */
export function draftBlockText({ busy, waitingUploads }) {
  if (busy === 'draft') return '초안을 요청하는 중이라 지금은 누를 수 없어요.';
  if (busy === 'check') return '지금 상태를 확인하는 중이라 지금은 누를 수 없어요.';
  if (busy === 'save') return '저장하는 중이라 지금은 누를 수 없어요.';
  return waitingUploads ? '사진을 올리는 중이라 지금은 누를 수 없어요. 다 올리면 초안을 만들어요.' : '';
}

/* 오래 기다릴 때 바에 보일 한 줄 */
export const SLOW_TEXT = { draft: '요청하는 중이에요. 잠시만 기다려 주세요.', check: '상태를 확인하는 중이에요. 잠시만 기다려 주세요.' };

/* 기다리기 시작했으면(waiting) SLOW_ASK_MS 뒤에 show(true). 돌려준 함수를 부르면 거둔다(useEffect에 그대로 쓴다) */
export function tellWhenSlow(waiting, show) {
  if (!waiting) return undefined;
  const timer = setTimeout(() => show(true), SLOW_ASK_MS);
  return () => {
    clearTimeout(timer);
    show(false);
  };
}
