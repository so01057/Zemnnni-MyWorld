/**
 * @작성자 : zemnnni
 * @파일명 : AlbumTab
 * @작성일 : 2026-12-26
 * @설명 : 앨범 탭. "사진 | 기프티콘"을 바꾸고, 함께 쓰는 캘린더를 고른다. 내용은 AlbumView와 GifticonView가 맡는다.
 *        고른 유형을 남기는 규칙은 albumKind.js, 보일 캘린더를 정하는 규칙은 useShownCalendar.js와 album.js에 있다.
 *
 * Props:
 *   calendars, visibleIds     /calendars 순서의 캘린더와 달력에 보이는 캘린더
 *   loading, failed, onRetry  캘린더 목록을 받는 중인지, 못 받았는지
 *   myUserId                  기프티콘을 내가 표시했는지, 답을 못 받은 사진을 내가 올렸는지 가를 때 쓴다
 *   onChanged()               사진을 올리거나 지운 뒤. 부모가 월 칸 대표를 다시 받는다
 *   onGoToDay(calendarId, 'YYYY-MM-DD')
 */
import { useCallback, useEffect, useState } from 'react';
import { SegmentedControl, getSafeLocalStorage } from '@myworld/ui-common';
import { readLastCalendar, rememberCalendar } from './album.js';
import { ALBUM_KINDS, rememberKind, resolveKind } from './albumKind.js';
import AlbumView from './AlbumView.jsx';
import AlbumWarning from './AlbumWarning.jsx';
import GifticonView from './GifticonView.jsx';

const readKind = () => resolveKind(window.location.search, getSafeLocalStorage());

export default function AlbumTab({ calendars, visibleIds, loading, failed, onRetry, api, accessToken, gatewayUrl, myUserId, onChanged, onGoToDay }) {
  const [kind, setKind] = useState(readKind);
  const [remembered] = useState(() => readLastCalendar(getSafeLocalStorage()));
  const [shown, setShown] = useState(null); /* 보고 있는 캘린더 id. 유형을 바꿔도 남는다 */

  useEffect(() => {
    const onPop = () => setKind(readKind());
    window.addEventListener('popstate', onPop);
    return () => window.removeEventListener('popstate', onPop);
  }, []);

  const pickKind = (next) => {
    rememberKind({ history: window.history, location: window.location, storage: getSafeLocalStorage() }, next);
    setKind(next);
  };
  const pickCalendar = useCallback((id) => {
    rememberCalendar(getSafeLocalStorage(), id);
    setShown(id);
  }, []);

  /* 창이 떠 있으면 캘린더가 하나도 없어도 닫지 않아야 하므로, 이것을 그릴 때는 창을 가진 쪽이 정한다 */
  const noCalendars = (notice) => {
    if (loading) return <p className="album-status" role="status">캘린더 불러오는 중…</p>;
    return (
      <div className="empty-state" role={failed ? 'alert' : undefined}>
        {notice?.warn && <AlbumWarning className="album-notice">{notice.text}</AlbumWarning>}
        <p>{failed ? '캘린더를 불러오지 못했어요. 잠시 후 다시 시도해 주세요.' : '아직 참여 중인 캘린더가 없어요. 일정 캘린더에서 캘린더를 만들면 사진을 모아 볼 수 있어요.'}</p>
        {failed && <button type="button" className="btn-primary" onClick={onRetry}>다시 시도</button>}
      </div>
    );
  };

  const shared = { calendars, calendarPick: { shown, remembered, visibleIds, onShow: setShown, onPick: pickCalendar }, noCalendars, api, accessToken, gatewayUrl };
  return (
    <>
      {calendars.length > 0 && <SegmentedControl className="album-kind" label="앨범에서 볼 것" options={ALBUM_KINDS} value={kind} onChange={pickKind} />}
      {kind === 'gifticon' ? <GifticonView {...shared} myUserId={myUserId} /> : <AlbumView {...shared} myUserId={myUserId} onChanged={onChanged} onGoToDay={onGoToDay} />}
    </>
  );
}
