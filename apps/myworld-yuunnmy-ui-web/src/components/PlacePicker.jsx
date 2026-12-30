/**
 * @파일명 : PlacePicker
 * @설명 : "장소 (선택)" 묶음. 장소는 "가게 이름이나 주소" 칸 하나로 네이버에서 찾아 넣는다(T-40do에서 직접 넣기를 없앴다).
 *        칸은 가게 이름을 따라가고, 사람이 고치면 그 값, 비우면 다시 가게 이름을 따라간다.
 *        글이 주소처럼 보이면 주소 검색(GET /places/address)부터, 아니면 네이버 지역 검색(GET /places)부터 부르고 결과가 없으면 다른 쪽을 부른다(place.js findPlaces, T-140b).
 *        가게 결과(이름·분류·도로명 주소)를 고르면 그대로 카드가 된다. 주소 결과(도로명·지번·건물 이름)를 고르면 이름은 가게 이름 칸의 값이고,
 *        이름이 없으면(vlog의 간 곳, 가게 이름을 아직 안 적은 때) 카드 안에서 이름만 적는다(place.js naming).
 *        주소로 찾은 카드와 예전에 직접 넣은 카드에는 "고치기"가 있고 이름만 바꾼다. 주소를 바꾸려면 "다시 찾기"다. 이때 사람이 붙인 이름은 남는다.
 *        고르면 "장소를 골랐어요: 이름"을 알리고 검색 칸을 접은 채 카드와 "다시 찾기"·"지우기"를 둔다. "다시 찾기"는 검색 칸을 다시 열고 포커스를 둔다.
 *        고른 알림은 알림 칸 하나가 카드 위에 보이면서 읽힌다(T-128d).
 *        빈 검색어 경고는 칸에 aria-describedby로 이어 준다.
 *        503 REVIEW030(이름 검색 키 없음)이면 주소로만, 503 REVIEW048(지도 키 없음)이면 이름으로만 찾는다. 둘 다 없으면 검색 칸 대신 까닭을 보인다.
 *        502 REVIEW031·429 REVIEW032·그 밖의 오류도 까닭을 보인다. 어느 때나 장소 없이 초안을 만들 수 있다.
 *        찾는 동안 버튼은 disabled 대신 aria-disabled로 막아 포커스를 지키고, 끝나면 알림 칸으로 읽힌 뒤 포커스를 남은 칸이나 버튼으로 돌린다.
 *        onRemove가 안내를 돌려주면 다음 장소가 올라온 것이라 "지우기"가 그 안내를 읽어 주고 포커스는 그 장소의 "지우기"로 간다(T-128c).
 *        listed면 vlog의 간 곳 한 칸이다(PlaceList). 제목과 지우기는 목록이 그린다.
 *        결과 글은 React 글로만 넣는다(태그가 있어도 글로 보인다). 지도 링크는 http·https일 때만 새 탭으로 연다. link가 없는 카드는 주소로 찾는 네이버 지도 주소를 건다(placeMapHref).
 */
import { forwardRef, useEffect, useId, useRef, useState } from 'react';
import {
  ADDRESS_QUERY_MAX, NAME_OFF_TEXT, PLACE_NAME_MAX, SEARCH_UNAVAILABLE_TEXT, addressPlace, findPlaces, isAddressPlace, isManualPlace, isRenamable,
  namingError, namingName, placeMapHref, placeQuery, placeToSave, placeView, queryLabel, renaming, searchHint, searchOutcome, shownAddress,
} from '../lib/place.js';

/* 서버에 검색 키가 없다는 답(이름 REVIEW030, 주소 REVIEW048)은 앱을 다시 열 때까지 기억해 그쪽을 다시 부르지 않는다 */
let searchOff = { name: false, address: false };

/* href는 지도 링크. 초안의 place 블록은 저장된 링크만 쓰고(view.href), 고른 장소 카드는 placeMapHref를 준다 */
export function PlaceCard({ place, className = '', tag = '', href = placeView(place)?.href }) {
  const view = placeView(place);
  if (!view) return null;
  return (
    <div className={`place-card ${className}`.trim()}>
      <span className="place-pin" aria-hidden="true">⌖</span>
      <div className="place-text">
        <b className="place-name">{view.name}</b>
        {tag && <span className="muted small">{tag}</span>}
        {view.category && <span className="muted small">{view.category}</span>}
        {view.address && <span className="place-address">{view.address}</span>}
        {href && (
          <a className="place-link" href={href} target="_blank" rel="noopener noreferrer">
            네이버 지도에서 보기<span className="visually-hidden"> (새 탭)</span>
          </a>
        )}
      </div>
    </div>
  );
}

const pickedText = (place) => `장소를 골랐어요: ${place.name}`;

