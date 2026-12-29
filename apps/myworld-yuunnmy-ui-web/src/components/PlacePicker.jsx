/**
 * @파일명 : PlacePicker
 * @설명 : "장소 (선택)" 묶음. "검색해서 고르기"(처음 값)와 "직접 넣기" 두 길이 있다(SegmentedControl).
 *        직접 넣기는 가게 이름(고치기 전까지 가게 이름을 따라간다)·주소를 적고 "이 주소로 넣기"를 누른다(Enter도 같다). 저장은 화면에 보이는 것을 넣는다
 *        (place.js usesManualText). 네이버 지도 "공유" 글을 주소 칸에 붙여 넣으면 이름·주소·링크로 나누고
 *        그 사실을 칸 아래에 보인다. 담은 링크는 "지도 링크 빼기"로 뺀다(포커스는 주소 칸). 이름 칸의 Enter는 주소가 비었으면 주소 칸으로 옮기기만 한다.
 *        나누지 못한 공유 글이 주소 칸에 들어가면 주소만 남기라고 알린다. 카드와 칸이 함께 보이거나 검색 길에서 적은 글이 저장될 때는
 *        무엇이 저장되는지 한 줄로 보인다(place.js placeSaveNotice). 검색 길에서 지우면 적은 글은 저장에 쓰지 않는다.
 *        직접 넣은 카드는 "직접 넣음", 네이버에서 찾았지만 분류와 링크가 없는 카드(주소로 찾은 것)는 "네이버에서 찾음"과 "고치기"·"지우기"를 둔다. 주소로 찾지 못했거나 검색이 실패하면 곁에 직접 넣기 단추가 있다.
 *        주소로 찾은 장소의 주소를 고쳐 좌표가 비면(place.js dropsSpot) 주소 칸 아래에 알리고, 넣은 뒤에는 카드 곁에 남긴다(isLostPlace).
 *        두 곳 모두 "다시 찾기"가 있고(결과에서 고르면 이름은 두고 주소와 좌표만 바뀐다), 읽어 주기는 입력이 멈춘 뒤 한 번이다.
 *        주소 검색을 쓸 수 없으면 "다시 찾기"를 숨기고 안내의 끝 문장이 바뀐다. "고치기" 중에 다른 장소를 고르면 고치던 이름과 주소는 버린다(manualAfterPlaceChange).
 *        아래는 검색 길. "가게 이름이나 주소" 칸(가게 이름을 따라가고, 사람이 고치면 그 값, 비우면 다시 가게 이름을 따라간다) 하나로 찾는다(T-140b).
 *        글이 주소처럼 보이면 주소 검색(GET /places/address)부터, 아니면 네이버 지역 검색(GET /places)부터 부르고 결과가 없으면 다른 쪽을 부른다(place.js findPlaces).
 *        주소 결과는 도로명·지번·건물 이름을 보이고, 고르면 이름은 가게 이름 칸의 값이다. 이름이 없으면(vlog의 간 곳) 직접 넣기 칸을 주소가 채워진 채 열어 이름만 묻는다.
 *        가게 결과 5개(이름·분류·도로명 주소) 중 하나를 고르면 "장소를 골랐어요: 이름"을 알리고(aria-live)
 *        검색어 칸을 접은 채 카드(이름·주소·"네이버 지도에서 보기")와 "다시 찾기"·"지우기"를 둔다. "다시 찾기"는 검색어 칸을 다시 열고 포커스를 둔다.
 *        고른 알림은 알림 칸 하나가 카드 위에 보이면서 읽힌다(T-128d).
 *        빈 검색어 경고는 칸에 aria-describedby로 이어 준다.
 *        503 REVIEW030(이름 검색 키 없음)이면 주소로만, 503 REVIEW048(지도 키 없음)이면 이름으로만 찾고, 둘 다 없으면 직접 넣기만 보인다. 502 REVIEW031·429 REVIEW032·그 밖의 오류면 다시 찾으라고 안내한다(둘 다 장소 없이도 저장된다).
 *        찾는 동안 버튼은 disabled 대신 aria-disabled로 막아 포커스를 지키고, 끝나면 알림 칸으로 읽힌 뒤 포커스를 남은 버튼·주소 칸으로 돌린다.
 *        이름을 바꿔 지도 링크가 빠졌거나 공유 글이 적은 칸을 바꿨으면 안내 곁에 "지도 링크 되돌리기"나 "붙여 넣기 전으로"를 둔다(place.js undoManualPlace, T-128b).
 *        onRemove가 안내를 돌려주면 다음 장소가 올라온 것이라 "지우기"가 그 안내를 읽어 주고 포커스는 그 장소의 "지우기"로 간다(T-128c).
 *        올라온 곳(raised)이 카드 없이 아직 넣지 않은 글뿐이어도 "지우기"를 둔다.
 *        listed면 vlog의 간 곳 한 칸이다(PlaceList). 제목과 지우기는 목록이 그리고, 장소를 고르면 카드만 남기고 접는다("바꾸기"·"고치기"로 편다).
 *        결과 글은 React 글로만 넣는다(태그가 있어도 글로 보인다). 지도 링크는 http·https일 때만 새 탭으로 연다. link가 없는 카드는 주소로 찾는 네이버 지도 주소를 건다(placeMapHref).
 */
