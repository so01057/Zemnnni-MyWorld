/**
 * @작성자 : zemnnni
 * @파일명 : useExtractions
 * @작성일 : 2026-12-30
 * @설명 : 사진·음성·글에서 일정을 뽑는 일의 상태와 서버 호출. 창을 닫아도 보내기와 묻기가 이어지도록 App이 들고 있는다.
 *        뽑은 내용은 서버에 있고 이 브라우저에는 저장하지 않는다. 판단과 글은 extraction.js에 있다.
 *
 * 받는 것(함수는 늘 마지막 것을 부른다):
 *   api, loggedIn
 *   onOff()            쓰던 중에 기능이 꺼졌다(404)
 *   onSaved(event)     후보가 일정이 됐다
 *   onUnsure()         후보 저장이 됐는지 모른다
 *   onCalendarGone()   후보의 캘린더가 없거나 멤버가 아니다
 *   onSendFailed({ message, again })  보내지 못했다. 까닭과 다시 보낼 수 있는지
 *
 * 결과(부르는 함수는 아래 actions에 있다):
 *   access      { enabled, image, audio, text }. 답을 받기 전, 실패, 허용되지 않음이면 null
 *   list        뽑기들. 아직 모르면 null이고, 읽지 못했으면 listFailed
 *   rows, count 목록에 보일 것, 사람이 할 일이 남은 것의 수
 *   notes       { 후보 id: 카드에 보일 안내 }
 *   sending     보내는 것 { material, status: 'sending' | 'failed', message, again }. 없으면 null
 *   late        2분이 지나 묻기를 멈춘 뽑기의 id
 */
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { sendPhoto, wait } from './albumUpload.js';
import {
  actionErrorText, canResend, isCalendarNeeded, isCardStale, isDiscarded, isLeft, isNothingFound, isOff, materialBody, mergeList, saveErrorText, sendErrorText,
} from './extraction.js';
import { limited } from './settingsLeave.js';
import { isUnsure } from './unsure.js';
import { newUploadKey } from './uploadKey.js';

export const ASK_EVERY_MS = 2000;
export const ASK_LIMIT_MS = 120000;

const itemPath = (id, itemId) => `/${id}/items/${itemId}`;

