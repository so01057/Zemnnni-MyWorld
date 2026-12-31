/**
 * @파일명 : uploadStore
 * @설명 : 리뷰마다 사진 올리기 줄을 들고 한 장씩 차례로 보내는 곳. 화면(React) 밖에 두어
 *        새 리뷰 화면에서 고른 사진이 리뷰를 만든 뒤(주소가 /reviews/new → /reviews/<id>로 바뀌어 화면이 다시 그려져도) 이어서 올라간다.
 *        줄 상태 규칙은 uploadQueue.js(순수 함수)이고, 여기서는 파일·미리보기 주소·보내기 차례만 다룬다.
 */
import { dismiss, dropWaiting, enqueue, isActive, markDone, markFailed, markUploading, nextWaiting, placeUploaded, retry, retryAll, summary } from './uploadQueue.js';

const EMPTY = Object.freeze({ queue: [], uploaded: 0, total: 0, autoDraft: false, placing: false });

const waitingCount = (queue) => queue.filter((i) => i.status === 'waiting').length;

/* 다시 시도로 기다림이 된 장만큼 진행 수의 분모를 늘린다. 그전에 끝난 묶음이면 새로 센다 */
function requeue(state, queue) {
  const added = waitingCount(queue) - waitingCount(state.queue);
  const fresh = !state.queue.some(isActive);
  return { queue, uploaded: fresh ? 0 : state.uploaded, total: (fresh ? 0 : state.total) + added };
}

/*
 * preview: (file) => 미리보기 주소(브라우저는 URL.createObjectURL), release: (url) => 주소 돌려주기.
 * node:test에서는 둘 다 가짜를 넣는다.
 */
