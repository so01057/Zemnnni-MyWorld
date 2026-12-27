/**
 * @파일명 : PlaceList
 * @설명 : vlog의 "간 곳 (선택)"(T-128b). 장소를 하나씩 더하고(최대 10곳) 위·아래 단추로 순서를 바꾸고 지운다.
 *        칸마다 맛집 리뷰와 같은 장소 고르기(PlacePicker: 검색, 직접 넣기)를 쓰고, 고른 카드·적은 글·되돌리기는 칸마다 따로다.
 *        옮기거나 지운 뒤 포커스는 같은 장소의 단추(지웠으면 이웃 장소, 없으면 "장소 더하기")로 가고, 결과는 알림 칸으로 읽힌다.
 *        확정 뒤에는 카드만 간 순서대로 보인다.
 */
import { useEffect, useRef, useState } from 'react';
import { PLACES_MAX, moveSlot, newSlot, slotField, slotName } from '../lib/vlog.js';
import { PlacePicker } from './PlacePicker.jsx';

export function PlaceList({ idBase, reviews, slots, onEdit, onSlotMode, onSlotQuery, errors, onErrors, readOnly, say = null }) {
  const listRef = useRef(null);
  const addRef = useRef(null);
  const focusNext = useRef(null); /* { key, what } 또는 'add' */
  const [added, setAdded] = useState(null); /* 방금 더한 칸. 열리면 그 칸의 첫 입력으로 포커스 */
  const [status, setStatus] = useState('');

  useEffect(() => {
    const want = focusNext.current;
    focusNext.current = null;
    if (!want) return;
    const item = want === 'add' ? null : listRef.current?.querySelector(`[data-place-key="${want.key}"]`);
    const button = item?.querySelector(`[data-focus="${want.what}"]:not([disabled])`) ?? item?.querySelector('.place-item-actions button:not([disabled])');
    (button ?? addRef.current)?.focus();
  }, [slots]);

  /* 글 종류를 바꿔 이 목록이 막 그려졌으면 알림 칸이 빈 채로 놓인 뒤에 넣어야 읽힌다. 거두면 지운다 */
  useEffect(() => {
    if (!say) return undefined;
    const timer = setTimeout(() => setStatus(say.text), 60);
    return () => { clearTimeout(timer); setStatus((text) => (text === say.text ? '' : text)); };
  }, [say]);

  if (readOnly) {
    if (slots.length === 0) return <p className="muted">적은 장소가 없어요.</p>;
    return (
      <ol className="place-list" aria-labelledby={`${idBase}-places-label`}>
        {slots.map((slot) => <li key={slot.key}><PlacePicker idBase={`${idBase}-places-${slot.key}`} value={slot.place} manual={slot.manualPlace} errors={{}} listed readOnly /></li>)}
      </ol>
    );
  }

  const change = (key, patch) => onEdit((list) => list.map((slot) => (slot.key === key ? { ...slot, ...patch } : slot)));
  const label = (slot, i) => (slotName(slot) ? `${i + 1}번째 장소 ${slotName(slot)}` : `${i + 1}번째 장소`);
  const dropPlacesError = () => onErrors(({ places, ...rest }) => rest);

  const add = () => {
    const slot = newSlot();
    setAdded(slot.key);
    setStatus('');
    onEdit((list) => [...list, slot]);
  };
  const move = (i, delta) => {
    focusNext.current = { key: slots[i].key, what: delta < 0 ? 'up' : 'down' };
    onEdit((list) => moveSlot(list, i, delta));
    dropPlacesError();
    setStatus(`${label(slots[i], i)}을(를) ${i + delta + 1}번째로 옮겼어요.`);
  };
  const remove = (i) => {
    const neighbour = slots[i + 1] ?? slots[i - 1];
    focusNext.current = neighbour ? { key: neighbour.key, what: 'remove' } : 'add';
    onEdit((list) => list.filter((slot) => slot.key !== slots[i].key));
    onErrors(({ places, ...rest }) => Object.fromEntries(Object.entries(rest).filter(([k]) => !k.startsWith(slotField(slots[i], '')))));
    setStatus(`${label(slots[i], i)}을(를) 지웠어요.`);
  };

  /* 칸 하나의 오류는 PlacePicker가 아는 이름(placeName, placeAddress)으로 바꿔 넘긴다 */
  const slotErrors = (slot) => ({ placeName: errors[slotField(slot, 'placeName')], placeAddress: errors[slotField(slot, 'placeAddress')] });
  const editSlotErrors = (slot) => (update) => onErrors(({ places, ...all }) => {
    const { [slotField(slot, 'placeName')]: placeName, [slotField(slot, 'placeAddress')]: placeAddress, ...rest } = all;
    const next = update({ placeName, placeAddress });
    if (next.placeName) rest[slotField(slot, 'placeName')] = next.placeName;
    if (next.placeAddress) rest[slotField(slot, 'placeAddress')] = next.placeAddress;
    return rest;
  });

  return (
    <div className="places" id={`${idBase}-places`} tabIndex={-1} role="group" aria-labelledby={`${idBase}-places-label`}
         aria-describedby={`${idBase}-places-lead${errors.places ? ` ${idBase}-places-error` : ''}`}>
      {slots.length > 0 && (
        <ol className="place-list" ref={listRef}>
          {slots.map((slot, i) => {
            const id = `${idBase}-places-${slot.key}`;
            return (
              <li key={slot.key} data-place-key={slot.key}>
                <div className="place-item-head">
                  <span className="place-title" id={`${id}-place-label`}>{i + 1}번째 장소</span>
                  <div className="place-item-actions">
                    <button type="button" className="btn btn-icon" data-focus="up" disabled={i === 0} aria-label={`${label(slot, i)} 위로`} onClick={() => move(i, -1)}>↑</button>
                    <button type="button" className="btn btn-icon" data-focus="down" disabled={i === slots.length - 1} aria-label={`${label(slot, i)} 아래로`} onClick={() => move(i, 1)}>↓</button>
                    <button type="button" className="btn btn-icon btn-danger-text" data-focus="remove" aria-label={`${label(slot, i)} 지우기`} onClick={() => remove(i)}>✕</button>
                  </div>
                </div>
                <PlacePicker idBase={id} reviews={reviews} storeName="" listed autoFocus={added === slot.key}
                             value={slot.place} onChange={(place) => change(slot.key, { place })}
                             mode={slot.mode} onModeChange={(mode) => onSlotMode(slot.key, mode)}
                             query={slot.query} onQueryChange={(query) => onSlotQuery(slot.key, query)}
                             manual={slot.manualPlace} onManualChange={(manualPlace) => change(slot.key, { manualPlace })}
                             errors={slotErrors(slot)} onErrors={editSlotErrors(slot)} />
              </li>
            );
          })}
        </ol>
      )}
      {errors.places && <p className="field-error" id={`${idBase}-places-error`} role="alert"><span aria-hidden="true">! </span>{errors.places}</p>}
      <div className="points-foot">
        <button type="button" className="btn btn-secondary" ref={addRef} disabled={slots.length >= PLACES_MAX} onClick={add}>+ 장소 더하기</button>
        <span className="muted small">{slots.length}/{PLACES_MAX}곳</span>
      </div>
      <p className="visually-hidden" role="status">{status}</p>
    </div>
  );
}
