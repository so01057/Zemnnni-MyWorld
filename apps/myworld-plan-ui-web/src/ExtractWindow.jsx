/**
 * @작성자 : zemnnni
 * @파일명 : ExtractWindow
 * @작성일 : 2026-12-30
 * @설명 : 사진·음성·글로 일정을 추가하는 창. 자료를 골라 보내고, 뽑은 일정을 카드로 확인한다. 상태와 서버 호출은 useExtractions(App)에 있어
 *        창을 닫아도 이어진다. 열면 남은 것이 있을 때는 목록부터, 없으면 고르기부터 보인다.
 *
 * Props:
 *   extractions     useExtractions의 결과
 *   calendars       내 캘린더 목록
 *   visibleIds      달력에 보이는 캘린더. 마지막에 쓴 캘린더를 모를 때 기본을 고른다
 *   editing         후보를 고치는 창이 위에 떠 있는지
 *   onEdit(뽑기 id, 후보, 캘린더 id)
 *   onShowEvent(일정 id)  달력에서 보기. 못 하면 던진다
 *   onAddManually()       새 일정 창으로
 *   onClose()
 */
import { useEffect, useRef, useState } from 'react';
import { Dialog, ProgressBar, getSafeLocalStorage } from '@myworld/ui-common';
import { initialCalendarId, readLastCalendar } from './album.js';
import AlbumWarning from './AlbumWarning.jsx';
import { checkPhotoFile, formatLogTime } from './dayPhotos.js';
import DiscardDraftDialog from './DiscardDraftDialog.jsx';
import { focusLost } from './eventFocus.js';
import ExtractCard from './ExtractCard.jsx';
import ExtractResult from './ExtractResult.jsx';
import { ExtractRecord, ExtractStart } from './ExtractStart.jsx';
import { actionErrorText, checkAudioFile, endsRetry, isOff, KIND_LABEL, MAX_TEXT, rowText, sureItems, textLength } from './extraction.js';
import PlanModal from './PlanModal.jsx';
import { isUnsure } from './unsure.js';
import { newUploadKey } from './uploadKey.js';
import { useBackClose } from './useBackClose.js';
import { useHeldEscape } from './useHeldEscape.js';
import { useRecorder } from './useRecorder.js';

/* 보내기 전에 고른 사진을 보거나 음성을 들어 본다 */
function MaterialPreview({ kind, file }) {
  const [url, setUrl] = useState(null);
  useEffect(() => {
    const made = URL.createObjectURL(file);
    setUrl(made);
    return () => URL.revokeObjectURL(made);
  }, [file]);
  if (!url) return null;
  return kind === 'image'
    ? <img className="extract-photo" src={url} alt="고른 사진" />
    : <audio className="extract-audio" controls src={url} aria-label="보낼 음성" />;
}

const DISCARD = {
  recording: ['녹음한 것을 버릴까요?', '보내지 않은 녹음은 사라져요.'],
  image: ['고른 사진을 버릴까요?', '아직 보내지 않았어요. 기기에 있는 사진은 그대로예요.'],
  audio: ['고른 음성을 버릴까요?', '아직 보내지 않았어요. 기기에 있는 파일은 그대로예요.'],
};
function DiscardMaterialDialog({ what, onKeep, onDiscard }) {
  const [title, body] = DISCARD[what];
  useBackClose(onKeep);
  return (
    <Dialog
      title={title} describedBy="discard-material-body" onClose={onKeep}
      actions={(
        <>
          <button type="button" className="btn-secondary" onClick={onKeep}>계속하기</button>
          <button type="button" className="btn-danger" onClick={onDiscard}>버리기</button>
        </>
      )}
    >
      <p id="discard-material-body" className="album-delete-body">{body}</p>
    </Dialog>
  );
}

