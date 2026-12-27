/**
 * @작성자 : zemnnni
 * @파일명 : AlbumUpload
 * @작성일 : 2026-12-26
 * @설명 : 앨범에서 고른 사진을 올리기 전에 날짜를 확인하고 바꾸는 창. 보내기는 useUploadRun, 창의 모양은 UploadDialog를 기프티콘과 함께 쓴다.
 *        판단은 albumUpload.js, 찍은 날짜 읽기는 takenDate.js가 맡는다.
 *
 * Props:
 *   initialRows      readRows(files)의 결과
 *   myUserId         답을 못 받은 사진이 저장됐는지 가릴 때 쓴다
 *   calendar         올릴 캘린더. 창을 연 때의 것이고, 떠 있는 동안 바뀌지 않는다
 *   lost             그 캘린더가 목록에서 없어졌는지. 그러면 남은 것을 보내지 않고 알린다
 *   onUploaded()     한 번 보내기가 끝나 목록을 다시 받을 때(useUploadRun). 창은 아직 열려 있을 수 있다
 *   onClose(notice)  창을 닫을 때. notice는 앨범에 보일 안내({ warn, text })나 null
 */
import { memo, useCallback, useId, useMemo, useState } from 'react';
import { DatePicker, errorMessage } from '@myworld/ui-common';
import { canSend, makeRows, sendOrder, setAllDays, setDay, uploadBody, uploadNotice, wait } from './albumUpload.js';
import { HEAD_BYTES, takenDay } from './takenDate.js';
import UploadDialog, { UploadPreview, UploadState } from './UploadDialog.jsx';
import { createUploadCheck } from './uploadCheck.js';
import { useUploadRun } from './useUploadRun.js';
import { dayKeyOf, dayToDate } from './weekLayout.js';

/* 고른 파일을 줄로 만든다. 파일 머리만 읽고, 읽지 못한 파일은 찍은 날짜를 모르는 것으로 둔다 */
export async function readRows(files) {
  const takenDays = await Promise.all(files.map((file) => file.slice(0, HEAD_BYTES).arrayBuffer().then((head) => takenDay(new Uint8Array(head)), () => null)));
  return makeRows(files, takenDays, dayKeyOf(new Date()));
}

/* memo와 useMemo는 다른 줄이 바뀔 때 치던 날짜 조각이 지워지지 않게 한다(날짜 칸은 selected가 새 객체면 조각을 다시 채운다) */
const UploadRow = memo(function UploadRow({ row, running, lost, onDay, onRetry }) {
  const date = useMemo(() => dayToDate(row.day), [row.day]);
  const name = `${row.id + 1}번째 사진`;
  const undatedId = useId();
  const undated = row.undated && canSend(row);
  return (
    <li className="album-upload-row">
      <UploadPreview file={row.file} />
      <div className="album-upload-info">
        <p className="album-upload-name">{row.file.name}</p>
        {row.status !== 'invalid' && (
          <DatePicker mode="date" aria-label={`${name} 날짜`} aria-describedby={undated ? undatedId : undefined} selected={date} disabled={running || lost || row.status === 'done' || row.status === 'skipped'} onChange={(d) => d && onDay(row.id, dayKeyOf(d))} />
        )}
        {undated && <p className="album-upload-state" id={undatedId}>찍은 날짜 없음</p>}
        <UploadState row={row} name={name} running={running} lost={lost} onRetry={onRetry} />
      </div>
    </li>
  );
});

export default function AlbumUpload({ initialRows, calendar, lost, api, myUserId, onUploaded, onClose }) {
  const [check] = useState(() => createUploadCheck({ userId: myUserId }));
  const allLabelId = useId();
  const [allDay, setAllDay] = useState(null);
  const allDate = useMemo(() => (allDay ? dayToDate(allDay) : null), [allDay]);
  const run = useUploadRun({
    initialRows, lost, orderOf: sendOrder, noticeOf: uploadNotice, onUploaded, onClose,
    sendRow: async (row, sending) => {
      const path = `/calendars/${calendar.id}/days/${row.day}/photos`;
      const { saved, list, timedOut, ...result } = await check.send(row, {
        listKey: path,
        list: (signal) => api(path, { signal }),
        post: (signal) => api(path, { method: 'POST', body: uploadBody(row), signal }),
        wait, messageOf: errorMessage, ...sending,
      });
      return { ...result, settle: list && ((all) => check.settle(all, path, list)) };
    },
    reread: (rows, signal) => check.reread(rows, (path, reading) => api(path, { signal: reading }), signal),
  });
  const { rows, locked, update } = run;

  const changeDay = useCallback((id, day) => { setAllDay(null); update((current) => setDay(current, id, day)); }, [update]);
  const changeAll = (date) => {
    if (!date) return;
    setAllDay(dayKeyOf(date));
    update((current) => setAllDays(current, dayKeyOf(date)));
  };

  const head = rows.length > 1 && (
    <div className="album-upload-all">
      <span className="form-label" id={allLabelId}>모두 같은 날짜로</span>
      <DatePicker mode="date" aria-labelledby={allLabelId} selected={allDate} disabled={locked || lost || !rows.some(canSend)} onChange={changeAll} />
    </div>
  );
  return (
    <UploadDialog run={run} noun="사진" calendarName={calendar.calendarName} head={head}>
      {rows.map((row) => <UploadRow key={row.id} row={row} running={locked} lost={lost} onDay={changeDay} onRetry={run.retry} />)}
    </UploadDialog>
  );
}
