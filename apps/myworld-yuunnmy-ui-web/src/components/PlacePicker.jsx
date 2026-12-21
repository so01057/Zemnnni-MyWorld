/**
 * @파일명 : PlacePicker
 * @설명 : "지도 장소 (선택)" 묶음. 아래 "검색어" 칸(가게 이름을 따라가고, 사람이 고치면 그 값, 비우면 다시 가게 이름을 따라간다)으로
 *        네이버 지역 검색(GET /places)을 해 가게 하나를 고른다. 결과 5개(이름·분류·도로명 주소) 중 하나를 고르면 "장소를 골랐어요: 이름"을 알리고(aria-live)
 *        검색어 칸을 접은 채 카드(이름·주소·"네이버 지도에서 보기")와 "다시 찾기"·"지우기"를 둔다. "다시 찾기"는 검색어 칸을 다시 열고 포커스를 둔다.
 *        빈 검색어 경고는 칸에 aria-describedby로 이어 준다.
 *        503 REVIEW030(서버에 검색 키 없음)이면 찾기 버튼을 숨기고, 502 REVIEW031·429 REVIEW032·그 밖의 오류면 다시 찾으라고 안내한다(둘 다 장소 없이도 저장된다).
 *        찾는 동안 버튼은 disabled 대신 aria-disabled로 막아 포커스를 지키고, 끝나면 알림 칸으로 읽힌 뒤 포커스를 남은 버튼·다음 칸(nextId)으로 돌린다.
 *        결과 글은 React 글로만 넣는다(태그가 있어도 글로 보인다). 지도 링크는 http·https일 때만 새 탭으로 연다.
 */
import { useEffect, useId, useRef, useState } from 'react';
import { NO_RESULTS_TEXT, PLACE_QUERY_MAX, SEARCH_UNAVAILABLE_TEXT, placeQuery, placeResults, placeView, searchFailure, searchOutcome } from '../lib/place.js';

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