export function createUploadStore({ preview = () => null, release = () => {} } = {}) {
  const states = new Map();
  const files = new Map();
  const previews = new Map();
  const runners = new Map();
  const orders = new Map(); /* 줄 항목 key → 고른 차례 */
  const photoOrders = new Map(); /* 올라간 photoId → 고른 차례 */
  const running = new Set();
  const landed = new Map(); /* 리뷰 id → 마지막으로 올라간 photoId(모르면 null). 화면의 사진 목록에 나타나면 지운다(showed) */
  const listeners = new Set();
  let seq = 0;

  const get = (id) => states.get(id) ?? EMPTY;
  const emit = () => listeners.forEach((fn) => fn());

  /* 줄에서 빠진 항목의 파일과 미리보기 주소를 놓는다 */
  const forget = (before, after) => {
    const kept = new Set(after.map((i) => i.key));
    for (const item of before) {
      if (kept.has(item.key)) continue;
      files.delete(item.key);
      orders.delete(item.key);
      const url = previews.get(item.key);
      if (url) release(url);
      previews.delete(item.key);
    }
  };

  const set = (id, change) => {
    const prev = get(id);
    const next = { ...prev, ...change(prev) };
    forget(prev.queue, next.queue);
    if (next.queue.length === 0 && !next.autoDraft) states.delete(id);
    else states.set(id, next);
    emit();
  };

  /*
   * 다시 시도한 사진은 서버가 맨 뒤에 붙이므로 고른 순서의 자리로 옮긴다(서버 순서 API).
   * 다음 장을 보내기 전에 끝내 순서 요청과 올리기가 엇갈리지 않는다. 옮기지 못하면 맨 뒤에 둔다(끌어서 바꿀 수 있다).
   * 옮기는 동안은 placing을 켜 화면이 사진 옮기기를 막는다(두 순서 요청이 엇갈리지 않게, #190 리뷰 후속). 끝나거나 실패하면 끈다.
   */
  async function place(id, runner, photos, order) {
    if (!Array.isArray(photos) || photos.length === 0 || order == null) return photos;
    photoOrders.set(photos[photos.length - 1].photoId, order);
    const ids = runner.reorder && placeUploaded(photos, (photoId) => photoOrders.get(photoId));
    if (!ids) return photos;
    set(id, () => ({ placing: true }));
    try {
      const next = await runner.reorder(ids);
      if (Array.isArray(next)) return next;
      const byId = new Map(photos.map((p) => [p.photoId, p]));
      return ids.map((photoId) => byId.get(photoId));
    } catch {
      return photos; /* 사진은 올라갔다. 자리만 맨 뒤로 남는다 */
    } finally {
      set(id, () => ({ placing: false }));
    }
  }

  async function run(id) {
    if (running.has(id)) return;
    running.add(id);
    try {
      for (;;) {
        const runner = runners.get(id);
        const item = runner && nextWaiting(get(id).queue);
        if (!item) break;
        set(id, (s) => ({ queue: markUploading(s.queue, item.key) }));
        try {
          const order = orders.get(item.key);
          let photos = await runner.upload(files.get(item.key));
          landed.set(id, photos?.at?.(-1)?.photoId ?? null);
          photos = await place(id, runner, photos, order);
          set(id, (s) => ({ queue: markDone(s.queue, item.key), uploaded: s.uploaded + 1 }));
          /* 올라가는 사이 화면이 바뀌었으면 지금 화면에 알린다. 시작한 화면은 이미 닫혔다 */
          (runners.get(id) ?? runner).onUploaded?.(photos);
        } catch (e) {
          set(id, (s) => ({ queue: markFailed(s.queue, item.key, { code: e?.code ?? null, message: runner.describe?.(e) ?? null }) }));
        }
      }
    } finally {
      running.delete(id);
      emit();
    }
  }

  return {
    get,
    subscribe(fn) {
      listeners.add(fn);
      return () => listeners.delete(fn);
    },
    summary: (id) => summary(get(id).queue),
    /* 올라갔지만 화면의 사진 목록에는 아직 없을 수 있는 사진이 있는가. 줄이 먼저 비고 목록이 뒤에 바뀐다(T-128l) */
    justLanded: (id) => landed.has(id),
    /* 화면이 이 사진 목록을 그렸다 */
    showed(id, photos) {
      const last = landed.get(id);
      if (photos.some((p) => last === null || p.photoId === last)) landed.delete(id);
    },
    previewOf(key) {
      if (!previews.has(key) && files.has(key)) previews.set(key, preview(files.get(key)));
      return previews.get(key) ?? null;
    },
    /* 고른 파일을 줄에 더한다. 지금 올리는 것이 없으면 진행 수(몇 장 중 몇 장)를 새로 센다 */
    add(id, list, photoCount = 0) {
      const keys = [];
      set(id, (s) => {
        const fresh = !s.queue.some(isActive);
        const queue = enqueue(s.queue, list, {
          photoCount,
          keyOf: (file) => {
            const key = `p${++seq}`;
            files.set(key, file);
            orders.set(key, seq);
            keys.push(key);
            return key;
          },
        });
        const waiting = queue.filter((i) => keys.includes(i.key) && i.status === 'waiting').length;
        return { queue, uploaded: fresh ? 0 : s.uploaded, total: (fresh ? 0 : s.total) + waiting };
      });
      if (runners.has(id)) run(id);
      return keys;
    },
    /*
     * 이 리뷰의 보내기 방법을 정하고 기다리는 것이 있으면 보낸다. upload(file)은 서버 사진 목록을 돌려준다.
     * reorder(photoIds)(있으면)는 다시 시도한 사진을 고른 순서 자리로 옮길 때 쓰고 서버 사진 목록을 돌려준다.
     */
    start(id, runner) {
      runners.set(id, runner);
      run(id);
    },
    /* 화면을 떠날 때. 보내기 방법을 놓아 다음 장부터 멈춘다(올리는 중인 한 장은 끝까지 간다) */
    stop(id) {
      runners.delete(id);
    },
    retry(id, key) {
      set(id, (s) => requeue(s, retry(s.queue, key)));
      run(id);
    },
    retryAll(id) {
      set(id, (s) => requeue(s, retryAll(s.queue)));
      run(id);
    },
    dismiss(id, key) {
      set(id, (s) => ({ queue: dismiss(s.queue, key) }));
    },
    /* 리뷰를 지웠을 때. 보내기 방법과 줄을 모두 버린다(실패한 장도). 올리는 중인 장이 없을 때만 부른다 */
    clear(id) {
      runners.delete(id);
      landed.delete(id);
      set(id, () => ({ queue: [], autoDraft: false, placing: false }));
    },
    dropWaiting(id) {
      set(id, (s) => ({ queue: dropWaiting(s.queue), autoDraft: false }));
    },
    /* 새 리뷰 화면('new')의 줄을 만든 리뷰 id로 옮긴다 */
    move(from, to) {
      const state = get(from);
      states.delete(from);
      if (state !== EMPTY) states.set(to, { ...state, queue: [...get(to).queue, ...state.queue] });
      emit();
    },
    /*
     * 받아들여지면 예약한 초안이 필요 없어지는 요청(확정, 의견)을 보낸다. 성공하면 예약을 지우고 실패하면 둔다. 사진 올리기는 그대로다.
     * 답을 기다리는 동안은 deciding이라 화면이 예약한 초안을 시작하지 않는다
     */
    async dropDraftAfter(id, request) {
      set(id, () => ({ deciding: true }));
      try {
        const result = await request();
        set(id, () => ({ autoDraft: false }));
        return result;
      } finally {
        set(id, () => ({ deciding: false }));
      }
    },
    /* 올리기가 끝나면 초안을 만들지. 화면이 다시 그려져도 남도록 여기 둔다 */
    setAutoDraft(id, autoDraft) {
      set(id, () => ({ autoDraft }));
    },
  };
}

/* 앱 전체에서 하나 */
export const uploads = createUploadStore({
  preview: (file) => (typeof URL !== 'undefined' && URL.createObjectURL ? URL.createObjectURL(file) : null),
  release: (url) => { if (typeof URL !== 'undefined' && URL.revokeObjectURL) URL.revokeObjectURL(url); },
});
