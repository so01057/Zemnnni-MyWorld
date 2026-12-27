/**
 * @작성자 : zemnnni
 * @파일명 : uploadCheck
 * @작성일 : 2026-12-27
 * @설명 : 저장됐는지 알 수 없게 끝난 올리기(시간 초과, 네트워크 오류, 5xx) 뒤에 목록을 다시 읽어 가리는 규칙.
 *        사진 목록에는 파일 이름이 없어 "올리기 전에 없던 사진, 내가 올렸고, 크기(바이트)가 같은 것"이 하나일 때만 올라간 것으로 센다.
 *        서버는 보낸 파일을 그대로 저장한다. 기프티콘 목록에는 올린 사람의 id와 크기가 없어 가리지 않고 "올라갔을 수도 있어요"로 남긴다.
 *        올라갔는지 알 수 없는 장은 결과의 unknown으로 알려 올리지 못한 장과 따로 센다.
 *        목록을 다시 읽지 못한 장에는 unread를 남긴다. 사람이 "다시 불러오기"를 누르면 reread가 같은 규칙으로 다시 가린다.
 *        올리기 창(또는 고른 파일 묶음) 하나에 하나를 만들어 다시 시도까지 함께 쓴다.
 *        목록 읽기가 한 번 멈췄으면(시간 제한) 다음 날짜의 올리기 전 목록은 기다리지 않고 못 읽은 것으로 둔다.
 */
import { sendPhoto } from './albumUpload.js';

export const UNSURE_MESSAGE = '올라갔을 수도 있어요. 목록을 먼저 확인해 주세요.';
export const SLOW_TWICE_MESSAGE = '연결이 느려 올리지 못했어요. Wi-Fi처럼 더 빠른 연결에서 다시 시도해 주세요.';
/* 목록 읽기를 이만큼 기다린다. 끊긴 연결에서 올리기가 "보내는 중"에 멈춰 있지 않게 한다 */
export const READ_LIMIT_MS = 20000;

/* cancel이 끊기면 읽던 요청을 끊고 바로 끝낸다. onStall은 제한 시간이 지났을 때만 부른다 */
async function readWithin(read, { cancel, onStall }) {
  const controller = new AbortController();
  let timer;
  let end;
  const limit = new Promise((_, reject) => {
    end = (message) => {
      reject(new Error(message));
      controller.abort();
    };
    timer = setTimeout(() => { onStall(); end('list read timed out'); }, READ_LIMIT_MS);
  });
  const abort = () => end('list read cancelled');
  cancel?.addEventListener('abort', abort);
  try {
    return await Promise.race([read(controller.signal), limit]);
  } finally {
    clearTimeout(timer);
    cancel?.removeEventListener('abort', abort);
  }
}

/* known은 올리기 전 목록의 id. 읽지 못했으면 null이고, 그러면 전부터 있던 사진과 가릴 수 없다 */
export function findSaved(photos, { size, userId, known }) {
  const same = photos.filter((p) => p.byteSize === size && (!userId || p.uploaderId === userId) && !known?.has(p.id));
  if (same.length === 0) return { verdict: 'none' };
  if (known && userId && same.length === 1) return { verdict: 'found', photo: same[0] };
  return { verdict: 'unsure' };
}