const placeTag = (place) => (isManualPlace(place) ? '직접 넣음' : isAddressPlace(place) ? '네이버에서 찾음' : '');
const PickedCard = ({ place }) => <PlaceCard place={place} tag={placeTag(place)} href={placeMapHref(place)} />;

/* 주소 결과 한 줄: 도로명(없으면 지번), 지번, 건물 이름 */
const AddressResult = forwardRef(function AddressResult({ result, onPick }, ref) {
  const { roadAddress, address, building } = result;
  const main = roadAddress || address;
  const jibun = roadAddress ? address : '';
  return (
    <button type="button" ref={ref} className="place-result" aria-label={`${[main, jibun && `지번 ${jibun}`, building].filter(Boolean).join(', ')} 고르기`} onClick={onPick}>
      <span className="place-name">{main}</span>
      {jibun && <span className="place-address small">지번 {jibun}</span>}
      {building && <span className="muted small">{building}</span>}
    </button>
  );
});

/* 이름만 적는 카드. 주소는 읽기 글이다. 비운 채 떠나면 가게 이름을 다시 따라간다(따라갈 이름이 있을 때) */
function NamingCard({ id, naming, storeName, error, onName, onSubmit, onCancel }) {
  const name = namingName(naming, storeName);
  const follows = Boolean(storeName.trim());
  return (
    <div className="place-card">
      <span className="place-pin" aria-hidden="true">⌖</span>
      <div className="place-text place-naming">
        <div className="field">
          <label className="field-label" htmlFor={id}>장소 이름{follows ? '' : ' (필수)'}</label>
          <input id={id} className="input" value={name} autoComplete="off" enterKeyHint="done" required={!follows}
                 aria-invalid={error ? 'true' : undefined} aria-describedby={`${id}-${error ? 'error' : 'hint'} ${id}-address`}
                 onChange={(e) => onName(e.target.value)}
                 onBlur={(e) => { if (follows && e.target.value === '') onName(null); }}
                 onKeyDown={(e) => { if (e.key === 'Enter' && !e.nativeEvent.isComposing) { e.preventDefault(); onSubmit(); } }} />
          <div className="field-foot">
            {error ? <span className="field-error" id={`${id}-error`}><span aria-hidden="true">! </span>{error}</span>
              : <span className="field-hint" id={`${id}-hint`}>{follows ? '비우면 위의 가게 이름을 써요.' : ''}</span>}
            <span className="field-count" aria-hidden="true">{[...name].length}/{PLACE_NAME_MAX}</span>
          </div>
        </div>
        <span className="place-address" id={`${id}-address`}>{shownAddress(naming.place)}</span>
        <div className="place-actions">
          <button type="button" className="btn btn-secondary btn-small" onClick={onSubmit}>이 이름으로 넣기</button>
          <button type="button" className="btn btn-secondary btn-small" onClick={onCancel}>취소</button>
        </div>
      </div>
    </div>
  );
}

const IDLE = { phase: 'idle', results: [], way: 'name', message: '', query: '' };

