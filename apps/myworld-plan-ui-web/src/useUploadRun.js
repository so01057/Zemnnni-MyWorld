/**
 * @작성자 : zemnnni
 * @파일명 : useUploadRun
 * @작성일 : 2026-12-26
 * @설명 : 앨범의 올리기 창(사진, 기프티콘)이 함께 쓰는 보내기. 한 장이 끝난 뒤 다음 장을 보내고, 올리는 중에 닫으려 하면 묻는다.
 *        나가는 것이 없을 때(다음 날짜의 올리기 전 목록을 읽는 동안) 그만두면 묻지 않고 바로 그만두고, 창에 결과를 남긴다.
 *        결과가 나오면 포커스는 단추가 아니라 결과 안내로 간다. 이어 누른 Enter가 창을 닫거나 다시 올리지 않게 한다.
 *        이어 누른 것이 빈 곳에 떨어져도 그 포커스는 남는다(useKeepResultFocus.js).
 *        줄(row)의 상태와 글은 albumUpload.js, 창의 모양은 UploadDialog가 맡는다.
 *
 * 받는 것:
 *   initialRows             처음 줄
 *   lost                    창을 연 때의 캘린더가 목록에서 없어졌는지. 그러면 남은 장을 보내지 않는다
 *   sendRow(row, { isStopped, signal, onSend }) 한 장을 보낸다. signal과 onSend는 uploadCheck.js의 send에 그대로 넘긴다. 결과는 { status, message, unsure, unknown, busy, halt }이고, halt(글)가 있으면 남은 장을 보내지 않고 그 글을 보인다. settle(rows)이 있으면 새로 읽은 목록으로 앞 줄도 다시 가린다
 *   reread(rows, signal)    읽지 못한 목록을 다시 읽는다(uploadCheck.js). 목록으로 가릴 수 없으면(기프티콘) 없다
 *   orderOf(rows)           보낼 줄을 보낼 순서로
 *   noticeOf(rows)          창을 닫을 때 앨범에 보일 안내
 *   onUploaded(count)       한 번 보내기가 끝났거나 목록을 다시 읽었고 올라간 장(count)이 있거나, 저장됐는지 모르게 끝난 장이 있을 때. 창은 아직 열려 있을 수 있다
 *   onClose(notice)         창을 닫을 때
 */
import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';
import { blockRows, canSend, cancelRows, countOf, hasFailure, patchRow, skipRows, stoppedWhileBusy } from './albumUpload.js';
import { focusLost } from './eventFocus.js';
import { useBackClose } from './useBackClose.js';
import { useHeldEscape } from './useHeldEscape.js';
import { useKeepResultFocus } from './useKeepResultFocus.js';