export function createUploadCheck({ userId = '' } = {}) {
  const knownOf = new Map(); /* listKey → 올리기 전 id들(Set) 또는 null */
  const open = new Map(); /* listKey/크기 → 못 가린 채 실패한 uploadKey들. 같은 크기의 다른 장이 그 사진을 제 것으로 세지 않게 한다 */
  const timedOutFiles = new WeakSet();
  const unknownKeys = new Map(); /* 알 수 없게 끝난 적이 있는 uploadKey → 그때의 unread. 다시 보낸 답이 거절이어도 먼저 보낸 것은 모른다 */
  const hold = (slot, uploadKey) => open.set(slot, (open.get(slot) ?? new Set()).add(uploadKey));

  let stalled = false;
  const readList = (list, cancel) => readWithin(list, { cancel, onStall: () => { stalled = true; } });

  /* 그만두어 끊긴 읽기는 남기지 않는다. 다음에 올릴 때 다시 읽는다 */
  const snapshot = async (listKey, list, cancel) => {
    const known = await readList(list, cancel).then((photos) => new Set(photos.map((p) => p.id)), () => null);
    if (!cancel?.aborted) knownOf.set(listKey, known);
  };

  const judge = (row, listKey, photos) => {
    if (!listKey) return { verdict: 'unsure' };
    const known = knownOf.get(listKey);
    const found = findSaved(photos, { size: row.file.size, userId, known });
    const slot = `${listKey}/${row.file.size}`;
    const others = [...(open.get(slot) ?? [])].some((key) => key !== row.uploadKey);
    if (found.verdict === 'found' && !others) {
      known.add(found.photo.id);
      open.delete(slot);
      return found;
    }
    hold(slot, row.uploadKey);
    return found.verdict === 'none' ? found : { verdict: 'unsure' };
  };

  /* 새로 읽은 목록으로, 그 목록을 읽지 못해 알 수 없던 줄을 다시 가린다 */
  const settle = (rows, listKey, photos) => rows.map((row) => {
    if (row.unread !== listKey) return row;
    const { verdict } = judge(row, listKey, photos);
    if (verdict === 'unsure') {
      unknownKeys.set(row.uploadKey, null);
      return { ...row, message: UNSURE_MESSAGE, unread: null };
    }
    unknownKeys.delete(row.uploadKey);
    const known = { ...row, unknown: false, unread: null };
    return verdict === 'found' ? { ...known, status: 'done', message: '' } : { ...known, message: row.reason };
  });

  return {
    settle,
    /*
     * 읽지 못한 목록들을 다시 읽어 줄을 가린다. read(listKey, signal)은 목록 하나를 읽는다.
     * 결과: { rows, lists } - lists는 읽은 것만 담은 listKey → 사진들. 비었으면 하나도 읽지 못했다
     */
    async reread(rows, read, cancel) {
      const keys = [...new Set(rows.map((r) => r.unread).filter(Boolean))];
      const lists = new Map();
      await Promise.all(keys.map((key) => readList((signal) => read(key, signal), cancel).then((photos) => lists.set(key, photos), () => {})));
      return { rows: [...lists].reduce((all, [key, photos]) => settle(all, key, photos), rows), lists };
    },
    /*
     * 한 장을 보내고, 저장됐는지 알 수 없으면 목록을 다시 읽어 가린다.
     *   list(signal)  그 줄이 올라가는 목록을 읽는다
     *   listKey       사진 목록을 가리키는 값. 없으면(기프티콘) 가리지 않는다
     *   post(signal)  한 장을 보내고 저장된 것을 돌려준다
     *   sender        sendPhoto 또는 sendGifticon
     *   signal        보내기 전에 그만두면 끊는다. 읽던 목록 요청을 끊고, 늦게 온 답으로 보내지 않는다
     *   onSend()      보내기 직전에 한 번 부른다. 읽을 목록이 없으면 send를 부른 그 자리에서 바로 부른다
     * 결과는 sender의 것에 더해, 알 수 없는 실패였으면 unsure, 목록을 다시 읽었으면 list, 저장한 답을 받았으면 saved,
     * 올라갔는지 끝내 알 수 없으면 unknown과 reason, 목록을 다시 읽지 못했으면 unread(줄의 뜻은 albumUpload.js). 올리기 전 목록을 읽는 사이 그만두면 보내지 않고 'ready'다.
     */
    async send(row, { listKey, list, post, sender = sendPhoto, signal: cancel, onSend, ...options }) {
      if (listKey && !knownOf.has(listKey)) {
        if (stalled) knownOf.set(listKey, null);
        else await snapshot(listKey, list, cancel);
      }
      if (cancel?.aborted || options.isStopped()) return { status: 'ready', message: '' };
      onSend?.();
      let saved;
      const result = await sender(async (signal) => { saved = await post(signal); }, options);
      if (result.status === 'done') {
        if (saved?.id) knownOf.get(listKey)?.add(saved.id);
        return { ...result, saved };
      }
      if (!result.timedOut && !result.unsure) {
        return unknownKeys.has(row.uploadKey) ? { ...result, unknown: true, unread: unknownKeys.get(row.uploadKey), reason: result.message } : result;
      }

      const slowAgain = result.timedOut && timedOutFiles.has(row.file);
      if (result.timedOut) timedOutFiles.add(row.file);
      const failed = slowAgain ? { ...result, message: SLOW_TWICE_MESSAGE } : result;
      const unknown = ({ unread = null, ...extra }) => {
        unknownKeys.set(row.uploadKey, unread);
        return { ...failed, ...extra, unsure: true, unknown: true, unread, reason: failed.message };
      };

      let photos;
      try {
        photos = await readList(list);
      } catch {
        if (listKey) hold(`${listKey}/${row.file.size}`, row.uploadKey);
        /* 시간 초과의 글은 "올리지 못했어요"라 알 수 없는 장에는 쓰지 않는다 */
        return unknown({ unread: listKey, ...(failed.timedOut && { message: UNSURE_MESSAGE }) });
      }
      const { verdict } = judge(row, listKey, photos);
      const read = listKey ? { list: photos } : {};
      if (verdict === 'found') return { status: 'done', message: '', unsure: true, ...read };
      if (verdict === 'unsure') return unknown({ message: UNSURE_MESSAGE, ...read });
      unknownKeys.delete(row.uploadKey);
      return { ...failed, unsure: true, ...read };
    },
  };
}
