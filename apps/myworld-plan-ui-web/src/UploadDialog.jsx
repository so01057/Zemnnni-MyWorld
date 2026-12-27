/**
 * @작성자 : zemnnni
 * @파일명 : UploadDialog
 * @작성일 : 2026-12-26
 * @설명 : 앨범의 올리기 창(사진, 기프티콘) 모양. 줄 목록, 진행 안내, 단추, 올리는 중에 닫을지 묻는 창을 그린다. 보내기는 useUploadRun이 맡는다.
 *        앱의 포인트 색을 물려받도록 .app-layout 안에 그린다.
 *
 * Props:
 *   run           useUploadRun의 결과
 *   noun          올리는 것의 이름('사진', '기프티콘')
 *   calendarName  올릴 캘린더 이름
 *   head          목록 위에 둘 것(모두 같은 날짜로)
 *   onSubmit      올리기를 눌렀을 때. 없으면 run.submit
 *   children      줄(li)들
 */
import { useEffect, useState } from 'react';
import { createPortal } from 'react-dom';
import { Dialog } from '@myworld/ui-common';
import { lostNotice } from './album.js';
import { cancelledText, canSend, countOf, PREPARING_TEXT, resultText, sendLabel, UNREAD_MESSAGE } from './albumUpload.js';
import AlbumWarning from './AlbumWarning.jsx';
import PlanModal from './PlanModal.jsx';

export function UploadPreview({ file, className = '' }) {
  const [url, setUrl] = useState(null);
  useEffect(() => {
    const created = URL.createObjectURL(file);
    setUrl(created);
    return () => URL.revokeObjectURL(created);
  }, [file]);
  /* 그릴 수 없는 파일은 빈 자리로 둔다 */
  return url ? <img className={`album-upload-preview ${className}`} src={url} alt="" loading="lazy" decoding="async" onError={() => setUrl(null)} /> : <span className={`album-upload-preview ${className}`} />;
}

/* 줄마다 같은 상태 글과 "다시 시도". 까닭 없이 실패한 줄은 앞 장 때문에 보내지 않은 것이다 */
export function UploadState({ row, name, running, lost, onRetry }) {
  return (
    <>
      {row.status === 'sending' && <p className="album-upload-state">올리는 중…</p>}
      {row.status === 'done' && <p className="album-upload-state">올렸어요</p>}
      {row.status === 'skipped' && <p className="album-upload-state">올리지 않았어요</p>}
      {row.status === 'failed' && !row.message && <p className="album-upload-state">올리지 못함</p>}
      {row.message && <AlbumWarning className="album-upload-warning">{row.message}</AlbumWarning>}
      {row.status === 'failed' && !lost && <button type="button" className="btn-secondary" aria-label={`${name} 다시 시도`} aria-disabled={running} onClick={() => onRetry(row.id)}>다시 시도</button>}
    </>
  );
}

/* 올린 뒤 목록을 다시 읽지 못했다는 안내. 앨범의 올리기 창과 그날 사진 창이 함께 쓴다 */
export function UnreadNotice({ reading, onReload }) {
  return (
    <div className="upload-unread">
      {reading ? <p className="album-upload-state" role="status">목록을 불러오는 중…</p> : <AlbumWarning className="album-upload-warning">{UNREAD_MESSAGE}</AlbumWarning>}
      <button type="button" className="btn-secondary" aria-disabled={reading} onClick={onReload}>다시 불러오기</button>
    </div>
  );
}

/* 결과 안내가 포커스를 가졌을 때의 Tab은 창의 처음이 아니라 바로 다음 단추로 간다 */
export const tabFromResult = (e) => { if (e.key === 'Tab' && e.target === e.currentTarget) e.stopPropagation(); };