export function useExtractions({ api, loggedIn, ...callbacks }) {
  const [access, setAccess] = useState(null);
  const [list, setList] = useState(null);
  const [listFailed, setListFailed] = useState(false);
  const [sending, setSending] = useState(null);
  const [late, setLate] = useState(null);
  const [notes, setNotes] = useState({});
  const on = useRef(callbacks);
  on.current = callbacks;
  /* 목록을 읽는 사이 여기서 바꾼 것이 있으면 그 답은 옛것이라 버린다 */
  const changes = useRef(0);

  const change = useCallback((next) => {
    changes.current += 1;
    setList((now) => next(now ?? []));
  }, []);
  const put = useCallback((x) => change((now) => (now.some((a) => a.id === x.id) ? now.map((a) => (a.id === x.id ? x : a)) : [x, ...now])), [change]);
  const drop = useCallback((id) => change((now) => now.filter((x) => x.id !== id)), [change]);
  const putItem = useCallback((id, itemId, next) => change((now) => now.map((x) => (
    x.id === id ? { ...x, items: x.items.map((item) => (item.id === itemId ? { ...item, ...next } : item)) } : x
  ))), [change]);
  const note = useCallback((itemId, text) => setNotes((now) => ({ ...now, [itemId]: text })), []);

  const call = useCallback(async (path, options) => {
    try {
      return await api(`/extractions${path}`, options);
    } catch (e) {
      if (isOff(e)) {
        setAccess(null);
        setList(null);
        setSending(null);
        on.current.onOff();
      }
      throw e;
    }
  }, [api]);
  const callSoon = useCallback((path, options) => limited((signal) => call(path, { ...options, signal })), [call]);

  const refresh = useCallback(async () => {
    const before = changes.current;
    setListFailed(false);
    try {
      const answer = await callSoon('');
      if (before === changes.current) setList((now) => mergeList(now, answer));
    } catch {
      setListFailed(true);
    }
  }, [callSoon]);

  const reread = useCallback(async (id) => {
    try {
      put(await callSoon(`/${id}`));
    } catch (e) {
      if (!isDiscarded(e)) throw e;
      drop(id);
    }
  }, [callSoon, put, drop]);

  useEffect(() => {
    if (!loggedIn) return undefined;
    let active = true;
    api('/extractions/access').then((answer) => {
      if (!active || !answer?.enabled) return;
      setAccess(answer);
      refresh();
    }, () => {});
    return () => { active = false; };
  }, [api, loggedIn, refresh]);

  /* 한 사람은 한 번에 하나만 뽑는다 */
  const pendingId = list?.find((x) => x.status === 'PENDING')?.id;
  const asking = pendingId && pendingId !== late ? pendingId : null;
  useEffect(() => {
    if (!asking) return undefined;
    let active = true;
    let timer;
    const ask = async () => {
      try {
        const x = await callSoon(`/${asking}`);
        if (!active) return;
        if (x.status !== 'PENDING') { put(x); return; }
      } catch (e) {
        if (!active || isOff(e)) return;
        if (isDiscarded(e)) { drop(asking); return; }
      }
      timer = setTimeout(ask, ASK_EVERY_MS);
    };
    timer = setTimeout(ask, ASK_EVERY_MS);
    const end = () => { active = false; clearTimeout(timer); };
    const limit = setTimeout(() => { end(); setLate(asking); }, ASK_LIMIT_MS);
    return () => { end(); clearTimeout(limit); };
  }, [asking, callSoon, put, drop]);

  const actions = useMemo(() => {
    /* 후보 하나를 바꾸지 못했다. 까닭을 카드에 남기고 카드를 서버에 맞춘 뒤 그대로 던진다 */
    const itemFailed = async (id, itemId, e, text) => {
      if (isOff(e)) throw e;
      note(itemId, text);
      if (isDiscarded(e)) drop(id);
      if (isCardStale(e)) await reread(id).catch(() => {});
      if (isCalendarNeeded(e)) {
        putItem(id, itemId, { calendarId: null });
        on.current.onCalendarGone();
      }
      throw e;
    };
    return {
      refresh,
      /* 보내고, 받아졌으면 그 뽑기의 id를, 아니면 null을 돌려준다. 결과를 모르면 같은 uploadKey로 한 번 다시 보낸다(서버가 하나로 센다) */
      async send(material) {
        setSending({ material, status: 'sending' });
        let answer;
        let error = {};
        const sendOnce = () => sendPhoto(async (signal) => {
          try {
            answer = await call('', { method: 'POST', body: materialBody(material), signal });
          } catch (e) {
            error = e;
            throw e;
          }
        }, { wait, isStopped: () => false, messageOf: sendErrorText });
        let result = await sendOnce();
        if (result.unsure) result = await sendOnce();
        if (result.status === 'done') {
          put(answer);
          setLate(null);
          setSending(null);
          return answer.id;
        }
        if (isOff(error)) return null;
        if (error.code === 'PLAN064') setAccess((now) => now && { ...now, audio: false });
        if (error.code === 'PLAN057') refresh();
        const failed = { message: result.message, again: Boolean(result.timedOut) || canResend(error) };
        setSending({
          status: 'failed', ...failed,
          material: isDiscarded(error) ? { ...material, uploadKey: newUploadKey() } : material,
        });
        on.current.onSendFailed(failed);
        return null;
      },
      dropSending: () => setSending(null),
      /* body의 칸을 후보에 적용한 뒤 일정으로 만든다. 두 번 불러도 일정은 하나다 */
      async saveItem(id, itemId, body = {}) {
        note(itemId, '');
        try {
          const event = await callSoon(`${itemPath(id, itemId)}/save`, { method: 'POST', body: JSON.stringify(body) });
          putItem(id, itemId, { status: 'SAVED', title: event.title, eventId: event.id });
          on.current.onSaved(event);
        } catch (e) {
          if (isUnsure(e)) on.current.onUnsure();
          await itemFailed(id, itemId, e, saveErrorText(e));
        }
      },
      async patchItem(id, itemId, body) {
        note(itemId, '');
        try {
          putItem(id, itemId, await callSoon(itemPath(id, itemId), { method: 'PATCH', body: JSON.stringify(body) }));
        } catch (e) {
          await itemFailed(id, itemId, e, isCardStale(e) ? actionErrorText(e) : '');
        }
      },
      async discardItem(id, itemId) {
        note(itemId, '');
        try {
          await callSoon(itemPath(id, itemId), { method: 'DELETE' });
          putItem(id, itemId, { status: 'DISCARDED' });
        } catch (e) {
          await itemFailed(id, itemId, e, actionErrorText(e));
        }
      },
      async discard(id) {
        try {
          await callSoon(`/${id}`, { method: 'DELETE' });
        } catch (e) {
          if (!isDiscarded(e)) throw e;
        }
        drop(id);
      },
      async retry(id) {
        try {
          put(await callSoon(`/${id}/retry`, { method: 'POST' }));
          setLate(null);
        } catch (e) {
          if (isDiscarded(e)) drop(id);
          /* 다시 돌기 시작했는지 모르면 서버의 상태로 가른다 */
          if (isUnsure(e)) await reread(id).catch(() => {});
          throw e;
        }
      },
      note,
      checkAgain: () => setLate(null),
      /* 창을 열 때: 다른 기기에서 바뀐 것을 읽고, 멈춘 묻기를 다시 시작한다 */
      open() {
        setLate(null);
        refresh();
      },
      /* 창을 닫을 때: 다 끝나 이미 보여 준 것과 안내를 치운다 */
      leave() {
        setNotes({});
        setList((now) => now && now.filter(isLeft));
      },
    };
  }, [call, callSoon, drop, note, put, putItem, refresh, reread]);

  const known = list ?? [];
  return {
    access, list, listFailed, notes, sending, late, ...actions,
    count: known.filter(isLeft).length,
    rows: known.filter((x) => isLeft(x) || isNothingFound(x)),
  };
}
