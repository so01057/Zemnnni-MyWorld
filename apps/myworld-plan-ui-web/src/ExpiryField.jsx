/**
 * @작성자 : zemnnni
 * @파일명 : ExpiryField
 * @작성일 : 2026-12-26
 * @설명 : 기프티콘의 만료일 칸(선택). 공통 날짜 칸은 다 채웠을 때만 값을 알리므로, 비웠는지와 덜 적었는지를 조각 글자에서 읽어 함께 알린다.
 *        덜 적은 채 칸을 떠나면 까닭을 보인다. 보내는 쪽은 state가 'partial'이면 보내지 않는다.
 *
 * Props:
 *   id, label            칸 묶음의 id와 이름
 *   day, state           'YYYY-MM-DD'나 null, 'empty' | 'full' | 'partial'
 *   onChange(day, state)
 */
import { useId, useMemo, useState } from 'react';
import { DatePicker } from '@myworld/ui-common';
import AlbumWarning from './AlbumWarning.jsx';
import { datePartsState } from './gifticon.js';
import { dayKeyOf, dayToDate } from './weekLayout.js';

export default function ExpiryField({ id, label, day, state, disabled, onChange }) {
  const messageId = useId();
  const [left, setLeft] = useState(false);
  const [round, setRound] = useState(0); /* 덜 적은 조각은 값이 없어 selected로 지울 수 없다. 칸을 새로 그려 지운다 */
  /* selected가 새 객체면 날짜 칸이 치던 조각을 다시 채운다 */
  const date = useMemo(() => (day ? dayToDate(day) : null), [day]);
  const warned = left && state === 'partial';

  const onInput = (e) => {
    const next = datePartsState([...e.currentTarget.querySelectorAll('.myworld-seg')].map((el) => el.value.replace(/\D/g, '')));
    /* 다 채운 날짜는 날짜 칸의 onChange가 알린다 */
    if (next !== 'full') onChange(next === 'empty' ? null : day, next);
  };
  const clear = () => {
    if (disabled || state === 'empty') return;
    setRound((n) => n + 1);
    onChange(null, 'empty');
  };
  return (
    <div id={id} className="gifticon-expiry-field" onInput={onInput} onFocus={() => setLeft(false)} onBlur={(e) => { if (!e.currentTarget.contains(e.relatedTarget)) setLeft(true); }}>
      <div className="gifticon-expiry-row">
        <DatePicker
          key={round} mode="date" aria-label={label} aria-invalid={warned ? 'true' : undefined} aria-describedby={warned ? messageId : undefined}
          selected={date} disabled={disabled} onChange={(d) => d && onChange(dayKeyOf(d), 'full')}
        />
        <button type="button" className="btn-ghost" aria-label={`${label} 비우기`} aria-disabled={disabled || state === 'empty'} onClick={clear}>비우기</button>
      </div>
      {warned && <AlbumWarning className="album-upload-warning" id={messageId}>만료일을 끝까지 적거나 비워 주세요.</AlbumWarning>}
    </div>
  );
}