import { forwardRef, useEffect, useId, useRef, useState } from 'react';
import { SegmentedControl } from '@myworld/ui-common';
import {
  ADDRESS_QUERY_MAX, LINK_REMOVED_TEXT, spotDroppingText, spotLostText, dropsSpot, isLostPlace, settledManual, NAME_OFF_TEXT, PLACE_ADDRESS_MAX, PLACE_NAME_MAX, SEARCH_UNAVAILABLE_TEXT, UNSPLIT_TEXT, addressPlace, editManualPlace, emptyManualPlace, findPlaces,
  isAddressPlace, isEditablePlace, isManualPlace, isUnsplitShare, manualFromAddress, placeMapHref,
  manualAfterPlaceChange, manualLink, placeSaveNotice,
  joinLines, manualFromPlace, manualNotice, manualPlaceErrors, manualPlaceName, manualPlaceValue, nameEnterAction, parseShareText, placeQuery, placeView, queryLabel, searchHint, searchOutcome,
  LINK_RESTORED_TEXT, NAME_LINK_LOST_TEXT, PASTE_UNDONE_TEXT, undoManualPlace, usesManualText,
} from '../lib/place.js';
import { PLACE_WHAT } from '../lib/vlog.js';

/* 맛집 리뷰는 위의 가게 이름을 따라가고, vlog의 간 곳은 따라갈 이름이 없다 */
const STORE_TEXTS = { what: '가게 이름', name: '장소 가게 이름', nameHint: '처음엔 위의 가게 이름이에요.' };
const LISTED_TEXTS = { what: PLACE_WHAT, name: '장소 이름 (필수)', nameHint: '' };

const PLACE_MODES = [{ value: 'search', label: '검색해서 고르기' }, { value: 'manual', label: '직접 넣기' }];

/* 서버에 검색 키가 없다는 답(이름 REVIEW030, 주소 REVIEW048)은 앱을 다시 열 때까지 기억해 그쪽을 다시 부르지 않는다 */
let searchOff = { name: false, address: false };

const FIELD_FOCUS = { address: 'placeAddress', name: 'placeName' };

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

function ManualField({ id, label, error, hint, count, limit, notes = [], ...input }) {
  return (
    <div className="field">
      <label className="field-label" htmlFor={id}>{label}</label>
      <input id={id} className="input" autoComplete="off" aria-invalid={error ? 'true' : undefined}
             aria-describedby={[error ? `${id}-error` : hint && `${id}-hint`, ...notes].filter(Boolean).join(' ') || undefined} {...input} />
      <div className="field-foot">
        {error ? <span className="field-error" id={`${id}-error`}><span aria-hidden="true">! </span>{error}</span> : <span className="field-hint" id={`${id}-hint`}>{hint}</span>}
        <span className="field-count" aria-hidden="true">{count}/{limit}</span>
      </div>
    </div>
  );
}

