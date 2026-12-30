/**
 * @파일명 : draftStart
 * @설명 : "초안 만들기"를 누른 뒤 서버가 정말 시작했는지 알아내는 규칙(T-128k). 화면(ReviewPage)은 여기서 정한 대로 그린다.
 *        답이 ANSWER_WAIT_MS 동안 없으면 요청을 끊는다(withDeadline). 초안 요청이 끊겼으면 시작했는지 모르는 것이라 다시 보내지 않고,
 *        리뷰를 다시 읽어 서버의 상태를 따른다(lib/review.js createReviewLoader.readState, 실패하면 STATE_RETRY_MS 뒤마다 한 번씩).
 *        저장과 새 리뷰 만들기는 30초에 끊지 않는다(sendWrite). 끊어도 서버가 저장을 마칠 수 있어, 단추를 풀면 같은 리뷰가 둘 생긴다.
 *        답이 늦으면 서버를 읽어 저장됐는지 보고(settleWrite), 결과를 알 때까지 다시 보내지 않는다.
 *        새 리뷰 만들기는 화면마다 요청 키 하나를 실어(createReviewMaker, T-128n), 결과를 모른 채 끝난 뒤 다시 보내도 리뷰가 하나만 생긴다.
 */
import { lostSave, sentFields } from './merge.js';
import { createBody, patchBody } from './review.js';

export const ANSWER_WAIT_MS = 30_000;
/* 상태 읽기가 실패했을 때 다시 읽기까지 기다리는 시간. 차례로 한 번씩, 모두 세 번 */
export const STATE_RETRY_MS = [2000, 4000, 8000];
/* 저장과 새 리뷰 만들기의 답을 끝까지 기다리는 시간. 이때까지 답이 없으면 끊는다 */
export const WRITE_WAIT_MS = 120_000;
/* 이보다 오래 기다리면 기다리는 중이라고 글로 알린다 */
export const SLOW_ASK_MS = 1000;

export const UNREAD_TEXT = '지금 상태를 읽지 못했어요.';
export const NOT_STARTED_TEXT = '초안을 시작하지 못했어요. 다시 눌러 주세요.';
const NO_ANSWER_TEXT = '서버의 답이 없어요. 잠시 뒤 다시 해 주세요.';
export const NOT_SAVED_TEXT = '저장되지 않았어요. 다시 눌러 주세요.';
export const WRITE_WAITING_TEXT = '서버의 답이 늦어 저장됐는지 아직 몰라요. 잠시 뒤 "다시 확인"을 눌러 주세요.';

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

/* 리뷰 화면이 기다리는 읽기와 초안 요청에 모두 끝이 있게 한다. 저장과 새 리뷰 만들기는 sendWrite로 보내고, 나머지 요청(사진 올리기 등)은 그대로다 */
export const withDeadlines = (reviews) => ({
  ...reviews,
  get: (reviewId) => withDeadline((signal) => reviews.get(reviewId, { signal })),
  drafts: (reviewId) => withDeadline((signal) => reviews.drafts(reviewId, { signal })),
  list: () => withDeadline((signal) => reviews.list({ signal })),
  startDraft: (reviewId) => withDeadline((signal) => reviews.startDraft(reviewId, { signal })),
});

/* 이 오류면 서버가 저장하지 않은 것이 확실한가. 끊김과 5xx는 저장했을 수 있다 */
export const isRefused = (error) => error?.status >= 400 && error.status < 500;

/*
 * 저장이나 새 리뷰 만들기를 한 번 보낸다. first는 ANSWER_WAIT_MS까지만 기다리는 답(지나면 noAnswer 오류), end는 끝까지 기다린 결과 { answer } 또는 { error }다.
 * result는 end가 끝난 뒤의 그 값이고, 그전에는 null이다
 */
export function sendWrite(send) {
  const write = { result: null };
  write.end = withDeadline(send, { ms: WRITE_WAIT_MS }).then((answer) => ({ answer }), (error) => ({ error })).then((result) => {
    write.result = result;
    return result;
  });
  write.first = withDeadline(async () => {
    const { answer, error } = await write.end;
    if (error) throw error;
    return answer;
  });
  return write;
}

const pause = (ms) => new Promise((resolve) => { setTimeout(resolve, ms); });

/*
 * 답이 늦은 쓰기(write)가 저장됐는지 알 때까지 기다린다. 다시 보내지는 않는다.
 *   look()   서버를 읽어 { found(저장된 리뷰, 없으면 null), now(읽은 리뷰) }를 준다
 *   show(s)  'check' 읽는 중, 'waiting' 읽었지만 아직 없다, 'unread' 읽지 못했다
 *   nudged() 사람이 "다시 확인"을 누르거나 화면을 떠나면 끝나는 promise
 * 저장된 리뷰를 돌려준다(늦게 온 답이거나 읽은 것). 저장되지 않았으면 그 오류를 던진다. 요청이 끝난 뒤에 읽어 없던 것이면 error.unsaved에 읽은 것을 담는다
 */
