/**
 * @작성자 : zemnnni
 * @파일명 : uploadCheck
 * @작성일 : 2026-12-27
 * @설명 : 저장됐는지 알 수 없게 끝난 올리기(시간 초과, 네트워크 오류, 502·503·504) 뒤에 목록을 다시 읽어 가리는 규칙.
 *        사진 목록에는 파일 이름이 없어 "올리기 전에 없던 사진, 내가 올렸고, 크기(바이트)가 같은 것"이 하나일 때만 올라간 것으로 센다.
 *        서버는 보낸 파일을 그대로 저장한다. 기프티콘 목록에는 올린 사람의 id와 크기가 없어 가리지 않고 "올라갔을 수도 있어요"로 남긴다.
 *        올리기 창(또는 고른 파일 묶음) 하나에 하나를 만들어 다시 시도까지 함께 쓴다.
 */
import { sendPhoto } from './albumUpload.js';

export const UNSURE_MESSAGE = '올라갔을 수도 있어요. 목록을 먼저 확인해 주세요.';
export const SLOW_TWICE_MESSAGE = '연결이 느려 올리지 못했어요. Wi-Fi처럼 더 빠른 연결에서 다시 시도해 주세요.';
/* 목록 읽기를 이만큼 기다린다. 끊긴 연결에서 올리기가 "보내는 중"에 멈춰 있지 않게 한다 */
export const READ_LIMIT_MS = 20000;

async function readWithin(read) {
  const controller = new AbortController();
  let timer;
  const limit = new Promise((_, reject) => {
    timer = setTimeout(() => {
      reject(new Error('list read timed out'));
      controller.abort();
    }, READ_LIMIT_MS);
  });
  try {
    return await Promise.race([read(controller.signal), limit]);
  } finally {
    clearTimeout(timer);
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

  const snapshot = async (listKey, list) => {
    if (knownOf.has(listKey)) return;
    knownOf.set(listKey, await readWithin(list).then((photos) => new Set(photos.map((p) => p.id)), () => null));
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
    open.set(slot, (open.get(slot) ?? new Set()).add(row.uploadKey));
    return found.verdict === 'none' ? found : { verdict: 'unsure' };
  };

  return {
    /*
     * 한 장을 보내고, 저장됐는지 알 수 없으면 목록을 다시 읽어 가린다.
     *   list(signal)  그 줄이 올라가는 목록을 읽는다
     *   listKey       사진 목록을 가리키는 값. 없으면(기프티콘) 가리지 않는다
     *   post(signal)  한 장을 보내고 저장된 것을 돌려준다
     *   sender        sendPhoto 또는 sendGifticon
     * 결과는 sender의 것에 더해, 알 수 없는 실패였으면 unsure, 목록을 다시 읽었으면 list, 저장한 답을 받았으면 saved.
     */
    async send(row, { listKey, list, post, sender = sendPhoto, ...options }) {
      if (listKey) await snapshot(listKey, list);
      let saved;
      const result = await sender(async (signal) => { saved = await post(signal); }, options);
      if (result.status === 'done') {
        if (saved?.id) knownOf.get(listKey)?.add(saved.id);
        return { ...result, saved };
      }
      if (!result.timedOut && !result.unsure) return result;

      const slowAgain = result.timedOut && timedOutFiles.has(row.file);
      if (result.timedOut) timedOutFiles.add(row.file);
      const failed = slowAgain && result.status === 'failed' ? { ...result, message: SLOW_TWICE_MESSAGE } : result;

      let photos;
      try {
        photos = await readWithin(list);
      } catch {
        return { ...failed, unsure: true };
      }
      const { verdict } = judge(row, listKey, photos);
      const read = listKey ? { list: photos } : {};
      if (verdict === 'found') return { status: 'done', message: '', unsure: true, ...read };
      const message = verdict === 'unsure' && !slowAgain && failed.status === 'failed' ? UNSURE_MESSAGE : failed.message;
      return { ...failed, message, unsure: true, ...read };
    },
  };
}
