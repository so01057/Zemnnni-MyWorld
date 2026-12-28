/**
 * @작성자 : zemnnni
 * @파일명 : settingsStore
 * @작성일 : 2026-12-28
 * @설명 : 개인화 설정의 읽기와 저장을 한 줄로 세운다. PUT /settings는 전체를 덮어쓰므로, 앞 저장이 끝난 뒤 그 결과에 다음 바꿈만 얹어 보낸다.
 *        화면 값은 늘 "마지막으로 저장된 값 + 아직 줄에 있는 바꿈"이다. 저장에 실패하면 그 바꿈만 빠져 저절로 되돌아가고,
 *        그사이 같은 칸을 다시 바꾼 것은 줄에 남아 있어 덮이지 않는다.
 *        됐는지 모르게 실패하면(답이 끊김, 시간 초과, 5xx) 한 번 다시 읽어 저장된 값에 맞추고, 바꾼 값이 저장돼 있으면 성공으로 친다.
 *        화면을 떠날 때는 아직 저장되지 않은 바꿈을 모두 얹어 한 번에 보내고(leave), 줄에 선 저장은 따로 보내지 않고 그 결과를 따른다.
 *        저장된 값을 모르면(아직 못 읽음) 저장하기 전에 먼저 읽는다. 기본값을 보내면 꺼 둔 Pink 표시를 켜 버리기 때문이고, 못 읽으면 저장도 실패한다.
 */
import { UNKNOWN_SETTINGS, readSettings, settingsPayload } from './planSettings.js';

/* 처음 읽기가 실패하면 이만큼 뒤에 한 번 더 읽는다 */
export const REREAD_DELAY_MS = 2000;
/* 답이 없는 요청 하나가 뒤의 저장을 끝없이 막지 않게 끊는 시간 */
export const REQUEST_LIMIT_MS = 20000;
export const SAVE_FAILED_MESSAGE = '설정을 저장하지 못했어요. 잠시 뒤 다시 시도해 주세요.';
/* 떠나며 한 번에 보낸 저장이 대신하게 된 요청을 끊는 까닭 */
const REPLACED = new Error('떠날 때 한 번에 보낸 저장이 대신한다');
const SLOW_MESSAGE = '연결이 느려 끝내지 못했어요. 잠시 뒤 다시 시도해 주세요.';

/**
 * api(path, options)   앱의 plan API
 * onChange(settings)   화면이 쓸 값이 바뀔 때마다. unread는 다시 읽기까지 실패해 저장된 값을 모른다는 뜻이다
 * onSaveFailed(글)     change로 바꾼 것을 저장하지 못했을 때
 */