const IDLE = { phase: 'idle', results: [], way: 'name', message: '', manual: false, query: '' };

export function PlacePicker({ idBase, reviews, storeName, value, onChange, readOnly, mode, onModeChange, manual, onManualChange, errors, onErrors, listed = false, autoFocus = false, onRemove, raised = false, query = '', onQueryChange, say = null }) {
  const texts = listed ? LISTED_TEXTS : STORE_TEXTS;
  const [state, setState] = useState(IDLE); /* phase: idle | searching | results | failed. way: 결과가 가게인지 주소인지, manual: 빈 결과 곁에 직접 넣기 단추를 둘지 */
  const [off, setOff] = useState(searchOff);
  const unavailable = off.name && off.address;
  const [status, setStatus] = useState('');
  const [edited, setEditedText] = useState(query || null); /* 사람이 바꾼 검색어. null이면 가게 이름을 따라간다(칸을 떠나거나 찾을 때 비어 있으면 다시 null) */
  /* 고르지 않은 검색어가 있는지 폼도 안다(글 종류를 바꿔 이 칸이 빠질 때의 안내, vlog.js hasUnpickedQuery) */
  const setEdited = (text) => { setEditedText(text); onQueryChange?.(text ?? ''); };
  const [requery, setRequery] = useState(false); /* 장소를 고른 뒤 "다시 찾기"로 검색어 칸을 다시 연 상태 */
  const [expanded, setExpanded] = useState(false); /* listed: 고른 장소를 바꾸려고 편 상태 */
  const warnId = useId();
  const queryInputRef = useRef(null);
  const seq = useRef(0);
  const findRef = useRef(null);
  const changeRef = useRef(null);
  const clearRef = useRef(null);
  const announceTimer = useRef(null);
  const firstResultRef = useRef(null);
  const resultsRef = useRef(null);
  const focusNext = useRef(null);
  const editRef = useRef(null);
  const [removals, setRemovals] = useState(0); /* 카드 없는 곳을 지우면 value가 그대로라 포커스를 이것으로 옮긴다 */
  const modeRef = useRef(mode);
  modeRef.current = mode;

  useEffect(() => {
    const want = focusNext.current;
    focusNext.current = null;
    if (want === 'change') (changeRef.current ?? findRef.current)?.focus();
    else if (want === 'query') queryInputRef.current?.focus();
    else if (want === 'find') findRef.current?.focus();
    else if (want === 'clear') clearRef.current?.focus();
    else if (want === 'result') firstResultRef.current?.focus();
    else if (want === 'edit') editRef.current?.focus();
    else if (want) document.getElementById(`${idBase}-${FIELD_FOCUS[want]}`)?.focus();
  }, [value, state.phase, unavailable, requery, mode, manual.editing, expanded, removals, idBase]);

  /* 열린 결과가 아래 고정 바에 가려지지 않게 통째로(길면 첫 결과부터) 보인다 */
  useEffect(() => {
    if (state.phase === 'results') resultsRef.current?.scrollIntoView({ block: 'nearest' });
  }, [state.phase]);

  useEffect(() => () => clearTimeout(announceTimer.current), []);

  /* 검색을 쓸 수 없으면 보이는 길은 직접 넣기뿐이다. 저장도 그 길로 본다 */
  useEffect(() => {
    if (unavailable && !readOnly && mode !== 'manual') onModeChange('manual');
  }, [unavailable, readOnly, mode, onModeChange]);

  useEffect(() => {
    if (autoFocus) (queryInputRef.current ?? document.getElementById(`${idBase}-placeName`))?.focus();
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

  /* 이름(또는 이름이 따라가는 가게 이름)을 바꿔 링크가 빠진 그때 한 번 읽어 준다 */
  const linkLost = manual.undo?.kind === 'name';
  useEffect(() => {
    if (linkLost && !readOnly && (unavailable || modeRef.current === 'manual')) announce(NAME_LINK_LOST_TEXT);
  }, [linkLost]);

  /* 좌표가 빠진다는 알림은 입력이 멈춘 뒤 한 번만 읽는다. 좌표가 돌아왔다가 다시 빠지면 다시 읽는다 */
  const dropping = dropsSpot(manual);
  const dropSpoken = useRef(false);
  useEffect(() => {
    if (!dropping) dropSpoken.current = false;
    if (!dropping || dropSpoken.current || readOnly || modeRef.current !== 'manual') return undefined;
    const timer = setTimeout(() => { dropSpoken.current = true; announce(spotDroppingText(off.address)); }, 1200);
    return () => clearTimeout(timer);
  }, [dropping, manual.address, off.address]);

  /* 좌표가 빠진 장소를 다시 찾을 때 검색 칸은 고친 주소로 채운다(앞서 적은 검색어는 버린다). 주소 검색을 쓸 수 없으면 채우지 않는다 */
  const lost = isLostPlace(value, manual);
  const queryDefault = lost && !off.address ? value.roadAddress : storeName;
  useEffect(() => {
    if (lost && !off.address && edited !== null) setEdited(null);
  }, [lost]);

  /* "다시 찾기"로 채운 고친 주소는 주소 검색이 꺼진 것을 알게 되면 거둔다. 가게 이름 칸에 남기지 않는다 */
  const filled = useRef(null);
  useEffect(() => {
    if (off.address && filled.current !== null && edited === filled.current) setEdited(null);
  }, [off.address]);

  if (readOnly) {
    return value ? <PickedCard place={value} /> : null;
  }

  const searching = state.phase === 'searching';
  const way = unavailable ? 'manual' : mode;
  const manualValue = isManualPlace(value);
  const editable = isEditablePlace(value);
  const folded = listed && Boolean(value) && !expanded && !manual.editing && !usesManualText({ place: value, manualPlace: manual }, way);
  const manualOpen = !folded && way === 'manual' && (!value || !editable || manual.editing);

  const clearFieldErrors = () => onErrors(({ placeName, placeAddress, ...rest }) => rest);
  const resetManual = () => {
    onManualChange(lost ? { ...emptyManualPlace(), lost: manual.lost } : emptyManualPlace());
    clearFieldErrors();
  };
  /* 장소를 새로 고르거나 지운 뒤의 칸 */
  const settleManual = (cleared) => {
    onManualChange(manualAfterPlaceChange(manual, { cleared, mode: way }));
    clearFieldErrors();
  };

  /* 칸을 고치면 앞의 알림은 맞지 않을 수 있어 비운다. 방금 붙여 넣어 곧 읽힐 알림은 둔다 */
  const typeManual = (change) => {
    const next = editManualPlace(manual, change, storeName);
    if (!linkLost || next.undo?.kind !== 'name') setStatus('');
    onManualChange(next);
    /* 바르게 채운 칸의 오류만 지운다 */
    const found = manualPlaceErrors(next, storeName, texts.what);
    onErrors(({ placeName, placeAddress, ...rest }) => ({
      ...rest,
      ...(placeName && found.placeName ? { placeName: found.placeName } : {}),
      ...(placeAddress && found.placeAddress ? { placeAddress: found.placeAddress } : {}),
    }));
    return next;
  };

  const undo = () => {
    const byName = linkLost;
    onManualChange(undoManualPlace(manual, storeName));
    clearFieldErrors();
    announce(byName ? LINK_RESTORED_TEXT : PASTE_UNDONE_TEXT);
    document.getElementById(byName ? nameId : addressId)?.focus();
  };

  /* 길을 바꾸면 무엇이 저장되는지도 읽어 준다(알릴 것이 없으면 앞의 알림을 비운다) */
  const changeMode = (next) => {
    onModeChange(next);
    announce(placeSaveNotice({ place: value, manualPlace: manual, storeName }, next));
  };

  const goManual = () => {
    focusNext.current = 'address';
    setExpanded(true);
    if (value && editable && !manual.editing) onManualChange({ ...manualFromPlace(value, storeName), ...(lost && { lost: manual.lost }) });
    onModeChange('manual');
  };

  /* 고칠 수 없는 카드(네이버 가게)를 바꾸다 그만두면 검색 길로 돌아간다. "다시 찾기"가 그 길에만 있어 포커스가 갈 곳이 된다 */
  const cancelEdit = () => {
    focusNext.current = editable ? 'edit' : 'change';
    setExpanded(false);
    resetManual();
    if (!listed && !editable && !unavailable) onModeChange('search');
  };

  const submitManual = () => {
    const found = manualPlaceErrors(manual, storeName, texts.what);
    if (Object.keys(found).length) {
      onErrors((e) => ({ ...e, placeName: found.placeName, placeAddress: found.placeAddress }));
      document.getElementById(`${idBase}-${found.placeName ? 'placeName' : 'placeAddress'}`)?.focus();
      return;
    }
    const place = manualPlaceValue(manual, storeName);
    focusNext.current = 'edit';
    setExpanded(false);
    setRequery(false);
    const settled = settledManual(manual, value, place);
    announce([`장소를 넣었어요: ${place.name}`, settled.lost && spotLostText(off.address)].filter(Boolean).join('. '));
    onChange(place);
    onManualChange(settled);
    clearFieldErrors();
  };

  const onEnter = (e) => {
    if (e.key !== 'Enter' || e.nativeEvent.isComposing) return;
    e.preventDefault();
    submitManual();
  };

  const onNameEnter = (e) => {
    if (e.key !== 'Enter' || e.nativeEvent.isComposing) return;
    e.preventDefault();
    if (nameEnterAction(manual) === 'submit') submitManual();
    else document.getElementById(addressId)?.focus();
  };

  const removeLink = () => {
    typeManual({ link: '' });
    announce(LINK_REMOVED_TEXT);
    document.getElementById(addressId)?.focus();
  };

  /* 여러 줄 붙여넣기: 공유 글이면 나눠 넣고, 아니면 줄을 이어 커서 자리에 넣는다. 못 나눈 공유 글은 한 줄이어도 알린다 */
  const onPasteAddress = (e) => {
    const text = e.clipboardData?.getData('text') ?? '';
    if (!/[\r\n\u2028]/.test(text.trim())) {
      if (isUnsplitShare(text)) announce(UNSPLIT_TEXT);
      return;
    }
    e.preventDefault();
    const share = parseShareText(text);
    if (share) {
      announce(manualNotice(typeManual(share), storeName));
      return;
    }
    const { value: now, selectionStart, selectionEnd } = e.target;
    typeManual({ address: now.slice(0, selectionStart) + joinLines(text) + now.slice(selectionEnd) });
    if (isUnsplitShare(text)) announce(UNSPLIT_TEXT);
  };

  const search = async () => {
    if (searching) return;
    const query = placeQuery(edited ? edited : queryDefault);
    if (edited === '') setEdited(null);
    if (!query) {
      const out = searchOutcome({ kind: 'noQuery', off });
      setState({ ...IDLE, phase: 'failed', message: out.warning });
      announce(out.status);
      queryInputRef.current?.focus();
      return;
    }
    const mine = ++seq.current;
    const hasPlace = Boolean(value);
    clearTimeout(announceTimer.current);
    setStatus('');
    setState({ ...IDLE, phase: 'searching', query });
    const found = await findPlaces(query, reviews, searchOff, () => mine === seq.current);
    searchOff = { name: searchOff.name || found.off.name, address: searchOff.address || found.off.address };
    if (mine !== seq.current) return;
    setOff(searchOff);
    const out = searchOutcome(found, hasPlace);
    focusNext.current = modeRef.current === 'search' ? out.focus : null;
    if (found.kind === 'unavailable') setState(IDLE);
    else if (found.kind === 'failed') setState({ ...IDLE, phase: 'failed', message: out.warning, query });
    else setState({ ...IDLE, phase: 'results', results: found.results ?? [], way: found.way, message: found.text ?? '', manual: Boolean(found.manual), query });
    announce(out.status);
  };

  const pick = (place) => {
    seq.current += 1;
    focusNext.current = 'change';
    setState(IDLE);
    clearTimeout(announceTimer.current);
    setStatus(pickedText(place));
    setRequery(false);
    setExpanded(false);
    onChange(place);
    settleManual(false);
  };

  /*
   * 주소를 고르면 이름은 가게 이름 칸의 값(간 곳은 적어 둔 장소 이름)이다. 없으면 주소를 채운 직접 넣기 칸에서 이름만 묻는다.
   * 좌표가 빠진 장소를 다시 찾은 것이면 그 장소의 이름을 둔다
   */
  const pickAddress = (result) => {
    const kept = lost ? value.name : dropping ? manualPlaceName(manual, storeName).trim() : '';
    const name = kept || String(storeName).trim() || (listed ? (manual.name ?? '').trim() : '');
    if (name) {
      pick(addressPlace(result, name));
      if (listed || kept) resetManual();
      return;
    }
    seq.current += 1;
    focusNext.current = 'name';
    setState(IDLE);
    setRequery(false);
    setExpanded(true);
    onManualChange(manualFromAddress(result, Boolean(value)));
    clearFieldErrors();
    onModeChange('manual');
    announce(`주소를 넣었어요. ${texts.what}을 적어 주세요.`);
  };

  const clear = () => {
    seq.current += 1;
    const next = onRemove?.();
    setRemovals((n) => n + 1);
    if (next) {
      focusNext.current = 'clear';
      setState(IDLE);
      setRequery(false);
      setEdited(null);
      clearFieldErrors();
      announce(`장소를 지웠어요. ${next.text}`);
      return;
    }
    focusNext.current = way === 'manual' ? 'address' : 'find';
    setState(IDLE);
    setStatus('장소를 지웠어요.');
    setRequery(false);
    onChange(null);
    /* 카드 없이 글뿐인 곳은 그 글이 곧 장소라 비운다 */
    if (value) settleManual(true);
    else resetManual();
  };

  const close = () => {
    seq.current += 1;
    focusNext.current = value ? 'change' : 'find';
    setExpanded(false);
    setRequery(false);
    setState(IDLE);
  };

  /* 다시 찾기: 접어 둔 검색어 칸을 열고 거기로 포커스 */
  const reopen = () => {
    focusNext.current = 'query';
    setStatus('');
    setRequery(true);
  };

  /* 접어 둔 장소를 다른 곳으로: 검색 길(쓸 수 없으면 직접 넣기)을 편다 */
  const replace = () => {
    if (unavailable) { goManual(); return; }
    setExpanded(true);
    reopen();
    if (mode !== 'search') onModeChange('search');
  };

  /* 좌표가 빠졌다는 알림 곁의 "다시 찾기". 넣기 전이면 검색 칸을 고친 주소로 채운다 */
  const findAgain = () => {
    if (!lost) {
      filled.current = manual.address.trim();
      setEdited(filled.current);
    }
    replace();
  };

  const open = state.phase === 'results' || searching;
  const warning = state.phase === 'failed' && !!state.message;
  const searchWay = way === 'search';
  const showQuery = !folded && searchWay && (!value || requery || manualValue);
  const nameId = `${idBase}-placeName`;
  const addressId = `${idBase}-placeAddress`;
  const manualName = manualPlaceName(manual, storeName);
  const notice = manualNotice(manual, storeName);
  const unsplit = isUnsplitShare(manual.address);
  const saveNotice = folded ? '' : placeSaveNotice({ place: value, manualPlace: manual, storeName }, way);
  const saveNoticeId = `${idBase}-place-save`;
  const unsplitId = `${idBase}-place-unsplit`;
  const droppingId = `${idBase}-place-dropping`;

  const findButton = (ref, className, describedBy) => (
    <button type="button" ref={ref} className={className} aria-disabled={searching ? 'true' : undefined} aria-describedby={describedBy} onClick={search}>
      {searching ? '찾는 중…' : '네이버에서 찾기'}
    </button>
  );

  const spotNotice = (text, id, withButton) => (
    <div className="place-spot">
      <p className="inline-warning place-notice" id={id}><span aria-hidden="true">! </span>{text}</p>
      {withButton && !off.address && <button type="button" className="btn btn-small btn-secondary" onClick={findAgain}>다시 찾기</button>}
    </div>
  );

  return (
    <div className="place-picker" role="group" aria-labelledby={`${idBase}-place-label`}>
      {!listed && <span className="place-title" id={`${idBase}-place-label`}>장소 (선택)</span>}
      {!folded && (unavailable
        ? <p className="muted small">{SEARCH_UNAVAILABLE_TEXT}</p>
        : <SegmentedControl options={PLACE_MODES} value={mode} onChange={changeMode} label="장소를 넣는 방법" stretch />)}
      {showQuery && (
        <div className="place-query">
          <label className="field-label" htmlFor={`${idBase}-place-query-input`}>{queryLabel(off)}</label>
          <input id={`${idBase}-place-query-input`} ref={queryInputRef} className="input" value={edited ?? queryDefault} maxLength={ADDRESS_QUERY_MAX}
                 autoComplete="off" enterKeyHint="search" aria-invalid={warning ? 'true' : undefined}
                 aria-describedby={[value ? null : `${idBase}-place-hint`, warning ? warnId : null, saveNotice ? saveNoticeId : null].filter(Boolean).join(' ') || undefined}
                 onChange={(e) => setEdited(e.target.value)}
                 onBlur={(e) => { if (e.target.value === '') setEdited(null); }}
                 onKeyDown={(e) => { if (e.key === 'Enter') { e.preventDefault(); search(); } }} />
        </div>
      )}
      {searchWay && off.name && !folded && <p className="muted small place-notice">{NAME_OFF_TEXT}</p>}
      {/* 알림 칸 하나. 장소를 고른 알림은 이 칸이 카드 위에 그대로 보인다(숨은 칸을 따로 두면 같은 글이 두 번 읽힌다, T-128d) */}
      <p className={value && status === pickedText(value) ? 'muted small place-picked' : 'visually-hidden'} role="status" aria-live="polite">{status}</p>
      {value ? (
        <>
          <PickedCard place={value} />
          <div className="place-actions">
            {folded && !manualValue && (
              <button type="button" ref={changeRef} className="btn btn-secondary btn-small" onClick={replace}>바꾸기</button>
            )}
            {!folded && searchWay && !manualValue && !requery && (
              <button type="button" ref={changeRef} className="btn btn-secondary btn-small" onClick={reopen}>다시 찾기</button>
            )}
            {!folded && searchWay && (requery || manualValue) && findButton(findRef, 'btn btn-secondary btn-small')}
            {searchWay && requery && !manualValue && !open && (
              <button type="button" className="btn btn-secondary btn-small" onClick={close}>취소</button>
            )}
            {editable && !manualOpen && (
              <button type="button" ref={editRef} className="btn btn-secondary btn-small" onClick={goManual}>고치기</button>
            )}
            {!listed && <button type="button" ref={clearRef} className="btn btn-text btn-small" onClick={clear}>지우기</button>}
          </div>
          {/* 검색 칸이 열려 있으면 위의 "네이버에서 찾기"가 그 단추다 */}
          {lost && !manual.editing && spotNotice(spotLostText(off.address), undefined, !(searchWay && !folded))}
        </>
      ) : searchWay && (
        <div className="place-actions">
          {findButton(findRef, 'btn btn-secondary', `${idBase}-place-hint`)}
          <span className="muted small keep-words" id={`${idBase}-place-hint`}>{searchHint(off, listed)}</span>
        </div>
      )}
      {!value && raised && (
        <div className="place-actions">
          <button type="button" ref={clearRef} className="btn btn-text btn-small" onClick={clear}>지우기</button>
        </div>
      )}
      {saveNotice && <p className="small place-notice place-save-notice" id={saveNoticeId}>{saveNotice}</p>}
      {manualOpen && (
        <div className="place-manual">
          <ManualField id={nameId} label={texts.name} error={errors.placeName} hint={manual.found && !manualName.trim() ? `이 주소의 ${texts.what}을 적어 주세요.` : texts.nameHint} value={manualName} limit={PLACE_NAME_MAX}
                       count={[...manualName].length} enterKeyHint="next" onKeyDown={onNameEnter}
                       onChange={(e) => typeManual({ name: e.target.value })}
                       onBlur={(e) => { if (e.target.value === '') typeManual({ name: null }); }} />
          <ManualField id={addressId} label="주소 (필수)" error={errors.placeAddress} hint="층·호는 이어 적어요. 네이버 지도의 공유 글을 붙여 넣어도 돼요."
                       placeholder="예: 가람시 새빛로 12, 2층" value={manual.address} limit={PLACE_ADDRESS_MAX} count={[...manual.address].length}
                       notes={[dropping && droppingId, unsplit && unsplitId, saveNotice && saveNoticeId]}
                       required enterKeyHint="done" onKeyDown={onEnter} onPaste={onPasteAddress}
                       onChange={(e) => typeManual({ address: e.target.value })} />
          {dropping && spotNotice(spotDroppingText(off.address), droppingId, true)}
          {unsplit && <p className="inline-warning place-notice" id={unsplitId}><span aria-hidden="true">! </span>{UNSPLIT_TEXT}</p>}
          {notice && <p className="muted small place-notice">{notice}</p>}
          {manual.undo && (
            <div className="place-actions">
              <button type="button" className="btn btn-small btn-secondary" onClick={undo}>{linkLost ? '지도 링크 되돌리기' : '붙여 넣기 전으로'}</button>
            </div>
          )}
          {manualLink(manual, storeName) && (
            <div className="place-actions">
              <button type="button" className="btn btn-small btn-secondary" onClick={removeLink}>지도 링크 빼기</button>
            </div>
          )}
          <div className="place-actions">
            <button type="button" className="btn btn-secondary" onClick={submitManual}>이 주소로 넣기</button>
            {(manual.editing || listed) && value && <button type="button" className="btn btn-secondary" onClick={cancelEdit}>취소</button>}
          </div>
        </div>
      )}
      {searchWay && warning && (
        <>
          <p className="inline-warning" id={warnId}><span aria-hidden="true">! </span>{state.message}</p>
          {state.query && <div className="place-actions"><button type="button" className="btn btn-small btn-secondary" onClick={goManual}>주소 직접 넣기</button></div>}
        </>
      )}
      {searchWay && open && (
        <div className="place-results" ref={resultsRef}>
          {searching ? <p className="muted small">네이버에서 찾는 중…</p> : state.results.length === 0 ? (
            <>
              {state.message !== NAME_OFF_TEXT && <p className="muted small place-notice">{state.message}</p>}
              {state.manual && <button type="button" className="btn btn-small btn-secondary" onClick={goManual}>주소 직접 넣기</button>}
            </>
          ) : (
            <>
            <p className="muted small" id={`${idBase}-place-query`}>‘{state.query}’(으)로 찾은 결과</p>
            <ul className="place-result-list" aria-labelledby={`${idBase}-place-query`}>
              {state.results.map((r, i) => {
                if (state.way === 'address') return <li key={i}><AddressResult ref={i === 0 ? firstResultRef : undefined} result={r} onPick={() => pickAddress(r)} /></li>;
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
            <button type="button" className="btn btn-small btn-secondary" onClick={goManual}>찾는 곳이 없어요. 직접 넣기</button>
            </>
          )}
          {!searching && <button type="button" className="btn btn-small btn-secondary" onClick={close}>닫기</button>}
        </div>
      )}
    </div>
  );
}
