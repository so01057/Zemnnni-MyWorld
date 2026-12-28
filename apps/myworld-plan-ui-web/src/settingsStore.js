/**
 * @작성자 : zemnnni
 * @파일명 : settingsStore
 * @작성일 : 2026-12-28
 * @설명 : 개인화 설정의 읽기와 저장을 한 줄로 세운다. PUT /settings는 전체를 덮어쓰므로, 앞 저장이 끝난 뒤 그 결과에 다음 바꿈만 얹어 보낸다.
 *        화면 값은 늘 "마지막으로 저장된 값 + 아직 줄에 있는 바꿈"이다. 저장에 실패하면 그 바꿈만 빠져 저절로 되돌아가고,
 *        그사이 같은 칸을 다시 바꾼 것은 줄에 남아 있어 덮이지 않는다.
 *        저장된 값을 모르면(아직 못 읽음) 저장하기 전에 먼저 읽는다. 기본값을 보내면 꺼 둔 Pink 표시를 켜 버리기 때문이고, 못 읽으면 저장도 실패한다.
 */
import { UNKNOWN_SETTINGS, readSettings, settingsPayload } from './planSettings.js';

/* 처음 읽기가 실패하면 이만큼 뒤에 한 번 더 읽는다 */
export const REREAD_DELAY_MS = 2000;
/* 답이 없는 요청 하나가 뒤의 저장을 끝없이 막지 않게 끊는 시간 */
export const REQUEST_LIMIT_MS = 20000;
export const SAVE_FAILED_MESSAGE = '설정을 저장하지 못했어요. 잠시 뒤 다시 시도해 주세요.';
const SLOW_MESSAGE = '연결이 느려 끝내지 못했어요. 잠시 뒤 다시 시도해 주세요.';

/**
 * api(path, options)   앱의 plan API
 * onChange(settings)   화면이 쓸 값이 바뀔 때마다. unread는 다시 읽기까지 실패해 저장된 값을 모른다는 뜻이다
 * onSaveFailed(글)     change로 바꾼 것을 저장하지 못했을 때
 */
export function createSettingsStore({ api, onChange, onSaveFailed }) {
  let saved = null;
  let edits = [];
  let unread = false;
  let tail = Promise.resolve();
  let run = 0;
  let timer = null;

  const publish = () => onChange({ ...Object.assign({}, saved ?? UNKNOWN_SETTINGS, ...edits), unread: unread && saved === null });

  const inLine = (task) => {
    const done = tail.then(task);
    tail = done.catch(() => {});
    return done;
  };

  const request = async (options) => {
    const controller = new AbortController();
    const limit = setTimeout(() => controller.abort(new Error(SLOW_MESSAGE)), REQUEST_LIMIT_MS);
    try {
      return await api('/settings', { ...options, signal: controller.signal });
    } finally {
      clearTimeout(limit);
    }
  };

  const read = async () => {
    saved = readSettings(await request());
    publish();
  };
  const readIfUnknown = async () => { if (saved === null) await read(); };

  const send = async (edit) => {
    await readIfUnknown();
    const next = { ...saved, ...edit };
    await request({ method: 'PUT', body: JSON.stringify(settingsPayload(next)) });
    saved = next;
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
      edits = [...edits, edit];
      publish();
      const failed = await inLine(async () => {
        try {
          await send(edit);
        } finally {
          edits = edits.filter((e) => e !== edit);
          publish();
        }
      }).then(() => false, () => true);
      if (failed && !edits.some((later) => Object.keys(edit).some((key) => key in later))) onSaveFailed(SAVE_FAILED_MESSAGE);
    },

    /* 저장이 끝나야 화면이 바뀐다. 실패는 부른 쪽(저장 단추가 있는 창)이 받아 보인다 */
    save(edit) {
      return inLine(async () => {
        await send(edit);
        publish();
      });
    },
  };
}