export function createSettingsStore({ api, onChange, onSaveFailed }) {
  let saved = null;
  /* 아직 저장되지 않은 바꿈(보내는 중인 것 포함). shown이면 화면에 먼저 보인다. left는 떠나며 한 번에 보낸 저장이다 */
  let jobs = [];
  let unread = false;
  let tail = Promise.resolve();
  let run = 0;
  let timer = null;
  let current = null;

  const publish = () => {
    const shown = jobs.filter((job) => job.shown).map((job) => job.edit);
    onChange({ ...Object.assign({}, saved ?? UNKNOWN_SETTINGS, ...shown), unread: unread && saved === null });
  };

  const inLine = (task) => {
    const done = tail.then(task);
    tail = done.catch(() => {});
    return done;
  };

  const request = async (call) => {
    const controller = new AbortController();
    const { signal } = controller;
    const limit = setTimeout(() => controller.abort(new Error(SLOW_MESSAGE)), REQUEST_LIMIT_MS);
    current = controller;
    try {
      const answer = await call(signal);
      signal.throwIfAborted();
      return answer;
    } catch (error) {
      /* 끊은 요청은 브라우저가 어떤 오류를 주든 끊은 까닭으로 실패한다 */
      signal.throwIfAborted();
      throw error;
    } finally {
      clearTimeout(limit);
      if (current === controller) current = null;
    }
  };

  const read = async () => {
    saved = readSettings(await request((signal) => api('/settings', { signal })));
    publish();
  };
  const readIfUnknown = async () => { if (saved === null) await read(); };

  const putByApi = (body, signal) => api('/settings', { method: 'PUT', body, signal });

  /* 저장되면 null. 됐는지 모르게 실패했지만 다시 읽어 saved를 맞췄으면 그 오류를 돌려주고, 나머지는 던진다 */
  const put = async (next, send) => {
    const body = JSON.stringify(settingsPayload(next));
    try {
      await request((signal) => send(body, signal));
    } catch (error) {
      if (error === REPLACED || error.status < 500) throw error;
      try {
        await read();
      } catch {
        throw error;
      }
      return error;
    }
    saved = next;
    return null;
  };

  const isSaved = (edit) => Object.keys(edit).every((key) => saved[key] === edit[key]);

  /* 줄의 차례가 온 바꿈 하나를 저장한다. 그사이 떠나며 한 번에 보냈으면(left가 바뀌었으면) 제 요청의 실패 대신 그 결과를 따른다 */
  const store = async (job) => {
    for (;;) {
      const { left } = job;
      try {
        if (!left) await readIfUnknown();
        const error = await (left ?? put({ ...saved, ...job.edit }, putByApi));
        if (error && !isSaved(job.edit)) throw error;
        return;
      } catch (error) {
        if (job.left === left) throw error;
      }
    }
  };

  const enqueue = (job) => {
    jobs = [...jobs, job];
    return inLine(async () => {
      try {
        await store(job);
      } finally {
        jobs = jobs.filter((other) => other !== job);
        publish();
      }
    });
  };

  const stop = () => {
    run += 1;
    clearTimeout(timer);
  };

  return {
    /* 저장된 값을 읽는다. 모르는 채 실패하면 잠시 뒤 한 번 더 읽고, 그래도 모르면 unread로 알린다 */
    async load() {
      stop();
      const mine = run;
      unread = false;
      publish();
      const failed = await inLine(read).then(() => false, () => true);
      if (!failed || saved !== null || mine !== run) return;
      timer = setTimeout(() => {
        inLine(readIfUnknown).catch(() => {
          if (mine !== run) return;
          unread = true;
          publish();
        });
      }, REREAD_DELAY_MS);
    },
    stop,

    /* 화면을 먼저 바꾸고 저장한다. 실패하면 되돌리고 알린다. 같은 칸을 이미 다시 바꿨으면 그 저장이 스스로 알리므로 알리지 않는다 */
    async change(edit) {
      const saving = enqueue({ edit, shown: true });
      publish();
      const failed = await saving.then(() => false, () => true);
      if (failed && !jobs.some((later) => Object.keys(edit).some((key) => key in later.edit))) onSaveFailed(SAVE_FAILED_MESSAGE);
    },

    /* 저장이 끝나야 화면이 바뀐다. 실패는 부른 쪽(저장 단추가 있는 창)이 받아 보인다 */
    save: (edit) => enqueue({ edit, shown: false }),

    /*
     * 화면을 떠날 때 부른다. send(본문, signal)로 남은 바꿈을 한 번에 보낸다. pagehide 안에서 나가야 하므로 send까지 기다림 없이 부른다.
     * 보내는 중이던 요청은 늦게 닿아 이 저장을 덮지 않게 먼저 끊는다. 저장된 값을 모르거나 새로 보낼 것이 없으면 보내지 않는다
     */
    leave(send) {
      if (saved === null || jobs.every((job) => job.left)) return;
      current?.abort(REPLACED);
      const left = put(Object.assign({}, saved, ...jobs.map((job) => job.edit)), send);
      left.catch(() => {});
      jobs.forEach((job) => { job.left = left; });
    },
  };
}
