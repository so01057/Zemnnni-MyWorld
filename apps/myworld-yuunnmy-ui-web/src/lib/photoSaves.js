/**
 * @파일명 : photoSaves
 * @설명 : 리뷰마다 아직 끝나지 않은 사진 저장(순서, 종류, 메뉴, 캡션, 넣기·빼기, 지우기)을 안다(T-128j). 초안은 이것이 끝난 뒤에 시작해야
 *        화면에서 마지막으로 바꾼 대로 나온다. 화면(React) 밖에 두어, 화면을 떠났다가 돌아와도 앞 화면이 보낸 저장을 기다린다.
 */
export const PHOTO_WAIT_MS = 10_000;

/* settled가 'failed'·'slow'일 때의 안내. 'saved'면 없다 */
export const DRAFT_HELD_TEXT = {
  failed: '사진에서 바꾼 것을 저장하지 못해 초안을 만들지 않았어요. 사진을 확인해 주세요.',
  slow: '사진에서 바꾼 것을 아직 저장하고 있어요. 잠시 뒤 다시 눌러 주세요.',
};

/* 의견대로 다시 쓰기의 안내 */
export const REVISE_HELD_TEXT = {
  failed: '사진에서 바꾼 것을 저장하지 못해 의견을 보내지 않았어요. 사진 배치를 확인한 뒤 "의견대로 다시 쓰기"를 다시 눌러 주세요.',
  slow: '사진에서 바꾼 것을 아직 저장하고 있어요. 잠시 뒤 "의견대로 다시 쓰기"를 다시 눌러 주세요.',
};

export function createPhotoSaves({ waitMs = PHOTO_WAIT_MS } = {}) {
  const pending = new Map(); /* reviewId → 끝나지 않은 저장들 */
  const failed = new Set(); /* 마지막으로 press한 뒤 실패한 저장이 있는 리뷰 */
  const starts = new Map(); /* reviewId → 초안을 시작하는 중인 일 */

  const idle = async (reviewId) => {
    while (pending.has(reviewId)) await Promise.all(pending.get(reviewId));
  };

  return {
    /* 저장을 보내며(줄에서 차례를 기다릴 때부터) 적어 둔다. 받은 promise를 그대로 돌려준다 */
    track(reviewId, saving) {
      const list = pending.get(reviewId) ?? new Set();
      pending.set(reviewId, list);
      const one = saving.then(() => {}, () => { failed.add(reviewId); }).then(() => {
        list.delete(one);
        if (list.size === 0) pending.delete(reviewId);
      });
      list.add(one);
      return saving;
    },
    /* 초안 단추를 눌렀다. 그전에 실패한 저장은 이미 알렸으므로 잊는다 */
    press(reviewId) { failed.delete(reviewId); },
    hasFailed: (reviewId) => failed.has(reviewId),
    /*
     * 저장이 모두 끝나면 'saved', 단추를 누른 뒤 하나라도 실패했으면 'failed', from부터 waitMs가 지나도 남았으면 'slow'.
     * 기다리는 사이에 더해진 저장(캡션)도 기다린다. 저장을 끊지는 않는다
     */
    async settled(reviewId, from = Date.now()) {
      for (;;) {
        if (failed.has(reviewId)) return 'failed';
        if (!pending.has(reviewId)) return 'saved';
        const left = from + waitMs - Date.now();
        if (left <= 0) return 'slow';
        let timer;
        await Promise.race([...pending.get(reviewId), new Promise((r) => { timer = setTimeout(r, left); })]);
        clearTimeout(timer);
      }
    },
    /* 초안을 시작하는 일. run은 시작하지 않았으면 그 안내 글을, 초안 요청이 실패했으면 { error }를, 시작했거나 알릴 것이 없으면 null을 돌려준다 */
    start(reviewId, run) {
      const mine = run();
      const seen = mine.catch(() => null);
      starts.set(reviewId, seen);
      seen.then(() => { if (starts.get(reviewId) === seen) starts.delete(reviewId); });
      return mine;
    },
    /* 앞 화면이 남기고 간 것. 없으면 null이다 */
    leftover: (reviewId) => ({ saving: pending.has(reviewId) ? idle(reviewId) : null, starting: starts.get(reviewId) ?? null }),
  };
}

/* 앱 전체에서 하나 */
export const photoSaves = createPhotoSaves();
