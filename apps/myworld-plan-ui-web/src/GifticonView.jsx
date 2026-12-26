/**
 * @작성자 : zemnnni
 * @파일명 : GifticonView
 * @작성일 : 2026-12-26
 * @설명 : 앨범 탭의 기프티콘 보관함. 캘린더 하나의 기프티콘을 카드로 보이고, 거르고, 올리고, 크게 본다.
 *        여러 사람이 함께 보므로 탭에 들어올 때와 30초마다 새로 읽고, 크게 볼 때는 그 하나의 상태를 다시 읽는다.
 *        읽기·바꾸기는 useGifticons, 판단은 gifticon.js, 그림은 useImageStore, 크게 보기는 GifticonViewer, 올리기 창은 GifticonUpload가 맡는다.
 *
 * Props:
 *   calendars, calendarPick  캘린더 고르기(useShownCalendar). 사진과 같이 쓴다
 *   noCalendars(notice)      캘린더가 하나도 없을 때 그릴 것
 *   myUserId
 */
import { memo, useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';
import { SegmentedControl, getSafeLocalStorage } from '@myworld/ui-common';
import { isGone, lostNotice, rememberCalendar } from './album.js';
import AlbumWarning from './AlbumWarning.jsx';
import CalendarPicker from './CalendarPicker.jsx';
import { PHOTO_ACCEPT, gatewayImageUrl } from './dayPhotos.js';
import { focusLost } from './eventFocus.js';
import {
  FULL_CODE, FULL_RESTORE_MESSAGE, GONE_MESSAGE, USED_FILTERS, expiryOf, gifticonImagePath, titleOf, usedNotice, usedText,
} from './gifticon.js';
import GifticonUpload from './GifticonUpload.jsx';
import GifticonViewer from './GifticonViewer.jsx';
import { useGifticons } from './useGifticons.js';
import { useImageStore, useStoredImage } from './useImageStore.js';
import { useShownCalendar } from './useShownCalendar.js';
import { watchNear } from './watchNear.js';
import { dayKeyOf } from './weekLayout.js';

const REFRESH_MS = 30000;
const EMPTY_TEXT = {
  N: ['안 쓴 기프티콘이 없어요.', '위의 “기프티콘 올리기”로 그림을 올리면 캘린더 멤버가 함께 볼 수 있어요.'],
  Y: ['사용 완료한 기프티콘이 없어요.'],
  all: ['아직 기프티콘이 없어요.', '위의 “기프티콘 올리기”로 그림을 올리면 캘린더 멤버가 함께 볼 수 있어요.'],
};
const imageKey = (gifticon, kind) => `${kind}:${gifticon.id}:${gifticon.imageVersion}`;

function CardImage({ store, storeKey, url }) {
  const ref = useRef(null);
  const [near, setNear] = useState(false);
  const [broken, setBroken] = useState(false);
  /* 다시 받을 때 브라우저 캐시가 답하지 않으므로, 한 번 받은 그림은 멀어져도 놓지 않는다 */
  useEffect(() => (near ? undefined : watchNear(ref.current, (isNear) => { if (isNear) setNear(true); })), [near]);
  const { status, src } = useStoredImage(store, storeKey, url, near);
  return (
    <span className="gifticon-image" ref={ref}>
      {src && !broken && <img src={src} alt="" draggable={false} onError={() => setBroken(true)} />}
      {(broken || status === 'failed') && <span className="gifticon-image-failed">그림을 불러오지 못했어요</span>}
    </span>
  );
}

const GifticonCard = memo(function GifticonCard({ gifticon, today, store, url, onOpen, onFocus }) {
  const used = gifticon.usedYn === 'Y';
  const expiry = expiryOf(gifticon, today);
  return (
    <li>
      <button type="button" className={`gifticon-card${used ? ' used' : ''}`} data-gifticon-id={gifticon.id} onClick={() => onOpen(gifticon)} onFocus={onFocus}>
        <span className="gifticon-picture">
          <CardImage store={store} storeKey={imageKey(gifticon, 'thumbnail')} url={url} />
          {used && <span className="gifticon-used"><strong className="gifticon-used-mark">사용 완료</strong><span className="gifticon-used-by">{usedText(gifticon)}</span></span>}
        </span>
        <span className="gifticon-title">{titleOf(gifticon)}</span>
        {expiry && <span className={`gifticon-expiry ${expiry.state}`}>{expiry.text}</span>}
        <span className="gifticon-uploader">{gifticon.uploaderName}님이 올림</span>
      </button>
    </li>
  );
});

export default function GifticonView({ calendars, calendarPick, noCalendars, api, accessToken, gatewayUrl, myUserId }) {
  const [used, setUsedFilter] = useState('N');
  const [notice, setNotice] = useState(null); /* { warn, text } */
  const [viewing, setViewing] = useState(null); /* 크게 보는 한 줄 */
  const [upload, setUpload] = useState(null); /* 올리려고 고른 파일들과 그때의 캘린더 { files, calendar } */
  const holding = upload !== null || viewing !== null;
  const { calendarId, calendar, lost, pick: showCalendar } = useShownCalendar(calendarPick, calendars, holding);
  const list = useGifticons(api, calendarId, used, myUserId);
  const { status, items, cursor, moreFailed, myName, reload, refresh, loadMore, check } = list;
  const store = useImageStore(accessToken);
  const rootRef = useRef(null);
  const barRef = useRef(null);
  const sentinelRef = useRef(null);
  const uploadButtonRef = useRef(null);
  const fileRef = useRef(null);
  const openedId = useRef(null);
  const focusedId = useRef(null);
  const viewingRef = useRef(viewing);
  viewingRef.current = viewing;
  const calendarNameRef = useRef('');
  calendarNameRef.current = calendar?.calendarName ?? '';
  const myNameRef = useRef(myName);
  myNameRef.current = myName;

  const imageUrl = (gifticon, kind) => gatewayImageUrl(gatewayUrl, gifticonImagePath(calendarId, gifticon, kind));
  const cellOf = (id) => rootRef.current?.querySelector(`[data-gifticon-id="${CSS.escape(id)}"]`);

  const pickCalendar = (id) => { setNotice(null); showCalendar(id); };
  const pickFilter = (next) => { setNotice(null); setUsedFilter(next); };
  useEffect(() => () => store.clear(), [store, calendarId]);
  /* 목록을 읽을 수 없게 됐으면(캘린더에서 빠짐) 들고 있던 그림도 거둔다 */
  useEffect(() => {
    if (status !== 'failed') return;
    if (viewingRef.current) setNotice(lostNotice(calendarNameRef.current, '기프티콘을 닫았어요'));
    setViewing(null);
    store.clear();
  }, [status, store]);

  useEffect(() => {
    if (!cursor || moreFailed || !sentinelRef.current) return undefined;
    const observer = new IntersectionObserver((entries) => { if (entries.some((e) => e.isIntersecting)) loadMore(); }, { rootMargin: '1000px 0px' });
    observer.observe(sentinelRef.current);
    return () => observer.disconnect();
  }, [cursor, moreFailed, items.length, loadMore]);

  const close = useCallback((next) => { setViewing(null); setNotice(next); }, []);
  const closeGone = useCallback((row) => { store.release(imageKey(row, 'thumbnail')); close({ warn: false, text: GONE_MESSAGE }); }, [close, store]);

  /* 크게 보던 것의 지금 상태. 다른 멤버가 그사이 바꿨으면 알린다 */
  const checkViewing = useCallback(async (row) => {
    const result = await check(row);
    const now = viewingRef.current;
    if (now?.id !== row.id) return;
    if (result.kind === 'gone') closeGone(row);
    if (result.kind !== 'ok') return;
    setViewing(result.row);
    if (result.row.usedYn === now.usedYn) return;
    setNotice({ warn: false, text: result.row.usedYn === 'Y' ? usedNotice(result.row, myNameRef.current, false) : '사용 완료가 취소됐어요.' });
  }, [check, closeGone]);

  useEffect(() => {
    const tick = () => {
      if (document.visibilityState !== 'visible') return;
      refresh().then(() => store.retryFailed());
      if (viewingRef.current) checkViewing(viewingRef.current);
    };
    const timer = setInterval(tick, REFRESH_MS);
    document.addEventListener('visibilitychange', tick);
    return () => { clearInterval(timer); document.removeEventListener('visibilitychange', tick); };
  }, [refresh, checkViewing, store]);

  const open = useCallback((gifticon) => {
    openedId.current = gifticon.id;
    setNotice(null);
    setViewing(gifticon);
    checkViewing(gifticon);
  }, [checkViewing]);

  /* 크게 보기를 닫으면 누른 카드로, 사라졌으면 보관함으로 */
  useLayoutEffect(() => {
    if (viewing || !openedId.current) return;
    const target = cellOf(openedId.current) ?? rootRef.current;
    openedId.current = null;
    target?.focus();
  }, [viewing]);

  /* 새로 읽은 목록에서 포커스를 가진 카드가 사라졌으면(다른 멤버가 씀) 보관함에 둔다 */
  useLayoutEffect(() => {
    if (!focusedId.current || items.some((g) => g.id === focusedId.current)) return;
    focusedId.current = null;
    if (!viewingRef.current && focusLost(document.activeElement, document.body)) rootRef.current?.focus({ preventScroll: true });
  }, [items]);

  /* 키보드로 위로 올라갈 때 카드가 붙어 있는 줄 뒤에 가리지 않게 한다(AlbumView와 같다) */
  const onCardFocus = useCallback(({ currentTarget }) => {
    focusedId.current = currentTarget.dataset.gifticonId;
    if (!currentTarget.matches(':focus-visible')) return;
    const hidden = barRef.current.getBoundingClientRect().bottom + 8 - currentTarget.getBoundingClientRect().top;
    if (hidden > 0) window.scrollBy({ top: -hidden, behavior: 'instant' });
  }, []);

  /* 바꾸기의 결과를 크게 보기에 옮긴다. 이미 지워졌으면 닫는다. 실패면 그 결과를 돌려준다 */
  const settle = (row, result, text) => {
    if (result.kind === 'gone') { closeGone(row); return null; }
    if (result.kind === 'failed') return result;
    setViewing((now) => (now?.id === row.id ? result.row : now));
    setNotice({ warn: false, text });
    return null;
  };
  /* 창을 닫고 까닭을 알린다. 그다음 그리기에서 다른 캘린더를 고른다 */
  const leaveLost = (what) => close(lostNotice(calendar.calendarName, what));
  const use = async () => {
    if (lost) { leaveLost('사용 완료로 표시하지 않았어요'); return; }
    const result = await list.setUsed(viewing.id, true);
    const failed = settle(viewing, result, result.row && usedNotice(result.row, myName, true));
    if (failed) setNotice({ warn: true, text: failed.message });
  };
  const restore = async () => {
    if (lost) { leaveLost('사용 완료를 취소하지 않았어요'); return; }
    const failed = settle(viewing, await list.setUsed(viewing.id, false), '사용 완료를 취소했어요.');
    if (failed) setNotice({ warn: true, text: failed.code === FULL_CODE ? FULL_RESTORE_MESSAGE : failed.message });
  };
  const save = async (edits) => {
    if (lost) { leaveLost('이름과 만료일을 고치지 않았어요'); return ''; }
    return settle(viewing, await list.save(viewing, edits), '이름과 만료일을 고쳤어요.')?.message ?? '';
  };
  const remove = async () => {
    if (lost) { leaveLost('기프티콘을 지우지 않았어요'); return; }
    const result = await list.remove(viewing.id);
    if (result.kind === 'gone') closeGone(viewing);
    else if (result.kind === 'failed') setNotice({ warn: true, text: result.message });
    else { store.release(imageKey(viewing, 'thumbnail')); close({ warn: false, text: '기프티콘을 지웠어요.' }); }
  };

  const pickFiles = (e) => {
    const picked = [...e.target.files];
    e.target.value = '';
    if (picked.length === 0) return;
    /* 파일 고르기 창이 닫히며 포커스가 빠졌을 수 있다. 올리기 창을 닫으면 돌아올 자리를 먼저 잡는다 */
    uploadButtonRef.current?.focus();
    setNotice(null);
    setUpload({ files: picked, calendar });
  };
  /* 올린 것은 안 쓴 것이라 "사용 완료"만 보고 있었으면 보이지 않는다 */
  const afterUpload = (count) => {
    rememberCalendar(getSafeLocalStorage(), upload.calendar.id);
    if (count > 0 && used === 'Y') setUsedFilter('N'); else reload();
  };

  if (calendars.length === 0 && !holding) return noCalendars(notice);

  const today = dayKeyOf(new Date());
  return (
    <div className="album gifticons" ref={rootRef} tabIndex={-1} role="region" aria-label="기프티콘 보관함">
      <div className="album-bar" ref={barRef}>
        <div className="album-toolbar">
          <CalendarPicker calendars={calendars} calendarId={calendarId} label="기프티콘을 볼 캘린더" onPick={pickCalendar} />
          <button type="button" className="btn-primary" ref={uploadButtonRef} onClick={() => fileRef.current.click()}>기프티콘 올리기</button>
          <input ref={fileRef} type="file" accept={PHOTO_ACCEPT} multiple hidden onChange={pickFiles} />
        </div>
        <SegmentedControl className="gifticon-filter" label="보일 기프티콘" options={USED_FILTERS} value={used} onChange={pickFilter} />
        <p className="album-notice" role="status">{viewing || notice?.warn ? '' : notice?.text ?? ''}</p>
        {!viewing && notice?.warn && <AlbumWarning className="album-notice">{notice.text}</AlbumWarning>}
      </div>

      {status === 'loading' && <p className="album-status" role="status">기프티콘 불러오는 중…</p>}
      {status === 'failed' && (
        <div className="empty-state" role="alert">
          <p>기프티콘을 불러오지 못했어요. {list.error}</p>
          <button type="button" className="btn-primary" onClick={reload}>다시 시도</button>
        </div>
      )}
      {status === 'ready' && items.length === 0 && !cursor && (
        <div className="empty-state">{EMPTY_TEXT[used].map((text) => <p key={text}>{text}</p>)}</div>
      )}
      {items.length > 0 && (
        <ul className="gifticon-grid">
          {items.map((g) => <GifticonCard key={g.id} gifticon={g} today={today} store={store} url={imageUrl(g, 'thumbnail')} onOpen={open} onFocus={onCardFocus} />)}
        </ul>
      )}
      {cursor && (
        <div className="album-more" ref={sentinelRef}>
          {moreFailed ? (
            <>
              <AlbumWarning className="album-more-failed">기프티콘을 더 불러오지 못했어요.</AlbumWarning>
              <button type="button" className="btn-secondary" onClick={loadMore}>다시 시도</button>
            </>
          ) : <p>기프티콘을 더 불러오는 중…</p>}
        </div>
      )}

      {viewing && (
        <GifticonViewer
          gifticon={viewing} notice={notice} accessToken={accessToken} store={store} imageUrl={imageUrl} imageKey={imageKey}
          onUse={use} onRestore={restore} onRemove={remove} onSave={save} onClose={() => close(null)}
          onDownloadFailed={() => setNotice({ warn: true, text: '그림을 내려받지 못했어요. 잠시 후 다시 시도해 주세요.' })}
        />
      )}
      {upload && (
        <GifticonUpload
          files={upload.files} calendar={upload.calendar} lost={isGone(calendars, upload.calendar.id)} api={api}
          onUploaded={afterUpload} onClose={(result) => { setUpload(null); setNotice(result); }}
        />
      )}
    </div>
  );
}