/* slot은 { place, naming, query }(lib/vlog.js), onEdit은 그중 바뀐 place·naming만 받는다 */
export function PlacePicker({ idBase, reviews, storeName, slot, onEdit, readOnly, errors, onErrors, listed = false, autoFocus = false, onRemove, onQueryChange, say = null }) {
  const { place: value, naming } = slot;
  const [state, setState] = useState(IDLE); /* phase: idle | searching | results | failed. way: 결과가 가게인지 주소인지 */
  const [off, setOff] = useState(searchOff);
  const unavailable = off.name && off.address;
  const [status, setStatus] = useState('');
  const [edited, setEditedText] = useState(slot.query || null); /* 사람이 바꾼 검색어. null이면 가게 이름을 따라간다(칸을 떠나거나 찾을 때 비어 있으면 다시 null) */
  /* 고르지 않은 검색어가 있는지 폼도 안다(글 종류를 바꿔 이 칸이 빠질 때의 안내, vlog.js hasUnpickedQuery) */
  const setEdited = (text) => { setEditedText(text); onQueryChange?.(text ?? ''); };
  const [requery, setRequery] = useState(false); /* 장소를 고른 뒤 "다시 찾기"로 검색 칸을 다시 연 상태 */
  const warnId = useId();
  const seq = useRef(0);
  const announceTimer = useRef(null);
  const resultsRef = useRef(null);
  const focusNext = useRef(null); /* 다음에 그린 뒤 포커스를 둘 targets의 이름 */
  const targets = { query: useRef(null), find: useRef(null), again: useRef(null), edit: useRef(null), clear: useRef(null), result: useRef(null), reason: useRef(null) };
  const [removals, setRemovals] = useState(0); /* 다음 곳이 같은 값이어도 지운 뒤 포커스를 옮긴다 */
  const nameId = `${idBase}-placeName`;

  useEffect(() => {
    const want = focusNext.current;
    focusNext.current = null;
    if (want === 'name') document.getElementById(nameId)?.focus();
    else if (want) targets[want].current?.focus();
  }, [value, Boolean(naming), state.phase, unavailable, requery, removals]);

  /* 열린 결과가 아래 고정 바에 가려지지 않게 통째로(길면 첫 결과부터) 보인다 */
  useEffect(() => {
    if (state.phase === 'results') resultsRef.current?.scrollIntoView({ block: 'nearest' });
  }, [state.phase]);

  useEffect(() => () => clearTimeout(announceTimer.current), []);

  useEffect(() => {
    if (autoFocus) (targets.query.current ?? targets.reason.current)?.focus();
  }, []);

  /* 같은 글이 다시 와도 읽히도록 알림 칸을 비운 뒤 넣는다 */
  const announce = (text) => {
    clearTimeout(announceTimer.current);
    setStatus('');
    announceTimer.current = setTimeout(() => setStatus(text), 60);
  };

  /* 화면이 이 묶음 아래에 띄운 안내를 읽는다(글 종류를 바꾼 때, 저장된 장소 수가 바뀐 때). 새 say를 줄 때마다 한 번이고, 거두면 지운다 */
  useEffect(() => {
    if (!say) return undefined;
    announce(say.text);
    return () => setStatus((text) => (text === say.text ? '' : text));
  }, [say]);

  if (readOnly) {
    return value ? <PickedCard place={value} /> : null;
  }

  const searching = state.phase === 'searching';

  const search = async () => {
    if (searching) return;
    const query = placeQuery(edited || storeName);
    if (edited === '') setEdited(null);
    if (!query) {
      const out = searchOutcome({ kind: 'noQuery', off });
      setState({ ...IDLE, phase: 'failed', message: out.warning });
      announce(out.status);
      targets.query.current?.focus();
      return;
    }
    const mine = ++seq.current;
    clearTimeout(announceTimer.current);
    setStatus('');
    setState({ ...IDLE, phase: 'searching', query });
    const found = await findPlaces(query, reviews, searchOff, () => mine === seq.current);
    searchOff = { name: searchOff.name || found.off.name, address: searchOff.address || found.off.address };
    if (mine !== seq.current) return;
    setOff(searchOff);
    const out = searchOutcome(found);
    focusNext.current = out.focus;
    if (found.kind === 'unavailable') setState(IDLE);
    else if (found.kind === 'failed') setState({ ...IDLE, phase: 'failed', message: out.warning, query });
    else setState({ ...IDLE, phase: 'results', results: found.results ?? [], way: found.way, message: found.text ?? '', query });
    announce(out.status);
  };

  /* 검색 칸과 결과를 접는다. 늦게 온 답도 버린다 */
  const fold = (focus) => {
    seq.current += 1;
    focusNext.current = focus;
    setState(IDLE);
    setRequery(false);
  };

  const pick = (place) => {
    fold('again');
    clearTimeout(announceTimer.current);
    setStatus(pickedText(place));
    onEdit({ place, naming: null });
  };

  /* 주소로 고른 장소의 이름: 사람이 이름을 붙인 장소를 다시 찾은 것이면 그 이름, 아니면 가게 이름 칸의 값. 없으면 카드에서 묻는다 */
  const pickAddress = (result) => {
    const name = isRenamable(value) ? value.name : storeName.trim();
    if (name) { pick(addressPlace(result, name)); return; }
    fold('name');
    onEdit({ naming: { name: listed ? '' : null, place: addressPlace(result, '') } });
    announce('주소를 골랐어요. 장소 이름을 적어 주세요.');
  };

  const rename = () => {
    fold('name');
    setStatus('');
    onEdit({ naming: renaming(value) });
  };

  const submitName = () => {
    const wrong = namingError(naming, storeName);
    if (wrong) {
      onErrors((e) => ({ ...e, placeName: wrong }));
      document.getElementById(nameId)?.focus();
      return;
    }
    const place = placeToSave({ place: value, naming, storeName });
    focusNext.current = 'edit';
    announce(`장소를 넣었어요: ${place.name}`);
    onEdit({ place, naming: null });
  };

  const cancelName = () => {
    focusNext.current = value ? 'edit' : 'query';
    /* 네이버 가게를 바꾸다 그만두면 "고치기"가 없다 */
    if (value && !isRenamable(value)) focusNext.current = 'again';
    setStatus('');
    onEdit({ naming: null });
  };

  const clear = () => {
    const next = onRemove?.();
    fold(next ? 'clear' : unavailable ? 'reason' : 'query');
    setRemovals((n) => n + 1);
    if (next) {
      setEdited(null);
      announce(`장소를 지웠어요. ${next.text}`);
      return;
    }
    setStatus('장소를 지웠어요.');
    onEdit({ place: null, naming: null });
  };

  /* 다시 찾기: 접어 둔 검색 칸을 열고 거기로 포커스 */
  const reopen = () => {
    focusNext.current = 'query';
    setStatus('');
    setRequery(true);
  };

  const open = state.phase === 'results' || searching;
  const warning = state.phase === 'failed' && !!state.message;
  const showQuery = !unavailable && !naming && (!value || requery);
  const hintId = `${idBase}-place-hint`;

  return (
    <div className="place-picker" role="group" aria-labelledby={`${idBase}-place-label`}>
      {!listed && <span className="place-title" id={`${idBase}-place-label`}>장소 (선택)</span>}
      {unavailable && <p className="muted small place-notice" ref={targets.reason} tabIndex={-1}>{SEARCH_UNAVAILABLE_TEXT}</p>}
      {showQuery && (
        <div className="place-query">
          <label className="field-label" htmlFor={`${idBase}-place-query-input`}>{queryLabel(off)}</label>
          <input id={`${idBase}-place-query-input`} ref={targets.query} className="input" value={edited ?? storeName} maxLength={ADDRESS_QUERY_MAX}
                 autoComplete="off" enterKeyHint="search" aria-invalid={warning ? 'true' : undefined}
                 aria-describedby={[value ? null : hintId, warning ? warnId : null].filter(Boolean).join(' ') || undefined}
                 onChange={(e) => setEdited(e.target.value)}
                 onBlur={(e) => { if (e.target.value === '') setEdited(null); }}
                 onKeyDown={(e) => { if (e.key === 'Enter') { e.preventDefault(); search(); } }} />
        </div>
      )}
      {showQuery && off.name && <p className="muted small place-notice">{NAME_OFF_TEXT}</p>}
      {/* 알림 칸 하나. 장소를 고른 알림은 이 칸이 카드 위에 그대로 보인다(숨은 칸을 따로 두면 같은 글이 두 번 읽힌다, T-128d) */}
      <p className={value && !naming && status === pickedText(value) ? 'muted small place-picked' : 'visually-hidden'} role="status" aria-live="polite">{status}</p>
      {naming ? (
        <NamingCard id={nameId} naming={naming} storeName={storeName} error={errors.placeName}
                    onName={(name) => onEdit({ naming: { ...naming, name } })} onSubmit={submitName} onCancel={cancelName} />
      ) : value && <PickedCard place={value} />}
      {(showQuery || value || naming) && (
        <div className="place-actions">
          {showQuery && (
            <button type="button" ref={targets.find} className={`btn btn-secondary${value ? ' btn-small' : ''}`} aria-disabled={searching ? 'true' : undefined}
                    aria-describedby={value ? undefined : hintId} onClick={search}>
              {searching ? '찾는 중…' : '네이버에서 찾기'}
            </button>
          )}
          {showQuery && !value && <span className="muted small keep-words" id={`${idBase}-place-hint`}>{searchHint(off, listed)}</span>}
          {showQuery && value && !open && <button type="button" className="btn btn-secondary btn-small" onClick={() => fold('again')}>취소</button>}
          {value && !naming && !requery && !unavailable && <button type="button" ref={targets.again} className="btn btn-secondary btn-small" onClick={reopen}>다시 찾기</button>}
          {isRenamable(value) && !naming && <button type="button" ref={targets.edit} className="btn btn-secondary btn-small" onClick={rename}>고치기</button>}
          {!listed && (value || naming) && <button type="button" ref={targets.clear} className="btn btn-text btn-small" onClick={clear}>지우기</button>}
        </div>
      )}
      {showQuery && warning && <p className="inline-warning" id={warnId}><span aria-hidden="true">! </span>{state.message}</p>}
      {showQuery && open && (
        <div className="place-results" ref={resultsRef}>
          {searching ? <p className="muted small">네이버에서 찾는 중…</p> : state.results.length === 0 ? <p className="muted small place-notice">{state.message}</p> : (
            <>
              <p className="muted small" id={`${idBase}-place-query`}>‘{state.query}’(으)로 찾은 결과</p>
              <ul className="place-result-list" aria-labelledby={`${idBase}-place-query`}>
                {state.results.map((r, i) => {
                  const ref = i === 0 ? targets.result : undefined;
                  if (state.way === 'address') return <li key={i}><AddressResult ref={ref} result={r} onPick={() => pickAddress(r)} /></li>;
                  const view = placeView(r);
                  return (
                    <li key={i}>
                      <button type="button" ref={ref} className="place-result"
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
          {!searching && <button type="button" className="btn btn-small btn-secondary" onClick={() => fold(value ? 'again' : 'find')}>닫기</button>}
        </div>
      )}
    </div>
  );
}
