/**
 * @작성자 : zemnnni
 * @파일명 : DayPhotoSheet
 * @작성일 : 2026-12-15
 * @설명 : 날짜 사진 시트 - 캘린더별 썸네일 격자, 원본 보기, 사진 올리기, 대표 바꾸기, 삭제, 변경 이력
 */
import React, { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { lostNotice } from './album.js';
import { cancelRows, canSend, hasFailure, patchRow, sendLabel, skipRows, stoppedWhileBusy, uploadBody, wait } from './albumUpload.js';
import AlbumWarning from './AlbumWarning.jsx';
import { useKnownCalendar } from './useKnownCalendar.js';
import {
  applyUploadedPhoto, gatewayImageUrl, mergePhotoLogs, PHOTO_ACCEPT, photoActionStatus, photoLabel, uploaderName,
} from './dayPhotos.js';
import { dayUploadText, failedRows, forCalendar, makeDayRows } from './dayUpload.js';
import { focusLost } from './eventFocus.js';
import { createUploadCheck } from './uploadCheck.js';
import { tabFromResult, UnreadNotice, UploadStopDialog } from './UploadDialog.jsx';
import { useBackClose } from './useBackClose.js';
import { useHeldEscape } from './useHeldEscape.js';
import { useKeepResultFocus } from './useKeepResultFocus.js';
import {
  AuthorizedImage, closeUnlessBusy, errorMessage, returnFocusTarget, trapTabIn, useBackdropPress, useModalEscape, useModalLayer,
} from '@myworld/ui-common';

const WEEKDAY_LABELS = ['일', '월', '화', '수', '목', '금', '토'];
const pad2 = (n) => String(n).padStart(2, '0');
const ACTION_DONE_MS = 3000; /* 대표로·삭제 완료 문구를 보여 주는 시간 */

/*
 * calendars: 보이는 캘린더를 /calendars 순서대로({ id, calendarName, color }).
 * 캘린더마다 그날 사진 목록과 상세(members)를 받는다. 사진 목록을 못 받은 캘린더는 건너뛴다.
 * myUserId: 답을 못 받은 사진이 저장됐는지 가릴 때 쓴다.
 * onChanged(calendarId): 올리기·대표 변경·삭제 뒤 부른다. 부모가 그 캘린더의 그날 대표를 다시 받는다.
 */
export function DayPhotoSheet({ date, calendars, api, accessToken, gatewayUrl, myUserId, onClose, onChanged }) {
  const [groups, setGroups] = useState(null); /* [{ calendar, photos, members }] - 사진이 0장인 캘린더도 담는다 */
  const [viewing, setViewing] = useState(null); /* { calendarId, photoId } */
  /* 올릴 캘린더. 열 때 첫 캘린더이고, 그 뒤에는 사용자가 고를 때만 바뀐다. 목록에서 없어지면(lost) 다시 고를 때까지 올리지 않는다 */
  const [targetId, setTargetId] = useState(calendars[0]?.id ?? '');
  const { calendar: target, lost } = useKnownCalendar(calendars, targetId);
  const lostRef = useRef(lost);
  lostRef.current = lost;
  const pickedId = lost ? '' : targetId;
  const [upload, setUpload] = useState(null); /* { rows, progress, cancelled } - 뜻은 dayUpload.js의 dayUploadText */
  /*
   * 처리 중에는 버튼과 select를 disabled 대신 aria-disabled로 막는다. disabled는 포커스를 BODY로 떨어뜨려
   * 화면 읽기 도구 사용자가 위치를 잃는다. 클릭과 select 변경은 busyRef로 무시한다
   */
  const [busy, setBusyState] = useState(false);
  const busyRef = useRef(false);
  const setBusy = (value) => { busyRef.current = value; setBusyState(value); };
  const [asking, setAsking] = useState(false); /* 올리는 중에 닫거나 그만두려 할 때 묻는 창 */
  const askingRef = useRef(asking);
  askingRef.current = asking;
  const [stopping, setStopping] = useState(false);
  const stopped = useRef(false);
  const runRef = useRef(null); /* 지금 보내기나 다시 읽기의 { controller, rows, sending }. sending은 나간 한 장의 결과를 기다리는 동안 참이다 */
  const [rereading, setRereading] = useState(false);
  const checkRef = useRef(null); /* 고른 파일 묶음마다 새로 만들고 다시 시도까지 쓴다(uploadCheck.js) */
  const uploading = Boolean(upload?.progress);
  const [actionError, setActionError] = useState('');
  const [action, setAction] = useState(null); /* 대표로·삭제 진행 안내: { kind: 'cover' | 'delete', phase } */
  const actionTimer = useRef(null);
  const [history, setHistory] = useState({ logs: null, failed: false });
  const boxRef = useRef(null);
  const overlayRef = useRef(null);
  /* 시트가 떠 있는 동안 뒤 달력은 inert로 막아 스크린 리더·Tab이 닿지 않게 한다 */
  useModalLayer(overlayRef);
  const closeRef = useRef(null);
  const backRef = useRef(null);
  const fileRef = useRef(null);
  const uploadButtonRef = useRef(null);
  const statusRef = useRef(null);
  useKeepResultFocus(statusRef);
  const thumbRefs = useRef(new Map());
  const lastViewedId = useRef(null);
  const historyOpen = useRef(false);
  const dayKey = `${date.getFullYear()}-${pad2(date.getMonth() + 1)}-${pad2(date.getDate())}`;
  const calendarIdsKey = calendars.map((c) => c.id).join(',');
  const dayPath = (calendarId) => `/calendars/${calendarId}/days/${dayKey}`;

  useEffect(() => {
    let active = true;
    /* 캘린더 목록이 다시 읽혀 새로 받는 동안 보던 사진과 올리기 줄을 그대로 둔다 */
    Promise.all(calendars.map(async (cal) => {
      const photos = await api(`/calendars/${cal.id}/days/${dayKey}/photos`).catch(() => null);
      if (!photos) return null;
      const detail = await api(`/calendars/${cal.id}`).catch(() => null);
      return { calendar: cal, photos, members: detail?.members ?? [] };
    })).then((list) => { if (active) setGroups(list.filter(Boolean)); });
    return () => { active = false; };
    /* calendars 배열은 렌더마다 새로 만들어지므로 id 목록으로 비교한다 */
  }, [api, dayKey, calendarIdsKey]);

  /* Escape: 원본 보기면 목록으로, 목록이면 시트를 닫는다. 맨 위 창일 때만(capture 단계, 한글 조합 중이면 무시) */
  /* 올리기·대표 바꾸기·지우기 중(busy)에는 Escape·바탕 누름·✕로 닫지 않는다 */
  /* 올리는 중에 닫으려 하면 그만둘지 묻고, 그만두면 보내던 한 장을 마친 뒤 닫는다(앨범의 올리기 창과 같다) */
  /* 나가는 사진이 없으면 묻지 않고 바로 그만둔다. 고른 파일은 남겨 "고른 2장 올리기"로 다시 올린다 */
  const cancel = () => {
    const { controller, rows } = runRef.current;
    controller.abort();
    showResult.current = true;
    setViewing(null);
    setAsking(false);
    setUpload({ rows: cancelRows(rows), progress: null, cancelled: true });
    setBusy(false);
  };
  const askStop = () => {
    if (stopping) return;
    if (runRef.current.sending) setAsking(true); else cancel();
  };
  /* 목록을 다시 읽는 동안에는 닫을 수 있다 */
  const close = uploading ? askStop : closeUnlessBusy(onClose, busy && !rereading);
  useModalEscape(overlayRef, () => (viewing ? () => setViewing(null) : close));
  useHeldEscape();
  const backdrop = useBackdropPress(overlayRef, close);

  /* 뒤로 가기는 이 창의 "닫기"다. 올리는 중이면 그만두기, 원본 보기면 목록으로 */
  useBackClose(() => {
    if (asking) setAsking(false);
    else if (uploading) askStop();
    else if (viewing) setViewing(null);
    else if (close) { close(); return true; }
    return false;
  });
  /* 묻는 사이 보내던 장이 끝났으면 기다릴 것이 없다 */
  const stop = () => {
    if (!runRef.current.sending) { cancel(); return; }
    stopped.current = true;
    setStopping(true);
    setAsking(false);
  };

  /* 브라우저 탭을 닫거나 다른 주소로 가려 할 때 */
  useEffect(() => {
    if (!uploading) return undefined;
    const ask = (e) => { e.preventDefault(); };
    window.addEventListener('beforeunload', ask);
    return () => window.removeEventListener('beforeunload', ask);
  }, [uploading]);

  useEffect(() => {
    stopped.current = false;
    return () => { stopped.current = true; runRef.current?.controller.abort(); };
  }, []);

  useEffect(() => () => clearTimeout(actionTimer.current), []);

  /*
   * 결과가 나오면 포커스를 단추가 아니라 결과 안내로 옮긴다. 이어 누른 Enter가 창을 닫거나 다시 올리지 않게 한다.
   * 묻는 창이 닫히며 포커스를 돌려준 뒤에 옮긴다. 올리는 동안 사진이나 이력을 보고 있었으면 그대로 두되, 그만두었으면(showResult) 옮긴다
   */
  const showResult = useRef(false);
  const wasUploading = useRef(false);
  useEffect(() => {
    if (wasUploading.current && !uploading) {
      const looking = !showResult.current && document.activeElement?.closest('.day-photo-group, .day-photo-history, .day-photo-viewer');
      if (!looking) statusRef.current?.focus();
      showResult.current = false;
    }
    wasUploading.current = uploading;
  }, [uploading]);
  /* "다시 불러오기"는 실패하면 남는다. 사라졌을 때만 옮긴다 */
  const wasRereading = useRef(false);
  useEffect(() => {
    if (wasRereading.current && !rereading && focusLost(document.activeElement, document.body)) statusRef.current?.focus();
    wasRereading.current = rereading;
  }, [rereading]);

  /* 대표로·삭제 진행 안내를 바꾼다. 완료 문구는 잠시 보인 뒤 지운다 */
  const showAction = (kind, phase) => {
    clearTimeout(actionTimer.current);
    setAction({ kind, phase });
    if (phase === 'done') actionTimer.current = setTimeout(() => setAction(null), ACTION_DONE_MS);
  };

  /* 열 때 시트 안(닫기)으로 포커스를 옮기고, 닫히면 시트를 연 버튼으로 돌려준다 */
  useEffect(() => {
    const opener = document.activeElement;
    closeRef.current?.focus();
    return () => {
      const target = returnFocusTarget([opener]);
      if (target instanceof HTMLElement) target.focus();
    };
  }, []);

  /* 원본 보기로 바뀌면 ← 목록으로, 목록으로 돌아오면 보던 썸네일로(지워졌으면 닫기로) */
  useLayoutEffect(() => {
    if (viewing) {
      backRef.current?.focus();
    } else if (lastViewedId.current) {
      (thumbRefs.current.get(lastViewedId.current) ?? closeRef.current)?.focus();
      lastViewedId.current = null;
    }
  }, [viewing]);

  const photoEdits = useRef(0); /* 목록을 다시 받는 사이 여기서 바꿨는지 */
  const setPhotosOf = (calendarId, update) => {
    photoEdits.current += 1;
    setGroups((prev) => (prev ?? []).map((g) => (g.calendar.id === calendarId ? { ...g, photos: update(g.photos) } : g)));
  };

  const loadHistory = async () => {
    setHistory({ logs: null, failed: false });
    const entries = await Promise.all((groups ?? []).map(async (g) => {
      const logs = await api(`${dayPath(g.calendar.id)}/photo-logs`).catch(() => null);
      return logs ? { calendar: g.calendar, logs, members: g.members } : null;
    }));
    const ok = entries.filter(Boolean);
    setHistory({ logs: mergePhotoLogs(ok), failed: ok.length === 0 && entries.length > 0 });
  };

  /* 바뀐 뒤: 부모의 월 칸 대표를 다시 받고, 펼친 이력도 다시 받는다 */
  const afterChange = (calendarId) => {
    onChanged?.(calendarId);
    if (historyOpen.current) loadHistory();
  };

  /* targets를 한 장씩 차례로 올린다. 검사에 걸린 장은 보내지 않고 문구만 남긴다. all은 화면에 둘 줄 전부다 */
  const sendRows = async (targets, all) => {
    const calendarId = pickedId;
    let rows = all;
    setActionError('');
    clearTimeout(actionTimer.current);
    setAction(null);
    setBusy(true);
    const run = { controller: new AbortController(), rows: all, sending: false };
    runRef.current = run;
    let sent = false;
    let uploaded = 0;
    let unsure = false;
    const path = `${dayPath(calendarId)}/photos`;
    for (const [i, row] of targets.entries()) {
      if (stopped.current) break;
      if (row.status === 'invalid') continue;
      const at = { at: i + 1, total: targets.length };
      setUpload({ rows, progress: { ...at, preparing: !sent } });
      const { saved, list, unsure: maybeSaved, timedOut, ...result } = lostRef.current ? { status: 'ready' } : await checkRef.current.send(row, {
        listKey: path,
        list: (signal) => api(path, { signal }),
        post: (signal) => api(path, { method: 'POST', body: uploadBody(row), signal }),
        wait, isStopped: () => lostRef.current || stopped.current, messageOf: errorMessage,
        signal: run.controller.signal,
        onSend: () => {
          sent = true;
          run.sending = true;
          rows = patchRow(rows, row.id, { status: 'sending', message: '', unknown: false, unread: null });
          setUpload({ rows, progress: at });
        },
      });
      /* 보내기 전에 그만두었다. 화면은 cancel이 이미 바꿨고, 그사이 새 보내기가 시작됐을 수 있다 */
      if (run.controller.signal.aborted) return;
      run.sending = false;
      /* 캘린더가 없어져 올리지 않은 장은 까닭을 남긴다. 사람이 그만두어 보내지 않은 장은 'ready'로 둔다 */
      if (result.status === 'ready' && lostRef.current) rows = patchRow(rows, row.id, { status: 'failed', message: lostNotice(target.calendarName, '올리지 않았어요').text });
      else rows = patchRow(rows, row.id, stoppedWhileBusy(result));
      if (maybeSaved) unsure = true;
      if (saved) setPhotosOf(calendarId, (photos) => applyUploadedPhoto(photos, saved));
      /* 답을 못 받아 다시 읽은 목록. 보낸 캘린더의 자리에만 넣는다 */
      if (list) {
        setPhotosOf(calendarId, () => list);
        rows = checkRef.current.settle(rows, path, list);
      }
      if (result.status === 'done') uploaded += 1;
      run.rows = rows;
    }
    if (uploaded > 0 || unsure) afterChange(calendarId);
    if (stopped.current) {
      rows = skipRows(rows);
      if (!hasFailure(rows)) {
        onClose();
        return;
      }
    }
    /* 그만두려던 사람에게는 결과를 보인다. 결과와 "다시 시도"는 목록 화면에 있다 */
    if (stopped.current || askingRef.current) {
      showResult.current = true;
      setViewing(null);
    }
    stopped.current = false;
    setStopping(false);
    setAsking(false);
    setUpload({ rows, progress: null });
    setBusy(false);
  };

  const uploadFiles = (fileList) => {
    const rows = makeDayRows([...(fileList ?? [])], pickedId);
    if (rows.length === 0 || !pickedId || busyRef.current) return;
    checkRef.current = createUploadCheck({ userId: myUserId });
    sendRows(rows, rows);
  };

  const retryUpload = (row) => {
    if (busyRef.current || !pickedId) return;
    /* 누른 단추는 보내기 시작하면 사라진다 */
    uploadButtonRef.current?.focus();
    const again = forCalendar(row, pickedId);
    sendRows([again], upload.rows.map((r) => (r.id === row.id ? again : r)));
  };

  /* 그만두어 보내지 않은 파일들을 올린다. 그사이 캘린더를 바꿨으면 새 캘린더로 */
  const uploadAgain = () => {
    if (busyRef.current || !pickedId) return;
    uploadButtonRef.current?.focus();
    const rows = upload.rows.map((r) => (canSend(r) ? forCalendar(r, pickedId) : r));
    sendRows(rows.filter(canSend), rows);
  };

  /* 올린 뒤 읽지 못한 목록을 다시 읽어 목록과 올린 수를 맞춘다. 올린 뒤 캘린더를 바꿨어도 올린 캘린더의 것을 읽는다 */
  const reload = async () => {
    if (busyRef.current) return;
    setBusy(true);
    setRereading(true);
    const controller = new AbortController();
    runRef.current = { controller };
    const { rows, lists } = await checkRef.current.reread(upload.rows, (path, signal) => api(path, { signal }), controller.signal);
    if (controller.signal.aborted) return;
    setRereading(false);
    setBusy(false);
    if (lists.size === 0) return;
    setUpload({ rows, progress: null });
    for (const { id } of calendars) {
      const photos = lists.get(`${dayPath(id)}/photos`);
      if (!photos) continue;
      setPhotosOf(id, () => photos);
      afterChange(id);
    }
  };
  const unread = !uploading && upload?.rows.some((r) => r.unread && calendars.some((c) => c.id === r.calendarId));

  const makeCover = async (calendarId, photoId) => {
    if (busyRef.current) return;
    setActionError('');
    setUpload(null);
    showAction('cover', 'running');
    setBusy(true);
    try {
      const photos = await api(`${dayPath(calendarId)}/cover`, { method: 'PUT', body: { photoId } });
      setPhotosOf(calendarId, () => photos ?? []);
      /* 누른 "대표로" 버튼이 사라지므로 포커스를 같은 사진의 썸네일(원본 보기에서는 뒤로)로 옮긴다 */
      (viewing ? backRef.current : thumbRefs.current.get(photoId))?.focus();
      showAction('cover', 'done');
      afterChange(calendarId);
    } catch (e) {
      showAction('cover', 'failed');
      setActionError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  const deletePhoto = async (calendarId, photoId) => {
    if (busyRef.current) return;
    if (!window.confirm('이 사진을 지울까요? 캘린더 멤버 모두에게서 사라져요.')) return;
    setActionError('');
    setUpload(null);
    showAction('delete', 'running');
    setBusy(true);
    try {
      await api(`/calendars/${calendarId}/photos/${photoId}`, { method: 'DELETE' });
      /* 대표를 지우면 서버가 다음으로 오래된 사진을 대표로 올리므로 목록을 다시 받는다 */
      const photos = await api(`${dayPath(calendarId)}/photos`).catch(() => null);
      setPhotosOf(calendarId, (prev) => photos ?? prev.filter((p) => p.id !== photoId));
      /* 원본 보기에서 지웠으면 목록으로 돌아가며 썸네일 대신 닫기로 포커스가 간다(useLayoutEffect) */
      if (viewing) setViewing(null); else closeRef.current?.focus();
      showAction('delete', 'done');
      afterChange(calendarId);
    } catch (e) {
      showAction('delete', 'failed');
      setActionError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  const openPhoto = (calendarId, photoId) => {
    lastViewedId.current = photoId;
    setViewing({ calendarId, photoId });
  };

  const toggleHistory = (e) => {
    const open = e.currentTarget.open;
    historyOpen.current = open;
    if (open) loadHistory();
  };

  const title = `${date.getMonth() + 1}월 ${date.getDate()}일 (${WEEKDAY_LABELS[date.getDay()]}) 사진`;
  const shown = (groups ?? []).filter((g) => g.photos.length > 0);
  const viewGroup = viewing && groups?.find((g) => g.calendar.id === viewing.calendarId);
  const viewPhoto = viewGroup?.photos.find((p) => p.id === viewing.photoId);
  const actionText = photoActionStatus(action);
  const viewUploader = viewPhoto ? uploaderName(viewGroup.members, viewPhoto.uploaderId) : '';
  const labelOf = (group, p, uploader) => photoLabel({
    uploader,
    index: group.photos.indexOf(p),
    total: group.photos.length,
    calendarName: calendars.length > 1 ? group.calendar.calendarName : '',
  });

  const photoActions = (calendarId, p, label) => (
    <span className="day-photo-actions">
      {p.coverYn !== 'Y' && (
        <button type="button" className="btn-secondary" aria-disabled={busy} aria-label={`${label}을 대표로`} onClick={() => makeCover(calendarId, p.id)}>대표로</button>
      )}
      <button type="button" className="btn-danger" aria-disabled={busy} aria-label={`${label} 삭제`} onClick={() => deletePhoto(calendarId, p.id)}>삭제</button>
    </span>
  );

  return (
    <div className="modal-overlay" ref={overlayRef} {...backdrop}>
      {/* 시트가 떠 있는 동안 Tab이 배경 달력으로 빠지지 않게 시트 안에서 돈다 */}
      <div className="modal-box modal-box-wide day-photo-sheet" role="dialog" aria-modal="true" aria-label={title} ref={boxRef} onKeyDown={(e) => trapTabIn(boxRef.current, e)}>
        {viewPhoto ? (
          <div className="day-photo-viewer">
            <div className="day-photo-sheet-header">
              <button type="button" className="btn-ghost" ref={backRef} onClick={() => setViewing(null)}>← 목록</button>
              <button type="button" className="modal-close" aria-disabled={busy && !uploading && !rereading} onClick={() => close?.()} aria-label="닫기">✕</button>
            </div>
            <AuthorizedImage
              placeholder="blank"
              className="day-photo-original"
              url={gatewayImageUrl(gatewayUrl, viewPhoto.imageUrl)}
              accessToken={accessToken}
              alt={`${title} 원본`}
            />
            <div className="day-photo-viewer-footer">
              <p className="day-photo-caption">{viewUploader}{viewPhoto.coverYn === 'Y' ? ' · 대표' : ''}</p>
              {photoActions(viewing.calendarId, viewPhoto, labelOf(viewGroup, viewPhoto, viewUploader))}
            </div>
          </div>
        ) : (
          <>
            <div className="day-photo-sheet-header">
              <p className="modal-title">{title}</p>
              <button type="button" className="modal-close" ref={closeRef} aria-disabled={busy && !uploading && !rereading} onClick={() => close?.()} aria-label="닫기">✕</button>
            </div>
            {groups !== null && calendars.length > 0 && (
              <div className="day-photo-upload">
                {(calendars.length > 1 || !pickedId) && (
                  <select
                    className="form-select day-photo-upload-target"
                    aria-label="사진을 올릴 캘린더"
                    value={pickedId}
                    aria-disabled={busy}
                    onChange={(e) => {
                      if (busyRef.current) return;
                      setTargetId(e.target.value);
                      /* 남은 캘린더가 하나면 고른 뒤 고르기 칸이 사라진다 */
                      if (calendars.length === 1) uploadButtonRef.current?.focus();
                    }}
                  >
                    {!pickedId && <option value="" disabled>캘린더 고르기</option>}
                    {calendars.map((c) => <option key={c.id} value={c.id}>{c.calendarName}</option>)}
                  </select>
                )}
                <button type="button" className="btn-primary" ref={uploadButtonRef} aria-disabled={busy || !pickedId} onClick={() => { if (!busyRef.current && pickedId) fileRef.current?.click(); }}>사진 올리기</button>
                <input
                  ref={fileRef}
                  type="file"
                  accept={PHOTO_ACCEPT}
                  multiple
                  hidden
                  onChange={(e) => { const files = e.target.files; uploadFiles(files); e.target.value = ''; }}
                />
              </div>
            )}
          </>
        )}
        {!viewPhoto && lost && !busy && (
          <AlbumWarning>{lostNotice(target.calendarName, calendars.length > 0 ? '사진을 올릴 수 없어요. 올릴 캘린더를 다시 골라 주세요' : '사진을 올릴 수 없어요').text}</AlbumWarning>
        )}
        {/*
          * 진행 안내 자리. 원본 보기와 목록을 오가도 같은 요소로 남아 있어야
          * 원본 보기에서 지운 뒤 목록으로 돌아와도 완료 문구가 aria-live로 읽힌다
          */}
        {/* "그만두기"는 왼쪽 칸에만, 결과가 나온 뒤의 단추는 오른쪽에만 온다. 이어 누른 것이 그 단추에 닿지 않게 한다 */}
        <div className={!viewPhoto && upload ? 'day-photo-upload-line' : undefined}>
          {!viewPhoto && uploading && <button type="button" className="btn-secondary upload-stop" aria-disabled={stopping} onClick={askStop}>그만두기</button>}
          <div className="day-photo-upload-status" role="status" aria-live="polite" ref={statusRef} tabIndex={-1} onKeyDown={tabFromResult}>
            {!viewPhoto && upload && <p className="day-photo-upload-progress">{stopping ? '보내던 한 장을 마치고 그만둘게요…' : dayUploadText(upload)}</p>}
            {actionText && <p className="day-photo-upload-progress">{actionText}</p>}
          </div>
        </div>
        {!viewPhoto && unread && <UnreadNotice reading={rereading} onReload={reload} />}
        {!viewPhoto && upload?.cancelled && !hasFailure(upload.rows) && (
          <div className="day-photo-upload-again">
            <button type="button" className="btn-secondary" onClick={() => close?.()}>닫기</button>
            {pickedId && <button type="button" className="btn-primary" aria-disabled={busy} onClick={uploadAgain}>{sendLabel(upload.rows, true)}</button>}
          </div>
        )}
        {!viewPhoto && upload && failedRows(upload.rows).length > 0 && (
          <ul className="day-photo-upload-failures">
            {failedRows(upload.rows).map((r) => (
              <li key={r.id} className="day-photo-error">
                <span className="day-photo-error-icon" aria-hidden="true">!</span>
                <span className="day-photo-error-text">{r.file.name}: {r.message}</span>
                {r.status === 'failed' && pickedId && <button type="button" className="btn-secondary" aria-label={`${r.file.name} 다시 시도`} aria-disabled={busy} onClick={() => retryUpload(r)}>다시 시도</button>}
              </li>
            ))}
          </ul>
        )}
        {actionError && <p className="day-photo-error" role="alert"><span className="day-photo-error-icon" aria-hidden="true">!</span><span>{actionError}</span></p>}
        {!viewPhoto && (
          <>
            {groups === null ? (
              <p className="day-photo-empty">사진 불러오는 중...</p>
            ) : shown.length === 0 ? (
              <p className="day-photo-empty">이 날 사진이 없어요.</p>
            ) : (
              shown.map((group) => {
                const { calendar, photos, members } = group;
                return (
                <section key={calendar.id} className="day-photo-group" aria-label={`${calendar.calendarName} 사진 ${photos.length}장`}>
                  <h3 className="day-photo-group-title">
                    <span className="day-photo-group-dot" style={{ background: calendar.color }} />
                    {calendar.calendarName}
                    <span className="day-photo-group-count">{photos.length}장</span>
                  </h3>
                  <ul className="day-photo-grid">
                    {photos.map((p) => {
                      const uploader = uploaderName(members, p.uploaderId);
                      const label = labelOf(group, p, uploader);
                      return (
                        <li key={p.id}>
                          <button
                            type="button"
                            className="day-photo-thumb"
                            ref={(el) => { if (el) thumbRefs.current.set(p.id, el); else thumbRefs.current.delete(p.id); }}
                            onClick={() => openPhoto(calendar.id, p.id)}
                            aria-label={`${label}${p.coverYn === 'Y' ? ', 대표' : ''} 크게 보기`}
                          >
                            <AuthorizedImage
                              placeholder="blank"
                              className="day-photo-thumb-img"
                              url={gatewayImageUrl(gatewayUrl, p.thumbnailUrl)}
                              accessToken={accessToken}
                              alt=""
                            />
                            {p.coverYn === 'Y' && <span className="day-photo-cover-badge">대표</span>}
                          </button>
                          <span className="day-photo-uploader">{uploader}</span>
                          {photoActions(calendar.id, p, label)}
                        </li>
                      );
                    })}
                  </ul>
                </section>
                );
              })
            )}
            {groups !== null && groups.length > 0 && (
              <details className="day-photo-history" onToggle={toggleHistory}>
                <summary>변경 이력</summary>
                {history.logs === null ? (
                  <p className="day-photo-empty">{history.failed ? '이력을 불러오지 못했어요.' : '불러오는 중...'}</p>
                ) : history.logs.length === 0 ? (
                  <p className="day-photo-empty">{history.failed ? '이력을 불러오지 못했어요.' : '변경 이력이 없어요.'}</p>
                ) : (
                  <ol className="day-photo-history-list">
                    {history.logs.map((l) => (
                      <li key={l.id}>
                        <span className="day-photo-group-dot" style={{ background: l.color }} aria-hidden="true" />
                        {calendars.length > 1 ? `${l.calendarName} · ` : ''}{l.actor} · {l.actionName} · {l.time}
                      </li>
                    ))}
                  </ol>
                )}
              </details>
            )}
          </>
        )}
      </div>
      {asking && <UploadStopDialog noun="사진" onKeepGoing={() => setAsking(false)} onStop={stop} />}
    </div>
  );
}
