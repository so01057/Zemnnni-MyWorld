/**
 * @작성자 : zemnnni
 * @파일명 : albumUpload
 * @작성일 : 2026-12-26
 * @설명 : 앨범에서 사진 올리기의 규칙. 고른 파일을 줄(row)로 만들기, 붙일 날짜 바꾸기, 보내는 순서, 자리가 없을 때 다시 보내기, 안내 글.
 *        React 없이 판단만 두어 node:test로 확인한다.
 *
 * 줄: { id, file, uploadKey, day, undated, status, message }
 *   uploadKey 이 올리기를 가리키는 값(uploadKey.js). 다시 시도는 같은 값을, 날짜를 바꾸면 새 값을 쓴다
 *   undated  찍은 날짜를 몰라 오늘로 잡았다. 사람이 날짜를 바꾸면 풀린다
 *   status   'ready' | 'sending' | 'done' | 'failed'(다시 시도할 수 있다) | 'invalid'(형식·크기 때문에 보내지 않는다)
 *            | 'skipped'(사람이 그만두어 보내지 않았다. 다시 시도에도 넣지 않는다)
 *   unknown  'failed'인데 저장됐는지 알 수 없다(uploadCheck.js)
 *   unread   unknown인데 목록을 다시 읽지 못했다. 다시 읽을 목록을 가리키는 값(listKey)이고, 아니면 없다
 *   reason   unknown인 줄이 올라가지 않은 것으로 밝혀졌을 때 보일 글
 */
import { checkPhotoFile } from './dayPhotos.js';
import { newUploadKey } from './uploadKey.js';

/* 서버의 올리기 자리가 다 찼다(503). 서버가 주는 Retry-After와 같은 값이다. 다른 출처라 화면은 그 헤더를 읽지 못한다 */
export const BUSY_CODE = 'PLAN055';
export const BUSY_WAIT_MS = 3000;
const BUSY_RETRIES = 2;
export const BUSY_MESSAGE = '지금 올리는 사람이 많아요. 잠시 뒤 다시 시도해 주세요.';
/* 한 장을 보내기 시작해 이만큼 지나면 요청을 끊는다. 서버 앞단의 제한(2분 10초)보다 조금 길다 */
export const SEND_LIMIT_MS = 140000;
export const TIMEOUT_MESSAGE = '연결이 느려 올리지 못했어요. 다시 시도해 주세요.';
const TIMEOUT_STATUS = 408;
/* 이 상태부터는 서버가 저장한 뒤에 낸 오류일 수 있다 */
const SERVER_ERROR = 500;

/* takenDays: 파일과 같은 순서의 찍은 날짜. 모르면 null */
export function makeRows(files, takenDays, today) {
  return files.map((file, i) => {
    const invalid = checkPhotoFile(file);
    return { id: i, file, uploadKey: newUploadKey(), day: takenDays[i] ?? today, undated: !takenDays[i], status: invalid ? 'invalid' : 'ready', message: invalid ?? '' };
  });
}

export const patchRow = (rows, id, patch) => rows.map((r) => (r.id === id ? { ...r, ...patch } : r));

/* 앞 장 때문에 보내지 않기로 한 줄. 까닭은 창에 한 번만 보이므로 줄에는 글을 달지 않는다. 전에 보내 알 수 없게 끝난 줄은 그대로 둔다 */
export const blockRows = (rows, ids) => rows.map((r) => (ids.includes(r.id) && !r.unknown ? { ...r, status: 'failed', message: '' } : r));

/* 그만둔 뒤 남은 줄은 보내지 않은 것으로 둔다 */
export const skipRows = (rows) => rows.map((r) => (r.status === 'ready' ? { ...r, status: 'skipped' } : r));
/* 그만둔 뒤 알릴 실패(알 수 없음 포함)가 남았으면 창을 닫지 않는다 */
export const hasFailure = (rows) => rows.some((r) => r.status === 'failed');

export const canSend = (row) => row.status === 'ready' || row.status === 'failed';

/* 날짜를 바꾸면 다른 올리기라 앞서 읽지 못한 목록으로 가리지 않는다 */
const onDay = (row, day) => ({ ...row, day, undated: false, ...(row.day !== day && { uploadKey: newUploadKey(), unread: null }) });
export const setDay = (rows, id, day) => rows.map((r) => (r.id === id ? onDay(r, day) : r));
/* 이미 올린 사진과 올릴 수 없는 사진은 그대로 둔다 */
export const setAllDays = (rows, day) => rows.map((r) => (canSend(r) ? onDay(r, day) : r));

/* 보낼 줄을 날짜별로, 같은 날은 고른 순서대로 */
export function sendOrder(rows) {
  return rows.filter(canSend).sort((a, b) => (a.day < b.day ? -1 : a.day > b.day ? 1 : a.id - b.id));
}

export const wait = (ms) => new Promise((resolve) => { setTimeout(resolve, ms); });

export function uploadBody({ uploadKey, file }) {
  const body = new FormData();
  body.append('uploadKey', uploadKey);
  body.append('file', file);
  return body;
}

/* 한 번 보낸다. 제한 시간이 지나면 요청을 끊고, 서버가 408로 답한 것과 같은 실패로 끝낸다. 끊어도 답하지 않는 요청을 기다리지 않는다 */
async function sendWithin(send) {
  const controller = new AbortController();
  let timer;
  const limit = new Promise((_, reject) => {
    timer = setTimeout(() => {
      reject(Object.assign(new Error(TIMEOUT_MESSAGE), { status: TIMEOUT_STATUS }));
      controller.abort();
    }, SEND_LIMIT_MS);
  });
  try {
    return await Promise.race([send(controller.signal), limit]);
  } finally {
    clearTimeout(timer);
  }
}