export function useUploadRun({ initialRows, lost, sendRow, reread, orderOf, noticeOf, onUploaded, onClose }) {
  const [rows, setRows] = useState(initialRows);
  const [progress, setProgress] = useState(null); /* 보내는 동안만 { at, total, preparing } */
  const [cancelled, setCancelled] = useState(false); /* 나가는 것이 없을 때 그만두었다 */
  const [rereading, setRereading] = useState(false);
  const runRef = useRef(null); /* 지금 보내기나 다시 읽기의 { controller, sending, uploaded, unsure }. sending은 나간 한 장의 결과를 기다리는 동안 참이다 */
  const [warning, setWarning] = useState(''); /* 남은 장을 보내지 않은 까닭 */
  const [asking, setAsking] = useState(false); /* 올리는 중에 닫을지 묻는 창 */
  const [stopping, setStopping] = useState(false);
  const latest = useRef(rows);
  const busyRef = useRef(false); /* 보내거나 다시 읽는 중 */
  const stopped = useRef(false);
  const lostRef = useRef(lost);
  lostRef.current = lost;
  const submitRef = useRef(null);
  const closeRef = useRef(null);
  const resultRef = useRef(null);
  const running = progress !== null;
  useHeldEscape();
  useKeepResultFocus(resultRef);

  const commit = useCallback((next) => { latest.current = next; setRows(next); }, []);
  const update = useCallback((change) => commit(change(latest.current)), [commit]);

  useEffect(() => {
    stopped.current = false;
    return () => { stopped.current = true; runRef.current?.controller.abort(); };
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

  /* 묻는 창이 닫히며 포커스를 돌려준 뒤에 옮긴다. "다시 불러오기"는 실패하면 남으므로, 사라졌을 때만 옮긴다 */
  const wasRunning = useRef(false);
  useEffect(() => {
    if (wasRunning.current && !running) resultRef.current?.focus();
    wasRunning.current = running;
  }, [running]);
  const wasRereading = useRef(false);
  useEffect(() => {
    if (wasRereading.current && !rereading && focusLost(document.activeElement, document.body)) resultRef.current?.focus();
    wasRereading.current = rereading;
  }, [rereading]);

  /* 캘린더가 없어지면 올리기와 "다시 시도"가 사라진다. 갈 곳을 잃은 포커스만 닫기로 옮긴다 */
  useLayoutEffect(() => {
    if (lost && !running && focusLost(document.activeElement, document.body)) closeRef.current?.focus();
  }, [lost, running]);

  const tellUploaded = ({ uploaded, unsure }) => { if (uploaded > 0 || unsure) onUploaded(uploaded); };

  const send = async (targets) => {
    if (busyRef.current || targets.length === 0) return;
    busyRef.current = true;
    const run = { controller: new AbortController(), sending: false, uploaded: 0, unsure: false };
    runRef.current = run;
    let sent = false;
    setWarning('');
    setCancelled(false);
    for (const [i, row] of targets.entries()) {
      if (stopped.current || lostRef.current) break;
      const at = { at: i + 1, total: targets.length };
      setProgress({ ...at, preparing: !sent });
      const { halt, settle, unsure: maybeSaved, ...result } = await sendRow(row, {
        isStopped: () => stopped.current || lostRef.current,
        signal: run.controller.signal,
        onSend: () => {
          sent = true;
          run.sending = true;
          setProgress(at);
          commit(patchRow(latest.current, row.id, { status: 'sending', message: '', unknown: false, unread: null }));
        },
      });
      /* 보내기 전에 그만두었다. 화면은 cancel이 이미 바꿨고, 그사이 새 보내기가 시작됐을 수 있다 */
      if (run.controller.signal.aborted) return;
      run.sending = false;
      commit(patchRow(latest.current, row.id, stopped.current && !lostRef.current ? stoppedWhileBusy(result) : result));
      if (settle) {
        const before = countOf(latest.current, 'done');
        commit(settle(latest.current));
        run.uploaded += countOf(latest.current, 'done') - before;
      }
      if (result.status === 'done') run.uploaded += 1;
      if (maybeSaved) run.unsure = true;
      if (halt) {
        setWarning(halt);
        commit(blockRows(latest.current, targets.slice(i + 1).map((r) => r.id)));
        break;
      }
    }
    const wasStopped = stopped.current;
    if (wasStopped) commit(skipRows(latest.current));
    stopped.current = false;
    busyRef.current = false;
    setProgress(null);
    setAsking(false);
    setStopping(false);
    tellUploaded(run);
    if (wasStopped ? !hasFailure(latest.current) : !latest.current.some(canSend)) onClose(noticeOf(latest.current));
  };

  const sendRef = useRef(send);
  sendRef.current = send;
  const retry = useCallback((id) => sendRef.current(latest.current.filter((r) => r.id === id)), []);

  /* 나가는 것이 없다. 잃는 것이 없어 묻지 않는다 */
  const cancel = () => {
    const run = runRef.current;
    run.controller.abort();
    busyRef.current = false;
    commit(cancelRows(latest.current));
    setProgress(null);
    setAsking(false);
    setCancelled(true);
    tellUploaded(run);
  };
  const interrupt = () => { if (runRef.current.sending) setAsking(true); else cancel(); };
  const requestClose = () => { if (running) interrupt(); else onClose(noticeOf(rows)); };
  /* 묻는 창이 떠 있을 때의 뒤로 가기는 그 창만 닫는다(계속 올리기) */
  useBackClose(() => {
    if (!running) { requestClose(); return true; }
    if (asking) setAsking(false);
    else if (!stopping) interrupt();
    return false;
  });
  /* 묻는 사이 보내던 장이 끝나 다음 목록을 읽고 있으면 기다릴 것이 없다 */
  const stop = () => {
    if (!runRef.current.sending) { cancel(); return; }
    stopped.current = true;
    setStopping(true);
    setAsking(false);
  };

  /* 읽지 못한 목록을 다시 읽어 줄과 올린 수를 맞춘다. 모두 올라간 것으로 밝혀지면 보내기가 끝났을 때처럼 닫는다 */
  const reload = async () => {
    if (busyRef.current) return;
    busyRef.current = true;
    setRereading(true);
    const controller = new AbortController();
    runRef.current = { controller };
    const before = countOf(latest.current, 'done');
    const { rows: next, lists } = await reread(latest.current, controller.signal);
    if (controller.signal.aborted) return;
    busyRef.current = false;
    setRereading(false);
    if (lists.size === 0) return;
    commit(next);
    onUploaded(countOf(next, 'done') - before);
    if (!next.some(canSend)) onClose(noticeOf(next));
  };

  return {
    rows, update, lost, running, progress, cancelled, warning, asking, stopping, rereading, submitRef, closeRef, resultRef, requestClose, stop, retry, reload,
    locked: running || rereading, /* 줄을 고치거나 보낼 수 없는 동안 */
    submit: () => send(orderOf(latest.current)),
    keepGoing: () => setAsking(false),
  };
}