export function PlacePicker({ idBase, reviews, storeName, value, onChange, readOnly, nextId }) {
  const [state, setState] = useState({ phase: 'idle', results: [], message: '', query: '' }); /* phase: idle | searching | results | failed */
  const [unavailable, setUnavailable] = useState(searchUnavailable);
  const [status, setStatus] = useState('');
  const [edited, setEdited] = useState(null); /* 사람이 바꾼 검색어. null이면 가게 이름을 따라간다(칸을 떠나거나 찾을 때 비어 있으면 다시 null) */
  const [requery, setRequery] = useState(false); /* 장소를 고른 뒤 "다시 찾기"로 검색어 칸을 다시 연 상태 */
  const [justPicked, setJustPicked] = useState(''); /* 방금 고른 장소 이름(알림용) */
  const warnId = useId();
  const queryInputRef = useRef(null);
  const seq = useRef(0);
  const findRef = useRef(null);
  const changeRef = useRef(null);
  const clearRef = useRef(null);
  const announceTimer = useRef(null);
  const firstResultRef = useRef(null);
  const focusNext = useRef(null);

  useEffect(() => {
    const want = focusNext.current;
    focusNext.current = null;
    if (want === 'change') (changeRef.current ?? findRef.current)?.focus();
    else if (want === 'query') queryInputRef.current?.focus();
    else if (want === 'find') findRef.current?.focus();
    else if (want === 'clear') clearRef.current?.focus();
    else if (want === 'result') firstResultRef.current?.focus();
    else if (want === 'next' && nextId) document.getElementById(nextId)?.focus();
  }, [value, state.phase, unavailable, nextId, requery]);

  useEffect(() => () => clearTimeout(announceTimer.current), []);

  if (readOnly) {
    return value ? <PlaceCard place={value} /> : null;
  }

  /* 같은 글이 다시 와도 읽히도록 알림 칸을 비운 뒤 넣는다 */
  const announce = (text) => {
    clearTimeout(announceTimer.current);
    setStatus('');
    announceTimer.current = setTimeout(() => setStatus(text), 60);
  };

  const searching = state.phase === 'searching';

  const search = async () => {
    if (searching) return;
    const query = placeQuery(edited ? edited : storeName);
    if (edited === '') setEdited(null);
    if (!query) {
      const out = searchOutcome('noQuery');
      setState({ phase: 'failed', results: [], message: out.warning, query: '' });
      announce(out.status);
      queryInputRef.current?.focus();
      return;
    }
    const mine = ++seq.current;
    const hasPlace = Boolean(value);
    clearTimeout(announceTimer.current);
    setStatus('');
    setState({ phase: 'searching', results: [], message: '', query });
    try {
      const results = placeResults(await reviews.places(query));
      if (mine !== seq.current) return;
      const out = searchOutcome('results', { count: results.length, hasPlace });
      focusNext.current = out.focus;
      setState({ phase: 'results', results, message: '', query });
      setStatus(out.status);
    } catch (e) {
      if (mine !== seq.current) return;
      const kind = searchFailure(e);
      const out = searchOutcome(kind, { hasPlace });
      focusNext.current = out.focus;
      if (kind === 'unavailable') {
        searchUnavailable = true;
        setUnavailable(true);
        setState({ phase: 'idle', results: [], message: '', query: '' });
      } else {
        setState({ phase: 'failed', results: [], message: out.warning, query });
      }
      announce(out.status);
    }
  };

  const pick = (place) => {
    seq.current += 1;
    focusNext.current = 'change';
    setState({ phase: 'idle', results: [], message: '', query: '' });
    clearTimeout(announceTimer.current);
    setStatus(`장소를 골랐어요: ${place.name}`);
    setJustPicked(place.name);
    setRequery(false);
    onChange(place);
  };

  const clear = () => {
    seq.current += 1;
    focusNext.current = 'find';
    setState({ phase: 'idle', results: [], message: '', query: '' });
    setStatus('고른 가게를 지웠어요.');
    setJustPicked('');
    setRequery(false);
    onChange(null);
  };

  const close = () => {
    seq.current += 1;
    focusNext.current = value ? 'change' : 'find';
    setRequery(false);
    setState({ phase: 'idle', results: [], message: '', query: '' });
  };

  /* 다시 찾기: 접어 둔 검색어 칸을 열고 거기로 포커스 */
  const reopen = () => {
    focusNext.current = 'query';
    setJustPicked('');
    setRequery(true);
  };

  const open = state.phase === 'results' || searching;
  const warning = state.phase === 'failed' && !!state.message;

  return (
    <div className="place-picker" role="group" aria-labelledby={`${idBase}-place-label`}>
      <span className="place-title" id={`${idBase}-place-label`}>지도 장소 (선택)</span>
      {!unavailable && (!value || requery) && (
        <div className="place-query">
          <label className="field-label" htmlFor={`${idBase}-place-query-input`}>검색어</label>
          <input id={`${idBase}-place-query-input`} ref={queryInputRef} className="input" value={edited ?? storeName} maxLength={PLACE_QUERY_MAX}
                 autoComplete="off" enterKeyHint="search" aria-invalid={warning ? 'true' : undefined}
                 aria-describedby={[value ? null : `${idBase}-place-hint`, warning ? warnId : null].filter(Boolean).join(' ') || undefined}
                 onChange={(e) => setEdited(e.target.value)}
                 onBlur={(e) => { if (e.target.value === '') setEdited(null); }}
                 onKeyDown={(e) => { if (e.key === 'Enter') { e.preventDefault(); search(); } }} />
        </div>
      )}
      {value ? (
        <>
          {justPicked === value.name && <p className="muted small place-picked">장소를 골랐어요: {justPicked}</p>}
          <PlaceCard place={value} />
          <div className="place-actions">
            {!unavailable && !requery && (
              <button type="button" ref={changeRef} className="btn btn-secondary btn-small" onClick={reopen}>다시 찾기</button>
            )}
            {!unavailable && requery && (
              <button type="button" ref={findRef} className="btn btn-secondary btn-small" aria-disabled={searching ? 'true' : undefined} onClick={search}>
                {searching ? '찾는 중…' : '네이버에서 찾기'}
              </button>
            )}
            {!unavailable && requery && !open && (
              <button type="button" className="btn btn-secondary btn-small" onClick={close}>취소</button>
            )}
            <button type="button" ref={clearRef} className="btn btn-secondary btn-small" onClick={clear}>지우기</button>
          </div>
        </>
      ) : unavailable ? (
        <p className="muted small">{SEARCH_UNAVAILABLE_TEXT}</p>
      ) : (
        <div className="place-actions">
          <button type="button" ref={findRef} className="btn btn-secondary" aria-disabled={searching ? 'true' : undefined} aria-describedby={`${idBase}-place-hint`} onClick={search}>
            {searching ? '찾는 중…' : '네이버에서 찾기'}
          </button>
          <span className="muted small" id={`${idBase}-place-hint`}>처음엔 가게 이름이에요. 동네·지점명으로 바꿔 찾을 수 있고, 고르면 초안 끝에 지도가 붙어요.</span>
        </div>
      )}
      {warning && <p className="inline-warning" id={warnId}><span aria-hidden="true">! </span>{state.message}</p>}
      {open && (
        <div className="place-results">
          {searching ? <p className="muted small">네이버에서 찾는 중…</p> : state.results.length === 0 ? (
            <p className="muted small">{NO_RESULTS_TEXT}</p>
          ) : (
            <>
            <p className="muted small" id={`${idBase}-place-query`}>‘{state.query}’(으)로 찾은 결과</p>
            <ul className="place-result-list" aria-labelledby={`${idBase}-place-query`}>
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
            </>
          )}
          {!searching && <button type="button" className="btn btn-small btn-secondary" onClick={close}>닫기</button>}
        </div>
      )}
      <p className="visually-hidden" role="status" aria-live="polite">{status}</p>
    </div>
  );
}
