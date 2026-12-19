/**
 * @파일명 : uploadStore
 * @설명 : 리뷰마다 사진 올리기 줄을 들고 한 장씩 차례로 보내는 곳. 화면(React) 밖에 두어
 *        새 리뷰 화면에서 고른 사진이 리뷰를 만든 뒤(주소가 /reviews/new → /reviews/<id>로 바뀌어 화면이 다시 그려져도) 이어서 올라간다.
 *        줄 상태 규칙은 uploadQueue.js(순수 함수)이고, 여기서는 파일·미리보기 주소·보내기 차례만 다룬다.
 */
import { dismiss, dropWaiting, enqueue, isActive, markDone, markFailed, markUploading, nextWaiting, retry, retryAll, summary } from './uploadQueue.js';

const EMPTY = Object.freeze({ queue: [], uploaded: 0, total: 0, autoDraft: false });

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
  const running = new Set();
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
          const photos = await runner.upload(files.get(item.key));
          set(id, (s) => ({ queue: markDone(s.queue, item.key), uploaded: s.uploaded + 1 }));
          runner.onUploaded?.(photos);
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
    /* 이 리뷰의 보내기 방법을 정하고 기다리는 것이 있으면 보낸다. upload(file)은 서버 사진 목록을 돌려준다 */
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
