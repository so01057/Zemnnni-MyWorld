/**
 * @작성자 : zemnnni
 * @파일명 : settingsStore
 * @작성일 : 2026-12-28
 * @설명 : 개인화 설정을 언제 읽고 저장할지 정한다. 바꾼 칸만 보내므로 다른 칸의 저장은 서로 기다리지 않는다. 같은 칸은 앞 저장이 끝난 뒤 마지막 값만 보낸다.
 *        토큰이 바뀌거나 떠나며 거듭 보낸 저장도 앞 저장으로 친다.
 *        화면 값은 늘 "저장된 값 + 아직 확인되지 않은 바꿈"이다. 저장에 실패하면 그 바꿈만 빠져 저절로 되돌아간다.
 *        답은 뒤바뀌어 올 수 있어, 칸마다 언제 안 값인지(knownAt) 적고 그보다 먼저 보낸 읽기의 값은 쓰지 않는다.
 */
import { UNKNOWN_SETTINGS } from './planSettings.js';
import { REREAD_LIMIT_MS } from './settingsLeave.js';

/* 처음 읽기가 실패하면 이만큼 뒤에 한 번 더 읽는다 */
export const REREAD_DELAY_MS = 2000;
/* 저장도 다시 읽기도 실패한 바꿈을 되돌리기 전에 기다리는 시간. WebKit은 떠날 때 요청을 pagehide보다 먼저 실패시키므로, 바로 버리면 떠나며 보낼 것이 남지 않는다 */
export const GIVE_UP_DELAY_MS = 1000;
export const SAVE_FAILED_MESSAGE = '설정을 저장하지 못했어요. 잠시 뒤 다시 시도해 주세요.';

const cellsOf = Object.keys;
const wait = (ms) => new Promise((resolve) => { setTimeout(resolve, ms); });

/**
 * read(limitMs)        저장된 설정을 읽는다. limitMs를 주면 그 시간에 끊는다
 * send(edit)           바꾼 칸만 저장하고 저장된 설정을 돌려준다. 떠날 때도 쓰므로 부르는 즉시 나가야 한다
 * onChange(settings)   화면이 쓸 값이 바뀔 때마다. known은 저장된 값을 읽었다는 뜻이고, unread는 다시 읽기까지 실패해 모른다는 뜻이다
 * onSaveFailed(글)     change로 바꾼 것을 저장하지 못했을 때
 */
export function createSettingsStore({ read, send, onChange, onSaveFailed }) {
  let saved = UNKNOWN_SETTINGS;
  let known = false;
  let unread = false;
  /* 아직 확인되지 않은 바꿈. 바꾼 차례대로 있고, shown이면 화면에 먼저 보인다 */
  let jobs = [];
  /* leave로 거듭 보내 아직 끝나지 않은 저장 */
  let resends = [];
  let clock = 0;
  const knownAt = {};
  /* 칸마다, 됐는지 모르게 실패한 저장이 끝난 때. knownAt이 이보다 뒤가 아니면 저장된 값을 믿을 수 없다 */
  const doubtedAt = {};
  let run = 0;
  let timer = null;

  const publish = () => {
    onChange({ ...Object.assign({}, saved, ...jobs.filter((job) => job.shown).map((job) => job.edit)), unread: unread && !known, known });
  };
  const tick = () => { clock += 1; return clock; };
  const learn = (answer, cells, at) => {
    cells.filter((cell) => !(knownAt[cell] > at)).forEach((cell) => {
      saved = { ...saved, [cell]: answer[cell] };
      knownAt[cell] = at;
    });
    publish();
  };
  const isDoubted = (cell) => cell in doubtedAt && !(knownAt[cell] > doubtedAt[cell]);
  const reread = async (limitMs) => {
    const at = tick();
    const answer = await read(limitMs);
    known = true;
    learn(answer, cellsOf(answer), at);
  };

  const resendOf = (edit) => resends.find((resend) => cellsOf(edit).some((cell) => cell in resend.edit));

  /* 바꿈 하나를 보낸다. 저장되면 null, 아니면 그 오류를 돌려준다. 같은 칸을 거듭 보낸 저장이 늦게 닿아 이 값을 덮지 않게 그것이 끝난 뒤에 보낸다. 기다리는 사이 새 바꿈이 대신했으면 보내지 않는다 */
  const patch = async (job) => {
    while (resendOf(job.edit)) await resendOf(job.edit).ended;
    if (!jobs.includes(job)) return null;
    job.sending = true;
    const error = await send(job.edit).then((answer) => learn(answer, cellsOf(job.edit), tick()), (e) => e);
    job.sending = false;
    /* 됐는지 모르는 실패: 끊김, 시간 초과, 5xx */
    if (error && !(error.status < 500)) cellsOf(job.edit).forEach((cell) => { doubtedAt[cell] = tick(); });
    return error ?? null;
  };

  /* 저장되지 않으면 그 오류를 던진다. 그사이 같은 칸을 다시 바꿨으면 그 저장이 대신하므로 조용히 끝난다 */
  const store = async (edit, shown) => {
    const replacedBy = (next, old) => cellsOf(old).every((cell) => cell in next);
    const job = { edit, shown, sending: false };
    jobs = jobs.filter((other) => other.sending || !replacedBy(edit, other.edit));
    const ahead = jobs.filter((other) => cellsOf(edit).some((cell) => cell in other.edit)).map((other) => other.answered);
    jobs = [...jobs, job];
    job.answered = Promise.all(ahead).then(() => patch(job));
    publish();
    const isReplaced = () => !jobs.includes(job) || jobs.some((other) => other !== job && replacedBy(other.edit, edit));
    try {
      const error = await job.answered;
      if (!error || isReplaced()) return;
      /* 이 저장이나 같은 칸의 앞 저장이 됐는지 모르면 한 번 다시 읽어 맞춘다 */
      const isRead = cellsOf(edit).some(isDoubted) && await reread(REREAD_LIMIT_MS).then(() => true, () => wait(GIVE_UP_DELAY_MS));
      const isStored = isRead && cellsOf(edit).every((cell) => saved[cell] === edit[cell]);
      if (!isStored && !isReplaced()) throw error;
    } finally {
      jobs = jobs.filter((other) => other !== job);
      publish();
    }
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
      const failed = await reread().then(() => false, () => true);
      if (!failed || known || mine !== run) return;
      timer = setTimeout(() => reread().catch(() => {
        if (mine !== run) return;
        unread = true;
        publish();
      }), REREAD_DELAY_MS);
    },
    stop,

    /* 화면을 먼저 바꾸고 저장한다. 실패하면 되돌리고 알린다. 못 읽었다고 보이던 중에 저장이 됐으면 서버에 닿는 것이니 한 번 읽어 본다 */
    change: (edit) => store(edit, true).then(() => (unread && !known ? reread().catch(() => {}) : undefined), () => onSaveFailed(SAVE_FAILED_MESSAGE)),

    /* 저장이 끝나야 화면이 바뀐다. 실패는 부른 쪽(저장 단추가 있는 창)이 받아 보인다 */
    save: (edit) => store(edit, false),

    /* 화면을 떠날 때와 새 토큰을 받았을 때 부른다. 아직 확인되지 않은 칸의 마지막 값을 기다리지 않고 한 번에 보낸다 */
    leave() {
      if (jobs.length === 0) return;
      const resend = { edit: Object.assign({}, ...jobs.map((job) => job.edit)) };
      const end = () => { resends = resends.filter((other) => other !== resend); };
      resend.ended = send(resend.edit).then(end, end);
      resends = [...resends, resend];
    },
  };
}
