/**
 * @작성자 : zemnnni
 * @파일명 : GifticonUpload
 * @작성일 : 2026-12-26
 * @설명 : 고른 기프티콘 그림을 올리기 전에 장마다 이름과 만료일(둘 다 선택)을 넣는 창. 보내기는 useUploadRun, 창의 모양은 UploadDialog를 사진과 함께 쓴다.
 *        판단은 gifticonUpload.js가 맡는다.
 *
 * Props:
 *   files            고른 파일들
 *   calendar         올릴 캘린더. 창을 연 때의 것이고, 떠 있는 동안 바뀌지 않는다
 *   lost             그 캘린더가 목록에서 없어졌는지. 그러면 남은 것을 보내지 않고 알린다
 *   onUploaded(count)  한 번 보내기가 끝나 목록을 다시 받을 때(useUploadRun). 창은 아직 열려 있을 수 있다
 *   onClose(notice)  창을 닫을 때. notice는 보관함에 보일 안내({ warn, text })나 null
 */
import { memo, useCallback, useRef, useState } from 'react';
import { errorMessage } from '@myworld/ui-common';
import { uploadNotice, wait } from './albumUpload.js';
import ExpiryField from './ExpiryField.jsx';
import { TITLE_MAX } from './gifticon.js';
import { editRow, firstPartial, gifticonBody, gifticonOrder, makeGifticonRows, sendGifticon } from './gifticonUpload.js';
import UploadDialog, { UploadPreview, UploadState } from './UploadDialog.jsx';
import { createUploadCheck } from './uploadCheck.js';
import { useUploadRun } from './useUploadRun.js';

const expiryId = (rowId) => `gifticon-upload-expiry-${rowId}`;
const focusExpiry = (row) => document.getElementById(expiryId(row.id))?.querySelector('input')?.focus();

const UploadRow = memo(function UploadRow({ row, running, lost, onPatch, onRetry }) {
  const name = `${row.id + 1}번째 기프티콘`;
  const disabled = running || lost || row.status === 'done' || row.status === 'skipped';
  return (
    <li className="album-upload-row">
      <UploadPreview file={row.file} className="gifticon-upload-preview" />
      <div className="album-upload-info">
        <p className="album-upload-name">{row.file.name}</p>
        {row.status !== 'invalid' && (
          <>
            <label className="gifticon-upload-field">
              <span className="form-label">이름 (선택)</span>
              <input type="text" className="form-input" aria-label={`${name} 이름 (선택)`} maxLength={TITLE_MAX} autoComplete="off" value={row.title} disabled={disabled} onChange={(e) => onPatch(row.id, { title: e.target.value })} />
            </label>
            <div className="gifticon-upload-field">
              <span className="form-label" aria-hidden="true">만료일 (선택)</span>
              <ExpiryField id={expiryId(row.id)} label={`${name} 만료일 (선택)`} day={row.expireDate} state={row.dateState} disabled={disabled} onChange={(expireDate, dateState) => onPatch(row.id, { expireDate, dateState })} />
            </div>
          </>
        )}
        <UploadState row={row} name={name} running={running} lost={lost} onRetry={onRetry} />
      </div>
    </li>
  );
});

export default function GifticonUpload({ files, calendar, lost, api, onUploaded, onClose }) {
  const [initialRows] = useState(() => makeGifticonRows(files));
  const [check] = useState(() => createUploadCheck());
  const run = useUploadRun({
    initialRows, lost, orderOf: gifticonOrder, noticeOf: (rows) => uploadNotice(rows, '기프티콘'), onUploaded, onClose,
    sendRow: async (row, isStopped) => {
      const path = `/calendars/${calendar.id}/gifticons`;
      const { saved, ...result } = await check.send(row, {
        list: (signal) => api(path, { query: { used: 'N', limit: 1 }, signal }),
        post: (signal) => api(path, { method: 'POST', body: gifticonBody(row), signal }),
        sender: sendGifticon, wait, isStopped, messageOf: errorMessage,
      });
      return result;
    },
  });
  const { rows, running, update } = run;
  const patch = useCallback((id, values) => update((current) => editRow(current, id, values)), [update]);
  const submit = () => {
    const partial = running ? null : firstPartial(rows);
    if (partial) focusExpiry(partial); else run.submit();
  };
  /* 줄이 memo라 함수를 새로 만들지 않는다. 한 줄에 글자를 칠 때 다른 줄의 날짜 칸까지 다시 그리지 않게 한다 */
  const latestRows = useRef(rows);
  latestRows.current = rows;
  const runRetry = run.retry;
  const retry = useCallback((id) => {
    const partial = firstPartial(latestRows.current.filter((r) => r.id === id));
    if (partial) focusExpiry(partial); else runRetry(id);
  }, [runRetry]);
  return (
    <UploadDialog run={run} noun="기프티콘" calendarName={calendar.calendarName} onSubmit={submit}>
      {rows.map((row) => <UploadRow key={row.id} row={row} running={running} lost={lost} onPatch={patch} onRetry={retry} />)}
    </UploadDialog>
  );
}
