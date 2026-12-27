/**
 * @작성자 : zemnnni
 * @파일명 : useGifticons
 * @작성일 : 2026-12-26
 * @설명 : 캘린더 하나의 기프티콘을 읽고 바꾸는 훅. 쪽(cursor)을 이어 받고, 조용히 새로 읽고(refresh), 한 줄의 지금 상태를 확인한다(check).
 *        목록에 어느 캘린더 것인지 함께 두어, 캘린더가 바뀐 바로 그 그리기에서도 앞 캘린더의 줄을 돌려주지 않는다.
 *        판단은 gifticon.js에 맡긴다. 캘린더나 거르기가 바뀌면 cursor를 버리고 첫 쪽부터 읽으며, 앞서 보낸 요청의 답은 버린다(runRef).
 */
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { errorMessage } from '@myworld/ui-common';
import {
  ACCESS_DENIED_CODE, MISSING_CODE, PAGE_SIZE, appendGifticons, editedValues, findGifticon, mergeKept, readAgain,
  replaceGifticon, unsavedMessage,
} from './gifticon.js';
import { readLatest } from './readLatest.js';

const EMPTY = { calendarId: null, status: 'loading', items: [], cursor: null, moreFailed: false, error: '' };

const failure = (e) => ({ kind: 'failed', code: e.code, message: errorMessage(e) });

export function useGifticons(api, calendarId, used, myUserId) {
  const [list, setList] = useState(EMPTY);
  const [myName, setMyName] = useState('');
  const latest = useRef(EMPTY);
  const runRef = useRef(0);
  const pending = useRef(null);
  const kept = useRef(new Set()); /* 여기서 바꿔 거르기에서 벗어났지만 보던 자리에 남겨 둔 id */
  const commits = useRef(0); /* 다시 읽는 사이 목록이 바뀌었는지 */
  const mutations = useRef(0); /* 상태를 확인하는 사이 여기서 바꿨는지 */
  const empty = useMemo(() => ({ ...EMPTY, calendarId }), [calendarId]);
  const base = `/calendars/${calendarId}/gifticons`;

  const commit = useCallback((next) => { commits.current += 1; latest.current = next; setList(next); }, []);
  const readPage = useCallback((filter, cursor, limit) => api(base, { query: { used: filter, cursor, limit } }), [api, base]);

  const reload = useCallback(async () => {
    const run = ++runRef.current;
    pending.current = null;
    kept.current = new Set();
    commit(empty);
    if (!calendarId) return;
    try {
      const page = await readPage(used, null, PAGE_SIZE);
      if (run === runRef.current) commit({ ...empty, status: 'ready', items: page.gifticons, cursor: page.nextCursor });
    } catch (e) {
      if (run === runRef.current) commit({ ...empty, status: 'failed', error: errorMessage(e) });
    }
  }, [calendarId, commit, empty, readPage, used]);

  useEffect(() => {
    reload();
    return () => { runRef.current += 1; };
  }, [reload]);

  /* 이 캘린더에서 내 표시 이름. 서버가 usedByName을 고르는 규칙과 같다. 못 받으면 비워 둔다 */
  useEffect(() => {
    let active = true;
    setMyName('');
    if (!calendarId) return undefined;
    api(`/calendars/${calendarId}`).then((d) => { if (active) setMyName(d?.members?.find((m) => m.userId === myUserId)?.displayName ?? ''); }, () => {});
    return () => { active = false; };
  }, [api, calendarId, myUserId]);

  const loadMore = useCallback(() => {
    if (pending.current || !latest.current.cursor) return;
    const run = runRef.current;
    if (latest.current.moreFailed) commit({ ...latest.current, moreFailed: false });
    const request = readPage(used, latest.current.cursor, PAGE_SIZE).then((page) => {
      if (run === runRef.current) commit({ ...latest.current, items: appendGifticons(latest.current.items, page), cursor: page.nextCursor });
    }, () => {
      if (run === runRef.current) commit({ ...latest.current, moreFailed: true });
    }).finally(() => { if (pending.current === request) pending.current = null; });
    pending.current = request;
  }, [commit, readPage, used]);

  /* 보던 만큼 다시 읽어 바꿔 끼운다. 그사이 목록이 바뀌었으면 다시 읽고, 실패하면 보던 것을 둔다. 캘린더에서 빠졌으면 목록을 거둔다 */
  const refresh = useCallback(async () => {
    if (latest.current.status !== 'ready' || pending.current) return;
    const run = runRef.current;
    try {
      const fresh = await readLatest(() => readAgain(readPage, used, latest.current.items.length), () => commits.current);
      if (run !== runRef.current || !fresh) return;
      const { items, cursor } = fresh.value;
      commit({ ...latest.current, items: mergeKept(latest.current.items, items, kept.current), cursor, moreFailed: false });
    } catch (e) {
      if (run === runRef.current && e.code === ACCESS_DENIED_CODE) commit({ ...empty, status: 'failed', error: errorMessage(e) });
    }
  }, [commit, empty, readPage, used]);

  const show = useCallback((row) => {
    if (used === 'all' || row.usedYn === used) kept.current.delete(row.id); else kept.current.add(row.id);
    commit({ ...latest.current, items: replaceGifticon(latest.current.items, row) });
  }, [commit, used]);
  const forget = useCallback((id) => {
    kept.current.delete(id);
    commit({ ...latest.current, items: latest.current.items.filter((g) => g.id !== id) });
  }, [commit]);

  /* 결과: { kind: 'ok', row } | { kind: 'gone' }(이미 지워짐) | { kind: 'failed', code, message } */
  const change = useCallback(async (id, path, options) => {
    try {
      const row = await api(`${base}/${id}${path}`, options);
      mutations.current += 1;
      if (options.method === 'DELETE' && path === '') forget(id); else show(row);
      return { kind: 'ok', row };
    } catch (e) {
      if (e.code !== MISSING_CODE) return failure(e);
      forget(id);
      return { kind: 'gone' };
    }
  }, [api, base, forget, show]);
  const setUsed = useCallback((id, isUsed) => change(id, '/used', { method: isUsed ? 'PUT' : 'DELETE' }), [change]);
  /* 하나만 보내면 서버가 다른 하나를 지운다. 저장 직전에 다시 읽어, 손대지 않은 칸도 지금 값으로 함께 보낸다. 읽지 못하면 저장하지 않는다 */
  const save = useCallback(async (row, edits) => {
    let now;
    try {
      now = await findGifticon(readPage, row);
    } catch (e) {
      return { ...failure(e), message: unsavedMessage(e) };
    }
    if (now) return change(row.id, '', { method: 'PUT', body: editedValues(now, edits) });
    forget(row.id);
    return { kind: 'gone' };
  }, [change, forget, readPage]);
  const remove = useCallback((id) => change(id, '', { method: 'DELETE' }), [change]);

  /* 한 줄의 지금 상태를 다시 읽는다. 결과: change와 같고, 읽지 못했거나 그사이 여기서 바꿨으면 { kind: 'unknown' } */
  const check = useCallback(async (row) => {
    const at = mutations.current;
    const run = runRef.current;
    try {
      const read = await readLatest(() => findGifticon(readPage, row), () => commits.current);
      if (at !== mutations.current || run !== runRef.current || !read) return { kind: 'unknown' };
      const found = read.value;
      if (found) show(found); else forget(row.id);
      return found ? { kind: 'ok', row: found } : { kind: 'gone' };
    } catch {
      return { kind: 'unknown' };
    }
  }, [forget, readPage, show]);

  return { ...(list.calendarId === calendarId ? list : empty), myName, reload, refresh, loadMore, setUsed, save, remove, check };
}
