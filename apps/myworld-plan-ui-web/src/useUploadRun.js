/**
 * @작성자 : zemnnni
 * @파일명 : useUploadRun
 * @작성일 : 2026-12-26
 * @설명 : 앨범의 올리기 창(사진, 기프티콘)이 함께 쓰는 보내기. 한 장이 끝난 뒤 다음 장을 보내고, 올리는 중에 닫으려 하면 묻는다.
 *        한 장도 보내기 전(올리기 전 목록을 읽는 동안)에 그만두면 묻지 않고 바로 그만두고, 창과 고른 것은 남긴다.
 *        줄(row)의 상태와 글은 albumUpload.js, 창의 모양은 UploadDialog가 맡는다.
 *
 * 받는 것:
 *   initialRows             처음 줄
 *   lost                    창을 연 때의 캘린더가 목록에서 없어졌는지. 그러면 남은 장을 보내지 않는다
 *   sendRow(row, { isStopped, signal, onSend }) 한 장을 보낸다. signal과 onSend는 uploadCheck.js의 send에 그대로 넘긴다. 결과는 { status, message, unsure, unknown, busy, halt }이고, halt(글)가 있으면 남은 장을 보내지 않고 그 글을 보인다
 *   orderOf(rows)           보낼 줄을 보낼 순서로
 *   noticeOf(rows)          창을 닫을 때 앨범에 보일 안내
 *   onUploaded(count)       한 번 보내기가 끝났고 올라간 장(count)이 있거나, 저장됐는지 모르게 끝난 장이 있을 때. 창은 아직 열려 있을 수 있다
 *   onClose(notice)         창을 닫을 때
 */
import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';
import { blockRows, canSend, hasFailure, patchRow, skipRows, stoppedWhileBusy } from './albumUpload.js';
import { focusLost } from './eventFocus.js';
import { useBackClose } from './useBackClose.js';

export function useUploadRun({ initialRows, lost, sendRow, orderOf, noticeOf, onUploaded, onClose }) {
  const [rows, setRows] = useState(initialRows);
  const [progress, setProgress] = useState(null); /* 보내는 동안만 { at, total, preparing } */
  const [cancelled, setCancelled] = useState(false); /* 한 장도 보내기 전에 그만두었다 */
  const sentRef = useRef(false); /* 이 창에서 한 장이라도 보내기 시작했는지 */
  const runRef = useRef(null); /* 지금 보내기의 AbortController */
  const [warning, setWarning] = useState(''); /* 남은 장을 보내지 않은 까닭 */
  const [asking, setAsking] = useState(false); /* 올리는 중에 닫을지 묻는 창 */
  const [stopping, setStopping] = useState(false);
  const latest = useRef(rows);
  const runningRef = useRef(false);
  const stopped = useRef(false);
  const lostRef = useRef(lost);
  lostRef.current = lost;
  const submitRef = useRef(null);
  const closeRef = useRef(null);
  const running = progress !== null;

  const commit = useCallback((next) => { latest.current = next; setRows(next); }, []);
  const update = useCallback((change) => commit(change(latest.current)), [commit]);

  useEffect(() => {
    stopped.current = false;
    return () => { stopped.current = true; runRef.current?.abort(); };
  }, []);

  /* 공통 창은 첫 입력칸에 포커스를 두어 휴대폰 키보드가 바로 올라온다. 그 뒤에 도는 이 effect가 올리기 단추로 옮긴다 */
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

  const send = async (targets) => {
    if (runningRef.current || targets.length === 0) return;
    runningRef.current = true;
    const controller = new AbortController();
    runRef.current = controller;
    setWarning('');
    setCancelled(false);
    let uploaded = 0;
    let unsure = false;
    for (const [i, row] of targets.entries()) {
      if (stopped.current || lostRef.current) break;
      const at = { at: i + 1, total: targets.length };
      setProgress({ ...at, preparing: !sentRef.current });
      const { halt, unsure: maybeSaved, ...result } = await sendRow(row, {
        isStopped: () => stopped.current || lostRef.current,
        signal: controller.signal,
        onSend: () => {
          sentRef.current = true;
          setProgress(at);
          commit(patchRow(latest.current, row.id, { status: 'sending', message: '', unknown: false }));
        },
      });
      /* 보내기 전에 그만두었다. 화면은 cancel이 이미 바꿨고, 그사이 새 보내기가 시작됐을 수 있다 */
      if (controller.signal.aborted) return;
      commit(patchRow(latest.current, row.id, stopped.current && !lostRef.current ? stoppedWhileBusy(result) : result));
      if (result.status === 'done') uploaded += 1;
      if (maybeSaved) unsure = true;
      if (halt) {
        setWarning(halt);
        commit(blockRows(latest.current, targets.slice(i + 1).map((r) => r.id)));
        break;
      }
    }
    const wasStopped = stopped.current;
    if (wasStopped) commit(skipRows(latest.current));
    stopped.current = false;
    runningRef.current = false;
    setProgress(null);
    setAsking(false);
    setStopping(false);
    if (uploaded > 0 || unsure) onUploaded(uploaded);
    if (wasStopped ? !hasFailure(latest.current) : !latest.current.some(canSend)) onClose(noticeOf(latest.current));
  };

  const sendRef = useRef(send);
  sendRef.current = send;
  const retry = useCallback((id) => sendRef.current(latest.current.filter((r) => r.id === id)), []);

  /* 아직 아무것도 보내지 않았다. 잃는 것이 없어 묻지 않고, 줄은 손대지 않은 채 둔다 */
  const cancel = () => {
    runRef.current.abort();
    runningRef.current = false;
    setProgress(null);
    setCancelled(true);
  };
  const interrupt = () => { if (sentRef.current) setAsking(true); else cancel(); };
  const requestClose = () => { if (running) interrupt(); else onClose(noticeOf(rows)); };
  /* 묻는 창이 떠 있을 때의 뒤로 가기는 그 창만 닫는다(계속 올리기) */
  useBackClose(() => {
    if (!running) { requestClose(); return true; }
    if (asking) setAsking(false);
    else if (!stopping) interrupt();
    return false;
  });
  const stop = () => { stopped.current = true; setStopping(true); setAsking(false); };

  return {
    rows, update, lost, running, progress, cancelled, warning, asking, stopping, submitRef, closeRef, requestClose, stop, retry,
    submit: () => send(orderOf(latest.current)),
    keepGoing: () => setAsking(false),
  };
}
