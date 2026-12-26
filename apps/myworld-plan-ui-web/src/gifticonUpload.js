/**
 * @작성자 : zemnnni
 * @파일명 : gifticonUpload
 * @작성일 : 2026-12-26
 * @설명 : 기프티콘 올리기의 규칙. 고른 파일을 줄로 만들기, 보낼 본문, 한도에 닿았을 때 멈추기. 줄의 상태와 다시 보내기는 albumUpload.js를 따른다.
 *
 * 줄: { id, file, title, expireDate, dateState, status, message }
 *   expireDate  'YYYY-MM-DD' 또는 null
 *   dateState   만료일 칸의 상태(gifticon.js datePartsState). 'partial'이면 보내지 않는다
 */
import { canSend, sendPhoto } from './albumUpload.js';
import { checkPhotoFile } from './dayPhotos.js';
import { FULL_CODE, FULL_UPLOAD_MESSAGE } from './gifticon.js';

export function makeGifticonRows(files) {
  return files.map((file, i) => {
    const invalid = checkPhotoFile(file);
    return { id: i, file, title: '', expireDate: null, dateState: 'empty', status: invalid ? 'invalid' : 'ready', message: invalid ?? '' };
  });
}

/* 고른 순서대로 보낸다 */
export const gifticonOrder = (rows) => rows.filter(canSend);

export const firstPartial = (rows) => rows.find((r) => canSend(r) && r.dateState === 'partial') ?? null;

export function gifticonBody({ file, title, expireDate }) {
  const body = new FormData();
  body.append('file', file);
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