/* 올리는 중에 그만둘지 묻는 창. 앨범의 올리기 창과 그날 사진 창이 함께 쓴다 */
export function UploadStopDialog({ noun, onKeepGoing, onStop }) {
  return (
    <Dialog
      title="올리기를 그만둘까요?" describedBy="album-upload-stop-body" onClose={onKeepGoing}
      actions={(
        <>
          <button type="button" className="btn-secondary" onClick={onKeepGoing}>계속 올리기</button>
          <button type="button" className="btn-danger" onClick={onStop}>그만 올리기</button>
        </>
      )}
    >
      <p id="album-upload-stop-body" className="album-delete-body">이미 올라간 {noun}은 남아요. 지금 보내는 한 장까지 올리고 나머지는 올리지 않아요.</p>
    </Dialog>
  );
}

export default function UploadDialog({ run, noun, calendarName, head, onSubmit, children }) {
  const { rows, lost, running, locked, progress, cancelled, stopping } = run;
  const done = countOf(rows, 'done');
  const failed = countOf(rows, 'failed');
  const sendable = rows.filter(canSend).length;
  /* 그만두었거나 알 수 없게 끝난 뒤에는 올라갔을 수 있어 "취소"라 하지 않는다 */
  const uncertain = rows.some((r) => r.status === 'skipped' || (r.status === 'failed' && r.unknown));
  const preparing = running && progress.preparing;
  const submitText = preparing ? '준비 중…' : running ? '올리는 중…' : sendLabel(rows, cancelled);
  let progressText = '';
  if (stopping) progressText = '보내던 한 장을 마치고 그만둘게요…';
  else if (preparing) progressText = PREPARING_TEXT;
  else if (running) progressText = `올리는 중 ${progress.at}/${progress.total}`;
  else if (cancelled && !lost) progressText = cancelledText(rows, noun);
  else if (failed > 0 && !lost) progressText = resultText(rows);

  return (
    <>
      {createPortal(
        <PlanModal title={`${noun} ${rows.length}장 올리기`} onClose={run.requestClose} onBack={run.onBack}>
          <p className="album-upload-target">{calendarName} 캘린더에 올려요.</p>
          {head}
          <ul className="album-upload-list">{children}</ul>
          <div className="album-upload-result" ref={run.resultRef} tabIndex={-1} onKeyDown={tabFromResult}>
            <p className="album-upload-progress" role="status">{progressText}</p>
            {run.warning && !lost && <AlbumWarning className="album-upload-warning">{run.warning}</AlbumWarning>}
            {lost && !running && <AlbumWarning className="album-upload-warning">{lostNotice(calendarName, done > 0 ? `남은 ${noun}은 올리지 않았어요` : `${noun}을 올리지 않았어요`).text}</AlbumWarning>}
            {!running && !lost && rows.some((r) => r.unread) && <UnreadNotice reading={run.rereading} onReload={run.reload} />}
          </div>
          {/* "그만두기"는 왼쪽 칸에만, 나머지 단추는 오른쪽 칸에만 온다. 이어 누른 것이 결과가 나온 뒤의 단추에 닿지 않게 한다 */}
          <div className="myworld-dialog-actions upload-actions">
            {running && <button key="stop" type="button" className="btn-secondary upload-stop" aria-disabled={stopping} onClick={() => { if (!stopping) run.requestClose(); }}>그만두기</button>}
            <div className="upload-actions-end">
              {!running && <button key="close" type="button" className="btn-secondary" ref={run.closeRef} onClick={run.requestClose}>{done > 0 || uncertain || cancelled || lost ? '닫기' : '취소'}</button>}
              {(running || !lost) && <button key="submit" type="button" className="btn-primary" ref={run.submitRef} aria-disabled={locked || sendable === 0} aria-busy={running} onClick={onSubmit ?? run.submit}>{submitText}</button>}
            </div>
          </div>
        </PlanModal>,
        document.querySelector('.app-layout'),
      )}
      {run.asking && <UploadStopDialog noun={noun} onKeepGoing={run.keepGoing} onStop={run.stop} />}
    </>
  );
}