export default function ExtractWindow({ extractions, calendars, visibleIds, editing, onEdit, onShowEvent, onAddManually, onClose }) {
  const { access, list, listFailed, rows, notes } = extractions;
  /* 닫아 둔 사이 다시 보낼 수 없게 거절된 글. 까닭과 함께 입력 칸에 돌려놓는다 */
  const [refused] = useState(() => {
    const last = extractions.sending;
    return last?.status === 'failed' && !last.again && last.material.kind === 'text' ? last : null;
  });
  const sending = extractions.sending === refused ? null : extractions.sending;
  /* 'home'은 남은 것이 있으면 목록, 없으면 고르기다 */
  const [view, setView] = useState({ name: refused ? 'text' : 'home' }); /* 'home' | 'start' | 'ready' | 'record' | 'text' | 'result'(id) */
  const [material, setMaterial] = useState(null); /* 고른 파일 { kind, file, uploadKey } */
  const [text, setText] = useState(refused?.material.text ?? '');
  const [warning, setWarning] = useState(refused?.message ?? '');
  const [picks, setPicks] = useState({}); /* 캘린더가 빈 후보마다 고른 캘린더 */
  const [busy, setBusy] = useState(''); /* 처리 중인 후보의 id나 'all', 'extraction' */
  const [ended, setEnded] = useState([]); /* 다시 시도가 거절된 뽑기 */
  const [asking, setAsking] = useState(null); /* 버릴지 묻는 창 { what: 'text' | DISCARD의 이름, next } */
  /* 이 창에서 저장하는 동안 기본 캘린더가 바뀌지 않게 연 때의 값을 쓴다 */
  const [remembered] = useState(() => readLastCalendar(getSafeLocalStorage()));
  const recorder = useRecorder();
  const bodyRef = useRef(null);
  const touched = useRef(null); /* 마지막으로 누른 카드 */
  useHeldEscape();

  const { open, leave, dropSending } = extractions;
  useEffect(() => {
    open();
    if (refused) dropSending();
    return leave;
  }, [open, leave, dropSending, refused]);

  const extraction = view.name === 'result' ? list?.find((x) => x.id === view.id) : undefined;
  const nameNow = () => {
    if (sending) return 'sending';
    /* 녹음할 수 없거나, 막혔다가 풀려 다시 시작할 수 있다 */
    if (view.name === 'record' && ['blocked', 'idle'].includes(recorder.status)) return 'start';
    if (view.name !== 'home' && (view.name !== 'result' || extraction)) return view.name;
    if (!list && !listFailed) return 'loading';
    return rows.length > 0 ? 'list' : 'start';
  };
  const name = nameNow();

  /* 누른 단추가 사라져 포커스가 갈 곳을 잃으면 그 카드나 바뀐 화면의 처음으로 옮긴다 */
  const statuses = extraction?.items.map((item) => item.status).join();
  useEffect(() => {
    const active = document.activeElement;
    if (editing || busy || !(focusLost(active, document.body) || active.getAttribute?.('role') === 'dialog')) return;
    const card = touched.current && bodyRef.current?.querySelector(`[data-item="${touched.current}"]`);
    (card || bodyRef.current)?.focus();
  }, [name, extraction?.id, extraction?.status, statuses, recorder.status, editing, busy]);

  const go = (next) => { setWarning(''); setView(next); };
  const goStart = () => go({ name: 'start' });
  const discardThen = (what, next) => { setAsking({ what, next }); return false; };
  const isRecorded = recorder.status === 'recording' || recorder.status === 'done';
  const requestClose = () => {
    if (!sending && isRecorded) return discardThen('recording', onClose);
    if (name === 'ready') return discardThen(material.kind, onClose);
    if (!sending && text.trim()) return discardThen('text', onClose);
    return onClose();
  };
  const leaveRecording = () => {
    const back = () => { recorder.reset(); goStart(); };
    return isRecorded ? discardThen('recording', back) : back();
  };

  const send = async (next) => {
    setWarning('');
    const id = await extractions.send(next);
    if (!id) return;
    setText('');
    setMaterial(null);
    recorder.reset();
    setView({ name: 'result', id });
  };
  /* 보내지 못한 것을 두고 돌아간다. 적은 글은 고칠 수 있게 남긴다 */
  const leaveSending = () => {
    dropSending();
    if (sending.material.kind === 'text') {
      setText(sending.material.text);
      go({ name: 'text' });
      return;
    }
    recorder.reset();
    setMaterial(null);
    go({ name: view.name === 'home' ? 'home' : 'start' });
  };
  const pickFile = (kind, file) => {
    const wrong = kind === 'image' ? checkPhotoFile(file) : checkAudioFile(file);
    setWarning(wrong ?? '');
    if (wrong) return;
    setMaterial({ kind, file, uploadKey: newUploadKey() });
    setView({ name: 'ready' });
  };
  const sendText = () => {
    const length = textLength(text);
    if (length === 0) return setWarning('글을 붙여 넣어 주세요.');
    if (length > MAX_TEXT) return setWarning(`글은 ${MAX_TEXT.toLocaleString()}자까지 보낼 수 있어요.`);
    return send({ kind: 'text', text, uploadKey: newUploadKey() });
  };

  const isMine = (id) => calendars.some((c) => c.id === id);
  /* 캘린더 목록을 받지 못했으면 후보의 값을 믿는다 */
  const needsPick = (item) => !item.calendarId || (calendars.length > 0 && !isMine(item.calendarId));
  const calendarOf = (item) => {
    if (!needsPick(item)) return item.calendarId;
    return isMine(picks[item.id]) ? picks[item.id] : initialCalendarId(calendars, remembered, visibleIds);
  };

  /* 실패의 까닭은 useExtractions가 카드에 남긴다. 실패하면 그 오류를 돌려준다 */
  const saveOne = async (item) => {
    const calendarId = calendarOf(item);
    if (!calendarId) {
      extractions.note(item.id, '캘린더를 먼저 만들어 주세요.');
      return null;
    }
    return extractions.saveItem(extraction.id, item.id, needsPick(item) ? { calendarId } : {}).then(() => null, (e) => e);
  };
  const during = async (key, action) => {
    setWarning('');
    setBusy(key);
    try {
      await action();
    } finally {
      setBusy('');
    }
  };
  const onCard = (item, action) => {
    touched.current = item.id;
    return during(item.id, action);
  };
  /* 서버에 닿지 않으면 남은 카드는 보내지 않는다 */
  const saveAll = () => during('all', async () => {
    for (const item of sureItems(extraction)) {
      const error = await saveOne(item);
      if (error && (isUnsure(error) || isOff(error))) return;
    }
  });
  const onExtraction = (action) => during('extraction', async () => {
    try {
      await action();
    } catch (e) {
      if (isOff(e)) return;
      if (endsRetry(e)) setEnded((now) => [...now, extraction.id]);
      setWarning(actionErrorText(e));
    }
  });
  const show = (item) => onCard(item, () => onShowEvent(item.eventId).catch((e) => {
    extractions.note(item.id, e.status === 404 ? '이미 지운 일정이에요.' : '일정을 열지 못했어요. 잠시 뒤 다시 해 주세요.');
  }));

  const cards = extraction?.items.filter((item) => item.status !== 'DISCARDED') ?? [];
  const backToList = name !== 'list' && rows.some((x) => x.id !== extraction?.id);

  return (
    <>
      <PlanModal title="사진·음성으로 일정 추가" onClose={requestClose} busy={busy !== ''} wide>
        <div className="extract-body" ref={bodyRef} tabIndex={-1}>
          {name === 'loading' && <><p className="extract-status" role="status">남은 일정을 불러오는 중이에요</p><ProgressBar label="불러오는 중" placement="inline" /></>}

          {name === 'list' && (
            <>
              <p className="extract-status">아직 끝나지 않은 것</p>
              <ul className="extract-rows">
                {rows.map((x) => (
                  <li key={x.id}>
                    <button type="button" className="extract-row" onClick={() => go({ name: 'result', id: x.id })}>
                      <span className="extract-row-main">{rowText(x)}</span>
                      <span className="extract-hint">{KIND_LABEL[x.kind]} · {formatLogTime(x.createDt)}</span>
                    </button>
                  </li>
                ))}
              </ul>
              <div className="extract-actions"><button type="button" className="btn-primary" onClick={goStart}>새로 추가</button></div>
            </>
          )}

          {name === 'start' && (
            <>
              {listFailed && (
                <div className="extract-unread">
                  <AlbumWarning>남은 일정을 불러오지 못했어요.</AlbumWarning>
                  <button type="button" className="btn-secondary" onClick={extractions.refresh}>다시 불러오기</button>
                </div>
              )}
              <ExtractStart
                access={access} recorder={recorder} onFile={pickFile} onText={() => go({ name: 'text' })}
                onRecord={() => { go({ name: 'record' }); recorder.start(); }}
              />
            </>
          )}

          {name === 'record' && (
            <ExtractRecord recorder={recorder} onBack={leaveRecording} onSend={() => send({ kind: 'audio', file: recorder.file, uploadKey: newUploadKey() })}>
              {recorder.file && <MaterialPreview kind="audio" file={recorder.file} />}
            </ExtractRecord>
          )}

          {name === 'ready' && (
            <>
              <p className="extract-status">{material.kind === 'image' ? '이 사진에서 일정을 뽑을까요?' : '이 음성에서 일정을 뽑을까요?'}</p>
              <MaterialPreview kind={material.kind} file={material.file} />
              {material.kind === 'audio' && <p className="extract-hint">음성은 글로 바꾼 뒤 그 글만 Claude로 보내져요.</p>}
              <div className="extract-actions">
                <button type="button" className="btn-secondary" onClick={goStart}>다시 고르기</button>
                <button type="button" className="btn-primary" onClick={() => send(material)}>보내기</button>
              </div>
            </>
          )}

          {name === 'text' && (
            <>
              <label className="form-label" htmlFor="extract-text">일정이 적힌 글</label>
              <textarea id="extract-text" className="form-textarea extract-text" autoFocus value={text} aria-describedby="extract-text-count" onChange={(e) => setText(e.target.value)} />
              <p id="extract-text-count" className="extract-hint">{textLength(text).toLocaleString()} / {MAX_TEXT.toLocaleString()}자</p>
              <div className="extract-actions">
                <button type="button" className="btn-secondary" onClick={goStart}>뒤로</button>
                <button type="button" className="btn-primary" onClick={sendText}>보내기</button>
              </div>
            </>
          )}

          {name === 'sending' && (sending.status === 'sending' ? (
            <>
              <p className="extract-status" role="status">{KIND_LABEL[sending.material.kind]} 보내는 중이에요</p>
              <ProgressBar label="보내는 중" placement="inline" />
              <p className="extract-hint">창을 닫아도 계속 보내요.</p>
            </>
          ) : (
            <>
              <p className="extract-status">보내지 못했어요</p>
              <AlbumWarning>{sending.message}</AlbumWarning>
              <div className="extract-actions">
                <button type="button" className={sending.again ? 'btn-secondary' : 'btn-primary'} onClick={leaveSending}>돌아가기</button>
                {sending.again && <button type="button" className="btn-primary" onClick={() => send(sending.material)}>다시 보내기</button>}
              </div>
            </>
          ))}

          {name === 'result' && (
            <ExtractResult
              extraction={extraction} late={extractions.late === extraction.id} warning={warning} busy={busy !== ''} sureCount={sureItems(extraction).length}
              canRetry={extraction.status === 'FAILED' && extraction.retryYn === 'Y' && !ended.includes(extraction.id)}
              onCheckAgain={extractions.checkAgain} onNew={goStart} onAddManually={onAddManually} onSaveAll={saveAll}
              onRetry={() => onExtraction(() => extractions.retry(extraction.id))}
              onDiscard={() => onExtraction(() => extractions.discard(extraction.id))}
            >
              {cards.length > 0 && cards.map((item) => (
                <ExtractCard
                  key={item.id} item={item} calendars={calendars} calendarId={calendarOf(item)} needsPick={needsPick(item)} note={notes[item.id]}
                  busy={busy !== ''} saving={busy === item.id}
                  onPick={(id) => setPicks((now) => ({ ...now, [item.id]: id }))}
                  onSave={() => onCard(item, () => saveOne(item))}
                  onEdit={() => { touched.current = item.id; onEdit(extraction.id, item, calendarOf(item)); }}
                  onDiscard={() => onCard(item, () => extractions.discardItem(extraction.id, item.id).catch(() => {}))}
                  onShow={() => show(item)}
                />
              ))}
            </ExtractResult>
          )}

          {name !== 'result' && warning && <AlbumWarning>{warning}</AlbumWarning>}
          {backToList && ['start', 'result'].includes(name) && <button type="button" className="btn-ghost extract-back" aria-disabled={busy !== ''} onClick={busy ? undefined : () => go({ name: 'home' })}>남은 것 보기</button>}
          <p className="extract-privacy">사진·글과 내 캘린더 이름이 Claude(Anthropic)로 보내져요.</p>
        </div>
      </PlanModal>
      {asking?.what === 'text' && <DiscardDraftDialog onKeep={() => setAsking(null)} onDiscard={asking.next} />}
      {asking && asking.what !== 'text' && <DiscardMaterialDialog what={asking.what} onKeep={() => setAsking(null)} onDiscard={() => { setAsking(null); asking.next(); }} />}
    </>
  );
}
