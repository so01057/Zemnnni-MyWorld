/**
 * @작성자 : zemnnni
 * @파일명 : dayUpload
 * @작성일 : 2026-12-27
 * @설명 : 그날 사진 창에서 올리는 줄(row)의 규칙. 한 장을 보내는 일은 앨범과 같은 sendPhoto(albumUpload.js)가 한다.
 *
 * 줄: { id, file, uploadKey, calendarId, status, message } - status는 albumUpload.js와 같다
 */
import { cancelledText, canSend, PREPARING_TEXT, resultText } from './albumUpload.js';
import { checkPhotoFile } from './dayPhotos.js';
import { newUploadKey } from './uploadKey.js';

export function makeDayRows(files, calendarId) {
  return files.map((file, i) => {
    const invalid = checkPhotoFile(file);
    return { id: i, file, uploadKey: newUploadKey(), calendarId, status: invalid ? 'invalid' : 'ready', message: invalid ?? '' };
  });
}

/* 다시 시도할 줄. 올릴 캘린더를 그사이 바꿨으면 다른 올리기라 새 값을 만든다 */
export const forCalendar = (row, calendarId) => (row.calendarId === calendarId ? row : { ...row, calendarId, uploadKey: newUploadKey() });

export const failedRows = (rows) => rows.filter((r) => r.status === 'failed' || r.status === 'invalid');

/* progress는 보내는 동안만 { at, total, preparing }. cancelled는 한 장도 보내기 전에 그만둔 것 */
export function dayUploadText({ rows, progress, cancelled }) {
  if (progress) return progress.preparing ? PREPARING_TEXT : `올리는 중 ${progress.at}/${progress.total}`;
  if (cancelled) return cancelledText(rows.filter(canSend).length);
  /* 실패가 있으면 이 한 줄이 그것까지 말한다. 실패 목록은 읽어 주는 자리 밖에 있다 */
  if (failedRows(rows).length > 0 || rows.some((r) => r.status === 'skipped')) return resultText(rows);
  return `${rows.length}/${rows.length}장 올렸어요`;
}
