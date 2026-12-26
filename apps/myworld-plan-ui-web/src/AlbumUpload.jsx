/**
 * @작성자 : zemnnni
 * @파일명 : AlbumUpload
 * @작성일 : 2026-12-26
 * @설명 : 앨범에서 고른 사진을 올리기 전에 날짜를 확인하고 바꾸는 창. 한 장이 끝난 뒤 다음 장을 보내고, 실패한 사진은 남겨 다시 시도하게 한다.
 *        판단은 albumUpload.js, 찍은 날짜 읽기는 takenDate.js가 맡는다. 앱의 포인트 색을 물려받도록 .app-layout 안에 그린다.
 *
 * Props:
 *   initialRows      readRows(files)의 결과
 *   calendar         올릴 캘린더. 창을 연 때의 것이고, 떠 있는 동안 바뀌지 않는다
 *   lost             그 캘린더가 목록에서 없어졌는지. 그러면 남은 사진을 보내지 않고 알린다
 *   onUploaded()     한 번 보내기가 끝났고 한 장이라도 올라갔을 때. 창은 아직 열려 있을 수 있다
 *   onClose(notice)  창을 닫을 때. notice는 앨범에 보일 안내({ warn, text })나 null
 */
import { memo, useCallback, useEffect, useId, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { DatePicker, Dialog, errorMessage } from '@myworld/ui-common';
import { canSend, countOf, makeRows, patchRow, resultText, sendOrder, sendPhoto, setAllDays, setDay, uploadNotice } from './albumUpload.js';
import { lostNotice } from './album.js';
import AlbumWarning from './AlbumWarning.jsx';
import { focusLost } from './eventFocus.js';
import PlanModal from './PlanModal.jsx';
import { HEAD_BYTES, takenDay } from './takenDate.js';
import { useBackClose } from './useBackClose.js';
import { dayKeyOf } from './weekLayout.js';

const wait = (ms) => new Promise((resolve) => { setTimeout(resolve, ms); });
const dayToDate = (day) => { const [y, m, d] = day.split('-').map(Number); return new Date(y, m - 1, d); };

/* 고른 파일을 줄로 만든다. 파일 머리만 읽고, 읽지 못한 파일은 찍은 날짜를 모르는 것으로 둔다 */
export async function readRows(files) {
  const takenDays = await Promise.all(files.map((file) => file.slice(0, HEAD_BYTES).arrayBuffer().then((head) => takenDay(new Uint8Array(head)), () => null)));
  return makeRows(files, takenDays, dayKeyOf(new Date()));
}

function Preview({ file }) {
  const [url, setUrl] = useState(null);
  useEffect(() => {
    const created = URL.createObjectURL(file);
    setUrl(created);
    return () => URL.revokeObjectURL(created);
  }, [file]);
  /* 그릴 수 없는 파일은 빈 자리로 둔다 */
  return url ? <img className="album-upload-preview" src={url} alt="" loading="lazy" decoding="async" onError={() => setUrl(null)} /> : <span className="album-upload-preview" />;
}

/* memo와 useMemo는 다른 줄이 바뀔 때 치던 날짜 조각이 지워지지 않게 한다(날짜 칸은 selected가 새 객체면 조각을 다시 채운다) */
const UploadRow = memo(function UploadRow({ row, running, lost, onDay, onRetry }) {
  const date = useMemo(() => dayToDate(row.day), [row.day]);
  const name = `${row.id + 1}번째 사진`;
  const undatedId = useId();
  const undated = row.undated && canSend(row);
  return (
    <li className="album-upload-row">
      <Preview file={row.file} />
      <div className="album-upload-info">
        <p className="album-upload-name">{row.file.name}</p>
        {row.status !== 'invalid' && (
          <DatePicker mode="date" aria-label={`${name} 날짜`} aria-describedby={undated ? undatedId : undefined} selected={date} disabled={running || lost || row.status === 'done'} onChange={(d) => d && onDay(row.id, dayKeyOf(d))} />
        )}
        {undated && <p className="album-upload-state" id={undatedId}>찍은 날짜 없음</p>}
        {row.status === 'sending' && <p className="album-upload-state">올리는 중…</p>}
        {row.status === 'done' && <p className="album-upload-state">올렸어요</p>}
        {row.message && <AlbumWarning className="album-upload-warning">{row.message}</AlbumWarning>}
        {row.status === 'failed' && !lost && <button type="button" className="btn-secondary" aria-label={`${name} 다시 시도`} aria-disabled={running} onClick={() => onRetry(row.id)}>다시 시도</button>}
      </div>
    </li>
  );
});

export default function AlbumUpload({ initialRows, calendar, lost, api, onUploaded, onClose }) {
  const [rows, setRows] = useState(initialRows);
  const [progress, setProgress] = useState(null); /* 보내는 동안만 { at, total } */
  const [asking, setAsking] = useState(false); /* 올리는 중에 닫을지 묻는 창 */
  const [stopping, setStopping] = useState(false);
  const latest = useRef(rows);
  const runningRef = useRef(false);
  const stopped = useRef(false);
  const lostRef = useRef(lost);
  lostRef.current = lost;
  const submitRef = useRef(null);
  const closeRef = useRef(null);
  const allLabelId = useId();
  const [allDay, setAllDay] = useState(null);
  const allDate = useMemo(() => (allDay ? dayToDate(allDay) : null), [allDay]);
  const running = progress !== null;

  const commit = useCallback((next) => { latest.current = next; setRows(next); }, []);

  useEffect(() => {
    stopped.current = false;
    return () => { stopped.current = true; };
  }, []);

  /* 공통 창은 첫 입력칸(날짜)에 포커스를 두어 휴대폰 키보드가 바로 올라온다. 그 뒤에 도는 이 effect가 올리기 단추로 옮긴다 */
  useEffect(() => { submitRef.current.focus(); }, []);

  /* 브라우저 탭을 닫거나 다른 주소로 가려 할 때 */
  useEffect(() => {
    if (!running) return undefined;
    const ask = (e) => { e.preventDefault(); };
    window.addEventListener('beforeunload', ask);
    return () => window.removeEventListener('beforeunload', ask);
  }, [running]);

  /* 누른 "다시 시도"는 보내기 시작하면 사라진다. 갈 곳을 잃은 포커스만 아래 단추로 옮긴다 */
  useLayoutEffect(() => {
    if (running && focusLost(document.activeElement, document.body)) submitRef.current?.focus();
  }, [running]);

  /* 캘린더가 없어지면 올리기와 "다시 시도"가 사라진다. 갈 곳을 잃은 포커스만 닫기로 옮긴다 */
  useLayoutEffect(() => {
    if (lost && !running && focusLost(document.activeElement, document.body)) closeRef.current?.focus();
  }, [lost, running]);

  const send = useCallback(async (targets) => {
    if (runningRef.current || targets.length === 0) return;
    runningRef.current = true;
    let uploaded = 0;
    for (const [i, { id, file, day }] of targets.entries()) {
      if (stopped.current || lostRef.current) break;
      setProgress({ at: i + 1, total: targets.length });
      commit(patchRow(latest.current, id, { status: 'sending', message: '' }));
      const result = await sendPhoto(() => {
        const body = new FormData();
        body.append('file', file);
        return api(`/calendars/${calendar.id}/days/${day}/photos`, { method: 'POST', body });
      }, { wait, isStopped: () => stopped.current || lostRef.current, messageOf: errorMessage });
      commit(patchRow(latest.current, id, result));
      if (result.status === 'done') uploaded += 1;
    }
    runningRef.current = false;
    setProgress(null);
    setAsking(false);
    if (uploaded > 0) onUploaded();
    if (stopped.current || !latest.current.some(canSend)) onClose(uploadNotice(latest.current));
  }, [api, calendar.id, commit, onClose, onUploaded]);

  const sendRef = useRef(send);
  sendRef.current = send;
  const changeDay = useCallback((id, day) => { setAllDay(null); commit(setDay(latest.current, id, day)); }, [commit]);
  const retry = useCallback((id) => sendRef.current(latest.current.filter((r) => r.id === id)), []);
  const changeAll = (date) => {
    if (!date) return;
    setAllDay(dayKeyOf(date));
    commit(setAllDays(latest.current, dayKeyOf(date)));
  };

  const requestClose = () => { if (running) setAsking(true); else onClose(uploadNotice(rows)); };
  /* 묻는 창이 떠 있을 때의 뒤로 가기는 그 창만 닫는다(계속 올리기) */
  useBackClose(() => {
    if (!running) { requestClose(); return true; }
    if (!stopping) setAsking(!asking);
    return false;
  });
  const stop = () => { stopped.current = true; setStopping(true); setAsking(false); };

  const done = countOf(rows, 'done');
  const failed = countOf(rows, 'failed');
  const sendable = rows.filter(canSend).length;
  const submitText = running ? '올리는 중…' : failed > 0 ? `남은 ${sendable}장 다시 시도` : '올리기';
  let progressText = '';
  if (stopping) progressText = '보내던 한 장을 마치고 닫을게요…';
  else if (running) progressText = `올리는 중 ${progress.at}/${progress.total}`;
  else if (failed > 0 && !lost) progressText = resultText(rows);

  return (
    <>
      {createPortal(
        <PlanModal title={`사진 ${rows.length}장 올리기`} onClose={requestClose}>
          <p className="album-upload-target">{calendar.calendarName} 캘린더에 올려요.</p>
          {rows.length > 1 && (
            <div className="album-upload-all">
              <span className="form-label" id={allLabelId}>모두 같은 날짜로</span>
              <DatePicker mode="date" aria-labelledby={allLabelId} selected={allDate} disabled={running || lost || sendable === 0} onChange={changeAll} />
            </div>
          )}
          <ul className="album-upload-list">
            {rows.map((row) => <UploadRow key={row.id} row={row} running={running} lost={lost} onDay={changeDay} onRetry={retry} />)}
          </ul>
          <p className="album-upload-progress" role="status">{progressText}</p>
          {lost && !running && <AlbumWarning className="album-upload-warning">{lostNotice(done > 0 ? '남은 사진은 올리지 않았어요' : '사진을 올리지 않았어요').text}</AlbumWarning>}
          <div className="myworld-dialog-actions">
            <button type="button" className="btn-secondary" ref={closeRef} aria-disabled={stopping} onClick={() => { if (!stopping) requestClose(); }}>{running ? '그만두기' : done > 0 || lost ? '닫기' : '취소'}</button>
            {(running || !lost) && <button type="button" className="btn-primary" ref={submitRef} aria-disabled={running || sendable === 0} aria-busy={running} onClick={() => send(sendOrder(rows))}>{submitText}</button>}
          </div>
        </PlanModal>,
        document.querySelector('.app-layout'),
      )}
      {asking && (
        <Dialog
          title="올리기를 그만둘까요?" describedBy="album-upload-stop-body" onClose={() => setAsking(false)}
          actions={(
            <>
              <button type="button" className="btn-secondary" onClick={() => setAsking(false)}>계속 올리기</button>
              <button type="button" className="btn-danger" onClick={stop}>그만 올리기</button>
            </>
          )}
        >
          <p id="album-upload-stop-body" className="album-delete-body">이미 올라간 사진은 남아요. 지금 보내는 한 장까지 올리고 나머지는 올리지 않아요.</p>
        </Dialog>
      )}
    </>
  );
}
