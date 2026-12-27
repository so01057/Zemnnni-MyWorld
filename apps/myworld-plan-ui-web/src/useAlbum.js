/**
 * @작성자 : zemnnni
 * @파일명 : useAlbum
 * @작성일 : 2026-12-26
 * @설명 : 캘린더 하나의 앨범을 읽고 지우는 훅. 사진 쪽(cursor), 달 목록, 멤버를 받고 판단은 album.js에 맡긴다.
 *        목록에 어느 캘린더 것인지 함께 두어, 캘린더가 바뀐 바로 그 그리기에서도 앞 캘린더의 사진을 돌려주지 않는다.
 *        캘린더가 바뀌거나 처음부터 다시 읽으면 앞서 보낸 요청의 답은 버린다(runRef).
 */
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { errorMessage } from '@myworld/ui-common';
import {
  JUMP_PAGE_SIZE, MISSING_PHOTO_CODE, PAGE_SIZE, appendPage, monthOf, needsMoreToCheck, removePhotos, splitMissing,
} from './album.js';

/* 건너뛴 달 제목이 화면 위로 올라올 만큼 그 뒤에 있어야 할 사진 수 */
const FILL_AFTER_JUMP = 40;
const EMPTY = { calendarId: null, status: 'loading', photos: [], months: [], cursor: null, moreFailed: false, error: '' };

export function useAlbum(api, calendarId) {
  const [album, setAlbum] = useState(EMPTY);
  const [members, setMembers] = useState(null);
  const latest = useRef(EMPTY);
  const runRef = useRef(0);
  const pending = useRef(null);
  const empty = useMemo(() => ({ ...EMPTY, calendarId }), [calendarId]);

  const commit = useCallback((next) => { latest.current = next; setAlbum(next); }, []);
  const readPage = useCallback((cursor, limit) => api(`/calendars/${calendarId}/photos`, { query: { cursor, limit } }), [api, calendarId]);
  const readMonths = useCallback(() => api(`/calendars/${calendarId}/photo-months`), [api, calendarId]);

  const reload = useCallback(async () => {
    const run = ++runRef.current;
    pending.current = null;
    commit(empty);
    if (!calendarId) return;
    try {
      const [page, months] = await Promise.all([readPage(null, PAGE_SIZE), readMonths()]);
      if (run === runRef.current) commit({ ...empty, status: 'ready', photos: page.photos, months, cursor: page.nextCursor });
    } catch (e) {
      if (run === runRef.current) commit({ ...empty, status: 'failed', error: errorMessage(e) });
    }
  }, [calendarId, commit, empty, readPage, readMonths]);

  useEffect(() => {
    reload();
    return () => { runRef.current += 1; };
  }, [reload]);

  useEffect(() => {
    let active = true;
    setMembers(null);
    if (calendarId) api(`/calendars/${calendarId}`).then((d) => { if (active) setMembers(d?.members ?? null); }, () => {});
    return () => { active = false; };
  }, [api, calendarId]);

  /* 다음 쪽을 이어 붙인다. 이미 받는 중이면 그 요청을 함께 기다린다. 붙였으면 true */
  const loadMore = useCallback((limit = PAGE_SIZE) => {
    if (pending.current) return pending.current;
    if (!latest.current.cursor) return Promise.resolve(false);
    const run = runRef.current;
    if (latest.current.moreFailed) commit({ ...latest.current, moreFailed: false });
    const request = readPage(latest.current.cursor, limit).then((page) => {
      if (run !== runRef.current) return false;
      commit({ ...latest.current, photos: appendPage(latest.current.photos, page), cursor: page.nextCursor });
      return true;
    }, () => {
      if (run === runRef.current) commit({ ...latest.current, moreFailed: true });
      return false;
    }).finally(() => { if (pending.current === request) pending.current = null; });
    pending.current = request;
    return request;
  }, [commit, readPage]);

  /* 그 달의 사진이 나올 때까지 이어 받는다. 찾았으면 true. isCurrent()가 거짓이면(다른 달을 눌렀다) 그만둔다 */
  const loadUntilMonth = useCallback(async (month, isCurrent) => {
    const at = () => latest.current.photos.findIndex((p) => monthOf(p) <= month);
    while (at() < 0 && latest.current.cursor) {
      if (!await loadMore(JUMP_PAGE_SIZE) || !isCurrent()) return false;
    }
    const found = at();
    if (found < 0 || monthOf(latest.current.photos[found]) !== month) return false;
    if (latest.current.photos.length - found < FILL_AFTER_JUMP) await loadMore(JUMP_PAGE_SIZE);
    return isCurrent();
  }, [loadMore]);

  /* 고른 사진 가운데 없어진 것이 있을 때: 처음부터 다시 읽어 보던 만큼 채우고, 남은 것과 없어진 것을 가른다 */
  const recheck = useCallback(async (ids) => {
    const targets = latest.current.photos.filter((p) => ids.includes(p.id));
    const minCount = latest.current.photos.length - ids.length;
    const run = ++runRef.current;
    pending.current = null;
    const months = await readMonths();
    let next = { photos: [], cursor: null };
    do {
      const page = await readPage(next.cursor, JUMP_PAGE_SIZE);
      next = { photos: appendPage(next.photos, page), cursor: page.nextCursor };
    } while (needsMoreToCheck(next, targets, minCount));
    if (run === runRef.current) commit({ ...empty, ...next, status: 'ready', months });
    return splitMissing(ids, next.photos);
  }, [commit, empty, readMonths, readPage]);

  /* 결과: { kind: 'deleted', count } | { kind: 'missing', remaining, gone } | { kind: 'failed', message } */
  const deletePhotos = useCallback(async (ids) => {
    try {
      await api(`/calendars/${calendarId}/photos`, { method: 'DELETE', body: { photoIds: ids } });
      commit({ ...latest.current, ...removePhotos(latest.current.photos, latest.current.months, ids) });
      return { kind: 'deleted', count: ids.length };
    } catch (e) {
      if (e.code !== MISSING_PHOTO_CODE) return { kind: 'failed', message: errorMessage(e) };
    }
    try {
      return { kind: 'missing', ...await recheck(ids) };
    } catch (e) {
      return { kind: 'failed', message: errorMessage(e) };
    }
  }, [api, calendarId, commit, recheck]);

  return { ...(album.calendarId === calendarId ? album : empty), members, reload, loadMore, loadUntilMonth, deletePhotos };
}
