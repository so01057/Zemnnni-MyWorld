/**
 * @작성자 : zemnnni
 * @파일명 : gifticonUpload
 * @작성일 : 2026-12-26
 * @설명 : 기프티콘 올리기의 규칙. 고른 파일을 줄로 만들기, 보낼 본문, 한도에 닿았을 때 멈추기. 줄의 상태와 다시 보내기는 albumUpload.js를 따른다.
 *
 * 줄: { id, file, uploadKey, title, expireDate, dateState, status, message }
 *   uploadKey   이 올리기를 가리키는 값(uploadKey.js). 다시 시도는 같은 값을, 이름이나 만료일을 바꾸면 새 값을 쓴다
 *   expireDate  'YYYY-MM-DD' 또는 null
 *   dateState   만료일 칸의 상태(ExpiryField). 'empty' | 'full' | 'partial'(덜 적었거나 없는 날짜). 'partial'이면 보내지 않는다
 */
import { canSend, sendPhoto, uploadBody } from './albumUpload.js';
import { checkPhotoFile } from './dayPhotos.js';
import { FULL_CODE, FULL_UPLOAD_MESSAGE } from './gifticon.js';
import { newUploadKey } from './uploadKey.js';

export function makeGifticonRows(files) {
  return files.map((file, i) => {
    const invalid = checkPhotoFile(file);
    return { id: i, file, uploadKey: newUploadKey(), title: '', expireDate: null, dateState: 'empty', status: invalid ? 'invalid' : 'ready', message: invalid ?? '' };
  });
}

/* 이름과 만료일 칸을 고친다. 보내는 것이 달라질 때만 새 값을 만든다 */
export const editRow = (rows, id, values) => rows.map((r) => {
  if (r.id !== id) return r;
  const next = { ...r, ...values };
  const same = next.title.trim() === r.title.trim() && next.expireDate === r.expireDate;
  return same ? next : { ...next, uploadKey: newUploadKey() };
});

/* 고른 순서대로 보낸다 */
export const gifticonOrder = (rows) => rows.filter(canSend);

export const firstPartial = (rows) => rows.find((r) => canSend(r) && r.dateState === 'partial') ?? null;

export function gifticonBody({ title, expireDate, ...row }) {
  const body = uploadBody(row);
  if (title.trim()) body.append('title', title.trim());
  if (expireDate) body.append('expireDate', expireDate);
  return body;
}

/* 한 장을 보낸다. 안 쓴 것이 한도에 닿았으면 다음 장도 같은 까닭으로 실패하므로 halt로 멈춘다 */
export async function sendGifticon(send, { messageOf, ...options }) {
  let full = false;
  const result = await sendPhoto(send, {
    ...options,
    messageOf: (e) => {
      full = e.code === FULL_CODE;
      return full ? '' : messageOf(e);
    },
  });
  return full ? { ...result, halt: FULL_UPLOAD_MESSAGE } : result;
}