/*
 * 한 장을 보낸다. 사진, 그날 사진 창, 기프티콘이 모두 이것으로 보낸다. 자리가 없다는 답이면 기다렸다가 같은 장을 두 번까지 다시 보낸다.
 * 다른 실패는 다시 보내지 않는다. 제한 시간은 보낼 때마다 새로 세므로 차례를 기다린 시간은 들지 않는다.
 * send(signal)은 signal이 끊기면 요청을 끊는다. messageOf(e)는 실패를 사람에게 보일 글로 바꾼다.
 * 결과: { status: 'done' | 'failed' | 'ready', message, timedOut } - 'ready'는 자리가 없어 기다리는 사이 그만두어 올리지 않은 것이다(busy).
 *       timedOut은 시간 제한에 걸렸을 때, unsure는 네트워크 오류나 5xx로 끝났을 때만 있다.
 *       둘 다 서버에는 저장됐을 수 있어 uploadCheck.js가 목록을 다시 읽는다
 */
export async function sendPhoto(send, { wait, isStopped, messageOf }) {
  for (let retries = 0; ; retries++) {
    try {
      await sendWithin(send);
      return { status: 'done', message: '' };
    } catch (e) {
      if (e.status === TIMEOUT_STATUS) return { status: 'failed', message: TIMEOUT_MESSAGE, timedOut: true };
      if (e.code !== BUSY_CODE) {
        /* 상태가 없는 것은 네트워크 오류나 끊긴 답이다 */
        const unsure = !e.status || e.status >= SERVER_ERROR;
        return { status: 'failed', message: messageOf(e), ...(unsure && { unsure: true }) };
      }
      if (retries === BUSY_RETRIES) return { status: 'failed', message: BUSY_MESSAGE };
    }
    await wait(BUSY_WAIT_MS);
    if (isStopped()) return { status: 'ready', message: '', busy: true };
  }
}

/* 자리가 없어 기다리는 사이 사람이 그만둔 장은 보냈지만 올라가지 않은 것이라 실패로 보인다 */
export const stoppedWhileBusy = (result) => (result.busy ? { status: 'failed', message: BUSY_MESSAGE } : result);

export const countOf = (rows, status) => rows.filter((r) => r.status === status).length;

/* 올리지 못한 장, 저장됐는지 알 수 없는 장, 그만두어 보내지 않은 장을 따로 센다. 있는 것만 말한다 */
function leftParts(rows) {
  const unknown = rows.filter((r) => r.status === 'failed' && r.unknown).length;
  return { unknown, failed: countOf(rows, 'failed') + countOf(rows, 'invalid') - unknown };
}
const unknownText = (count) => `${count}장은 올라갔는지 알 수 없어요. 목록을 확인해 주세요.`;
const skippedText = (count) => `${count}장은 올리지 않았어요.`;

/* 한 번 보내기가 끝났는데 올리지 못한 것이 남았을 때 창에 보일 글 */
export function resultText(rows) {
  const done = countOf(rows, 'done');
  const skipped = countOf(rows, 'skipped');
  const { failed, unknown } = leftParts(rows);
  return [
    done > 0 && `${done}장을 올렸어요.`,
    failed > 0 && `${failed}장을 올리지 못했어요.`,
    unknown > 0 && unknownText(unknown),
    skipped > 0 && skippedText(skipped),
  ].filter(Boolean).join(' ');
}

export const PREPARING_TEXT = '올릴 준비를 하고 있어요…';

/*
 * 나가는 사진이 없을 때 그만둔 뒤의 줄. 실패한 장이 있으면 보내지 않은 장은 다시 시도에 섞이지 않게 넘기고, 없으면 그대로 두어 다시 올릴 수 있게 한다
 */
export const cancelRows = (rows) => (hasFailure(rows) ? skipRows(rows) : rows);

/* 그때의 글. 이 창에서 보낸 것이 없으면 올린 것이 없다고 하고, 있으면 결과 줄에 올리지 않은 장을 함께 센다 */
export function cancelledText(rows, noun = '사진') {
  if (rows.some((r) => ['done', 'failed', 'skipped'].includes(r.status))) return resultText(skipRows(rows));
  const count = rows.filter(canSend).length;
  return [`올린 ${noun}이 없어요.`, count > 1 && skippedText(count)].filter(Boolean).join(' ');
}

/* 올리기 단추의 글. 장 수는 누르면 나갈 장 수다. 올라갔는지 알 수 없는 장이 섞이면 실패했다고 하지 않는다 */
export function sendLabel(rows, cancelled) {
  const targets = rows.filter(canSend);
  const count = targets.length;
  if (hasFailure(rows)) return `${targets.every((r) => r.status === 'failed' && !r.unknown) ? '실패한 ' : ''}${count}장 다시 시도`;
  return cancelled ? `고른 ${count}장 올리기` : '올리기';
}

export const UNREAD_MESSAGE = '목록을 새로 불러오지 못했어요.';

/* 창을 닫은 뒤 앨범에 보일 안내. 한 장도 올리지 않았으면 null */
export function uploadNotice(rows, noun = '사진') {
  const done = countOf(rows, 'done');
  if (done === 0) return null;
  const { unknown } = leftParts(rows);
  const left = rows.length - done - unknown;
  const parts = [`${noun} ${done}장을 올렸어요.`, unknown > 0 && unknownText(unknown), left > 0 && skippedText(left)];
  return { warn: false, text: parts.filter(Boolean).join(' ') };
}
