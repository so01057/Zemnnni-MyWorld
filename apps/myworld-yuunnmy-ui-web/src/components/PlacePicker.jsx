/**
 * @파일명 : PlacePicker
 * @설명 : 가게 이름으로 네이버 지역 검색(GET /places)을 해 가게 하나를 고른다(선택). 결과 5개(이름·분류·도로명 주소) 중 하나를 고르면
 *        카드(이름·주소·"네이버 지도에서 보기")로 보이고 "바꾸기"·"지우기"를 둔다.
 *        503 REVIEW030(서버에 검색 키 없음)이면 찾기 버튼을 숨기고, 502 REVIEW031·429 REVIEW032·그 밖의 오류면 직접 적어도 된다고 안내한다.
 *        결과 글은 React 글로만 넣는다(태그가 있어도 글로 보인다). 지도 링크는 http·https일 때만 새 탭으로 연다.
 */
import { useEffect, useRef, useState } from 'react';
import { SEARCH_FAILED_TEXT, SEARCH_UNAVAILABLE_TEXT, placeQuery, placeResults, placeView, searchFailure } from '../lib/place.js';

/* 서버에 검색 키가 없다는 답(REVIEW030)은 앱을 다시 열 때까지 기억해 버튼을 다시 보이지 않는다 */
let searchUnavailable = false;

export function PlaceCard({ place, className = '' }) {
  const view = placeView(place);
  if (!view) return null;
  return (
    <div className={`place-card ${className}`.trim()}>
      <span className="place-pin" aria-hidden="true">⌖</span>
      <div className="place-text">
        <b className="place-name">{view.name}</b>
        {view.category && <span className="muted small">{view.category}</span>}
        {view.address && <span className="place-address">{view.address}</span>}
        {view.href && (
          <a className="place-link" href={view.href} target="_blank" rel="noopener noreferrer">
            네이버 지도에서 보기<span className="visually-hidden"> (새 탭)</span>
          </a>
        )}
      </div>
    </div>
  );
}

export function PlacePicker({ idBase, reviews, storeName, value, onChange, readOnly, storeNameId }) {
  const [state, setState] = useState({ phase: 'idle', results: [], message: '' }); /* phase: idle | searching | results | failed */
  const [unavailable, setUnavailable] = useState(searchUnavailable);
  const [status, setStatus] = useState('');
  const seq = useRef(0);
  const findRef = useRef(null);
  const changeRef = useRef(null);
  const firstResultRef = useRef(null);
  const focusNext = useRef(null);

  useEffect(() => {
    const want = focusNext.current;
    focusNext.current = null;
    if (want === 'change') changeRef.current?.focus();
    else if (want === 'find') findRef.current?.focus();
    else if (want === 'result') firstResultRef.current?.focus();
  }, [value, state.phase]);

  if (readOnly) {
    return value ? <PlaceCard place={value} /> : null;
  }

  const search = async () => {
    const query = placeQuery(storeName);
    if (!query) {
      setState({ phase: 'failed', results: [], message: '가게 이름을 먼저 적어 주세요(50자까지).' });
      if (storeNameId) document.getElementById(storeNameId)?.focus();
      return;
    }
    const mine = ++seq.current;
    setStatus('');
    setState({ phase: 'searching', results: [], message: '' });
    try {
      const results = placeResults(await reviews.places(query));
      if (mine !== seq.current) return;
      setState({ phase: 'results', results, message: '' });
      setStatus(results.length ? `네이버에서 가게 ${results.length}곳을 찾았어요.` : '네이버에서 찾은 가게가 없어요.');
      if (results.length) focusNext.current = 'result';
    } catch (e) {
      if (mine !== seq.current) return;
      if (searchFailure(e) === 'unavailable') {
        searchUnavailable = true;
        setUnavailable(true);
        setState({ phase: 'idle', results: [], message: '' });
        setStatus(SEARCH_UNAVAILABLE_TEXT);
        return;
      }
      setState({ phase: 'failed', results: [], message: SEARCH_FAILED_TEXT });
    }
  };

  const pick = (place) => {
    seq.current += 1;
    focusNext.current = 'change';
    setState({ phase: 'idle', results: [], message: '' });
    setStatus(`${place.name}을(를) 골랐어요.`);
    onChange(place);
  };

  const clear = () => {
    seq.current += 1;
    focusNext.current = 'find';
    setState({ phase: 'idle', results: [], message: '' });
    setStatus('고른 가게를 지웠어요.');
    onChange(null);
  };

  const close = () => {
    seq.current += 1;
    focusNext.current = value ? 'change' : 'find';
    setState({ phase: 'idle', results: [], message: '' });
  };

  const searching = state.phase === 'searching';
  const open = state.phase === 'results' || searching;

  return (
    <div className="place-picker" role="group" aria-labelledby={`${idBase}-place-label`}>
      <span className="field-label" id={`${idBase}-place-label`}>지도 장소 (선택)</span>
      {value ? (
        <>
          <PlaceCard place={value} />
          <div className="place-actions">
            {!unavailable && (
              <button type="button" ref={changeRef} className="btn btn-secondary btn-small" disabled={searching} onClick={search}>
                {searching ? '찾는 중…' : '바꾸기'}
              </button>
            )}
            <button type="button" ref={unavailable ? changeRef : undefined} className="btn btn-secondary btn-small" onClick={clear}>지우기</button>
          </div>
        </>
      ) : unavailable ? (
        <p className="muted small">{SEARCH_UNAVAILABLE_TEXT}</p>
      ) : (
        <div className="place-actions">
          <button type="button" ref={findRef} className="btn btn-secondary" disabled={searching} aria-describedby={`${idBase}-place-hint`} onClick={search}>
            {searching ? '찾는 중…' : '네이버에서 찾기'}
          </button>
          <span className="muted small" id={`${idBase}-place-hint`}>가게 이름으로 찾아 고르면 초안 끝에 지도가 붙어요.</span>
        </div>
      )}
      {state.phase === 'failed' && <p className="inline-warning"><span aria-hidden="true">! </span>{state.message}</p>}
      {open && (
        <div className="place-results">
          {searching ? <p className="muted small">네이버에서 찾는 중…</p> : state.results.length === 0 ? (
            <p className="muted small">찾은 가게가 없어요. 이름을 바꿔 다시 찾거나 위치를 직접 적어 주세요.</p>
          ) : (
            <ul className="place-result-list" aria-label="네이버에서 찾은 가게">
              {state.results.map((r, i) => {
                const view = placeView(r);
                return (
                  <li key={i}>
                    <button type="button" ref={i === 0 ? firstResultRef : undefined} className="place-result"
                            aria-label={`${view.name}${view.address ? `, ${view.address}` : ''} 고르기`} onClick={() => pick(r)}>
                      <span className="place-name">{view.name}</span>
                      {view.category && <span className="muted small">{view.category}</span>}
                      {view.address && <span className="place-address small">{view.address}</span>}
                    </button>
                  </li>
                );
              })}
            </ul>
          )}
          {!searching && <button type="button" className="btn btn-small btn-secondary" onClick={close}>닫기</button>}
        </div>
      )}
      <p className="visually-hidden" role="status" aria-live="polite">{status}</p>
    </div>
  );
}
