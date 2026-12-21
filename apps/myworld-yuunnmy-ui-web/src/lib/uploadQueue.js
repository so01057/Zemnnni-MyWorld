/**
 * @파일명 : uploadQueue
 * @설명 : 사진 올리기 줄 상태(순수 함수). 고른 사진은 한 장씩 차례로 올리고, 장마다 기다림·올리는 중·실패를 따로 보인다.
 *        서버는 한 요청에서 한 장이라도 어긋나면 그 요청 전체를 버리므로 한 요청에 한 장씩 보낸다.
 *        항목: { key, name, size, type, status: 'waiting'|'uploading'|'failed', code, message }
 *        올라간 항목은 줄에서 빠지고 서버 사진 목록에 나타난다.
 */
import { PHOTO_MAX_COUNT, precheckPhoto } from './review.js';

/* 실패하면 남은 장도 같은 이유로 거절되는 코드: 개수 초과, 초안 생성 중, 확정됨 */
export const STOP_CODES = ['REVIEW015', 'REVIEW017', 'REVIEW012'];

export const isActive = (item) => item.status === 'waiting' || item.status === 'uploading';

/* 서버 사진 수와 줄에서 아직 올릴 항목을 빼고 더 고를 수 있는 장 수 */
export function remainingSlots(photoCount, queue) {
  return Math.max(0, PHOTO_MAX_COUNT - (photoCount ?? 0) - queue.filter(isActive).length);
}

/*
 * 고른 파일을 줄 끝에 더한다. 보내기 전 검사(20MB, 모르는 형식)에 걸리면 바로 실패로,
 * 남은 자리(리뷰당 PHOTO_MAX_COUNT = 서비스 상한 200장)를 넘는 파일은 개수 초과 실패로 더한다. keyOf(file, i)는 항목 열쇠를 만든다.
 */
export function enqueue(queue, files, { photoCount = 0, keyOf }) {
  let slots = remainingSlots(photoCount, queue);
  const added = [...(files ?? [])].map((file, i) => {
    const base = { key: keyOf(file, i), name: file.name || `사진 ${i + 1}`, size: file.size, type: file.type };
    const code = precheckPhoto(file);
    if (code) return { ...base, status: 'failed', code, retryable: false };
    if (slots <= 0) return { ...base, status: 'failed', code: 'REVIEW015', retryable: false };
    slots -= 1;
    return { ...base, status: 'waiting', code: null };
  });
  return [...queue, ...added];
}

/* 다음에 올릴 항목. 이미 올리는 중이면 null(한 번에 한 장) */
export function nextWaiting(queue) {
  if (queue.some((i) => i.status === 'uploading')) return null;
  return queue.find((i) => i.status === 'waiting') ?? null;
}

const update = (queue, key, patch) => queue.map((i) => (i.key === key ? { ...i, ...patch } : i));

export const markUploading = (queue, key) => update(queue, key, { status: 'uploading', code: null, message: null });

/* 올라간 항목은 줄에서 뺀다(서버 사진 목록이 대신 보인다) */
export const markDone = (queue, key) => queue.filter((i) => i.key !== key);

/* 실패. 남은 장도 같은 이유로 거절될 코드면 기다리던 항목도 모두 같은 이유로 실패시킨다 */
export function markFailed(queue, key, { code = null, message = null } = {}) {
  const failed = update(queue, key, { status: 'failed', code, message, retryable: true });
  if (!STOP_CODES.includes(code)) return failed;
  return failed.map((i) => (i.status === 'waiting' ? { ...i, status: 'failed', code, message, retryable: true } : i));
}

/* 실패한 항목을 다시 기다림으로. 보내기 전 검사에 걸린 것(형식·크기)은 다시 보내도 같으므로 그대로 */
export function retry(queue, key) {
  return queue.map((i) => (i.key === key && i.status === 'failed' && i.retryable !== false ? { ...i, status: 'waiting', code: null, message: null } : i));
}

export const retryAll = (queue) => queue.reduce((q, i) => retry(q, i.key), queue);

/* 줄에서 뺀다(실패한 사진을 포기). 올리는 중인 항목은 빼지 않는다 */
export const dismiss = (queue, key) => queue.filter((i) => i.key !== key || i.status === 'uploading');

/* 떠나기·취소: 아직 보내지 않은 항목을 줄에서 뺀다. 올리는 중인 한 장은 끝까지 간다 */
export const dropWaiting = (queue) => queue.filter((i) => i.status !== 'waiting');

/*
 * 방금 올린 사진(서버가 맨 뒤에 붙인다)을 고른 순서의 자리로 옮길 새 id 순서. 옮길 필요가 없으면 null.
 * orderOf(photoId)는 이 화면에서 고른 차례(모르는 사진은 undefined). 다시 시도한 사진이 맨 뒤가 아니라
 * 고른 순서로 자기보다 뒤인 사진 가운데 가장 앞선 것 바로 앞에 들어간다. 그 사진이 아직 올라가지 않았으면 맨 뒤 그대로다.
 */
export function placeUploaded(photos, orderOf) {
  if (!Array.isArray(photos) || photos.length < 2) return null;
  const mine = orderOf(photos[photos.length - 1].photoId);
  if (mine == null) return null;
  let at = -1;
  let best = Infinity;
  photos.slice(0, -1).forEach((p, i) => {
    const o = orderOf(p.photoId);
    if (o != null && o > mine && o < best) { best = o; at = i; }
  });
  if (at < 0) return null;
  const ids = photos.map((p) => p.photoId);
  ids.splice(at, 0, ids.pop());
  return ids;
}

export function summary(queue) {
  const count = (s) => queue.filter((i) => i.status === s).length;
  const waiting = count('waiting');
  const uploading = count('uploading');
  const failed = count('failed');
  return { total: queue.length, waiting, uploading, failed, active: waiting + uploading > 0 };
}