export async function settleWrite(write, { look, show, nudged, isHere = () => true, waits = STATE_RETRY_MS }) {
  let left = [...waits];
  for (;;) {
    show('check');
    const ended = write.result;
    if (ended && !ended.error) return ended.answer;
    if (isRefused(ended?.error)) throw ended.error;
    const orEnd = (promise) => (ended ? promise : Promise.race([promise, write.end.then(() => 'ended')]));
    const got = await orEnd(look().catch(() => null));
    if (got === 'ended') continue;
    if (got?.found) return got.found;
    if (got && ended) throw Object.assign(ended.error.noAnswer ? Object.assign(new Error(NOT_SAVED_TEXT), { local: true }) : ended.error, { unsaved: got });
    if (!got && left.length) {
      await orEnd(pause(left.shift()));
      continue;
    }
    if (ended && !isHere()) throw ended.error;
    show(got ? 'waiting' : 'unread');
    /* 떠난 화면에는 누를 사람이 없으니 요청이 끝나기만 기다린다 */
    const woke = await orEnd(isHere() ? nudged() : new Promise(() => {}));
    left = woke === 'ended' ? [...waits] : [];
  }
}

/* 다시 읽은 리뷰(now)에 이 화면이 보낸 저장(form, body)이 들어 있는가. before는 보내기 전의 리뷰. 협찬 코드는 서버가 다듬으므로 바뀌었는지만 본다 */
export function isSaved({ before, now, form, body }) {
  const differs = sentFields(patchBody(now, form) ?? {});
  const sponsor = (review) => JSON.stringify([review?.sponsorTemplateId ?? null, review?.sponsorCode ?? null]);
  return sentFields(body).every((field) => !differs.includes(field) || (field === 'sponsor' && sponsor(now) !== sponsor(before)));
}

/*
 * 내 리뷰 목록에서 방금 보낸 새 리뷰(form)를 찾는다. known은 보내기 전에 있던 리뷰의 id(모르면 null).
 * 서버가 다듬거나 바꿀 수 있는 칸(장소, 컨셉, 협찬)은 견주지 않는다. 사진이나 초안이 있으면 방금 만든 것이 아니다
 */
export const findCreated = (list, known, form) => (list ?? []).find((r) => {
  if (known?.has(r.reviewId) || r.photoCount || r.latestDraftVersion || r.draftingYn === 'Y') return false;
  const differs = patchBody(r, form) ?? {};
  return !['postType', 'storeName', 'menus', 'points', 'extraRequest'].some((key) => key in differs);
}) ?? null;

/* 요청 키. randomUUID는 https와 localhost에서만 있어, 없으면 같은 길이의 임의 값을 짓는다 */
export const newRequestKey = () => globalThis.crypto.randomUUID?.()
  ?? Array.from(globalThis.crypto.getRandomValues(new Uint8Array(16)), (byte) => byte.toString(16).padStart(2, '0')).join('');

/*
 * 새 리뷰 화면 하나의 만들기(T-128n). 화면을 열 때 지은 요청 키를 이 화면의 모든 만들기에 싣는다. 글을 고쳐 다시 보내도 키는 같다:
 * 서버는 같은 키로 이미 만든 리뷰가 있으면 새로 만들지 않고 그 리뷰를 준다. 키는 여기(메모리)에만 둔다.
 * make(form)이 돌려주는 resent는 앞서 보낸 만들기의 결과를 몰랐다는 뜻이다. 그때 받은 리뷰(created)는 앞서 보낸 글로 만들어졌을 수 있다
 *   known   이 화면을 열 때 있던 리뷰의 id(모르면 null)
 *   settle  (write, look) 답이 늦은 만들기의 결과를 기다린다(settleWrite)
 */
export function createReviewMaker(requestKey = newRequestKey()) {
  const unsure = []; /* 만들어졌는지 모르는 채 보낸 폼들 */
  return {
    async make(form, { create, list, known, settle }) {
      const resent = unsure.length > 0;
      unsure.push(form);
      const write = sendWrite((signal) => create({ ...createBody(form), requestKey }, { signal }));
      const look = () => list().then((reviews) => ({ found: unsure.map((sent) => findCreated(reviews, known, sent)).find(Boolean) ?? null }));
      try {
        const created = await write.first.catch((err) => {
          if (err.noAnswer) return settle(write, look);
          throw err;
        });
        return { created, resent };
      } catch (err) {
        if (isRefused(err)) unsure.pop();
        throw err;
      }
    },
  };
}

/* 결과를 아직 모르는 저장. 다시 읽을 때 겹친 칸으로 보지 않게 한다(lib/merge.js) */
export const unsureSave = (form, body) => lostSave(form, body, null);

const isDraftingAlready = (error) => error?.code === 'REVIEW017';

/* 이 오류만으로는 서버가 초안을 만드는 중인지 알 수 없는가. 끊김과 5xx는 시작했을 수 있고, REVIEW017은 이미 만드는 중이다. 다른 4xx는 시작하지 않은 것이 확실하다 */
export const isStartUnsure = (error) => isDraftingAlready(error) || !isRefused(error);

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

/* "저장"을 누를 수 없는 까닭. 사진을 올리는 동안에는 누를 수 있다. 저장됐는지 모르는 동안(late)에는 옆 단추가 "다시 확인"이다 */
export function saveBlockText({ busy, late }) {
  if (late === 'waiting' || late === 'unread') return '저장됐는지 아직 몰라 지금은 누를 수 없어요. "다시 확인"을 눌러 주세요.';
  return draftBlockText({ busy: late ?? busy });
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
