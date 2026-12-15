import { forwardRef, useEffect, useRef, useState } from 'react';
import { pad2 } from './format/date.js';
import { datePickerLabels } from './datePickerLabels.js';
import { groupAria, segmentAria } from './segmentAria.js';

function CalendarIcon() {
  return (
    <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <rect x="3" y="4" width="18" height="18" rx="2" />
      <line x1="16" y1="2" x2="16" y2="6" />
      <line x1="8" y1="2" x2="8" y2="6" />
      <line x1="3" y1="10" x2="21" y2="10" />
    </svg>
  );
}

const daysInMonth = (y, m) => new Date(y, m, 0).getDate(); /* m: 1-12 */

function segmentsFromDate(date) {
  if (!date) return { y: '', mo: '', d: '', h: '', mi: '' };
  return {
    y: String(date.getFullYear()),
    mo: pad2(date.getMonth() + 1),
    d: pad2(date.getDate()),
    h: pad2(date.getHours()),
    mi: pad2(date.getMinutes()),
  };
}

/**
 * 캘린더 팝업(react-datepicker)의 customInput으로 쓰이는 연-월-일 [시:분] 세그먼트 직접입력 UI.
 * 자유 텍스트 파싱(react-datepicker 기본)은 형식이 조금만 어긋나도 깨지기 쉬워서,
 * 칸별로 숫자만 받아 자동으로 다음 칸으로 넘어가는 방식으로 대체.
 * 옆의 달력 아이콘을 누르면 기존 팝업 캘린더가 그대로 열림(react-datepicker가 onClick을 주입).
 * id, aria-invalid, aria-describedby는 react-datepicker가 자기 id·ariaInvalid·ariaDescribedBy prop으로 주입한다.
 * id는 연도 조각에, aria 두 속성은 모든 조각에 붙인다(segmentAria). 조각 이름과 달력 버튼 이름은 labels(DatePicker가
 * datePickerLabels(locale)로 골라 넘김)를 따르고, 없으면 ko 이름이다.
 * aria-labelledby(react-datepicker의 ariaLabelledBy가 주입)나 aria-label(DatePicker가 직접 넘김)을 받으면
 * 감싸는 div가 칸 제목으로 이름 붙은 group이 된다(groupAria). containerRef는 DatePicker가 Escape 뒤 포커스를 돌릴 때 쓴다.
 * onEdit은 조각 글자가 바뀔 때마다(값이 다 차지 않았거나 지워져도) 불린다. DatePicker가 이전 선택 알림을 비울 때 쓴다.
 */
const SegmentedDateInput = forwardRef(function SegmentedDateInput(
  {
    mode = 'date', selected, onCommit, onEdit, onClick, disabled, className = '', id, containerRef, labels = datePickerLabels('ko'),
    'aria-invalid': ariaInvalid, 'aria-describedby': ariaDescribedBy, 'aria-labelledby': ariaLabelledBy, 'aria-label': ariaLabel,
  },
  ref
) {
  const isDatetime = mode === 'datetime';
  const [seg, setSeg] = useState(() => segmentsFromDate(selected));
  const refs = { y: useRef(null), mo: useRef(null), d: useRef(null), h: useRef(null), mi: useRef(null) };

  /* 팝업에서 날짜를 클릭해 selected가 바뀌면 세그먼트도 동기화 */
  useEffect(() => {
    setSeg(segmentsFromDate(selected));
  }, [selected]);

  /* 각 자리가 "완전히" 채워졌을 때만 커밋 — 첫 자리만 입력된 상태에서 섣불리
     확정하면(예: "1" → 1일) 다음 자리 입력 도중 부모 재렌더로 값이 꼬인다 */
  const tryCommit = (next) => {
    const { y, mo, d, h, mi } = next;
    if (y.length !== 4 || mo.length !== 2 || d.length !== 2) return;
    const year = Number(y), month = Number(mo), day = Number(d);
    if (month < 1 || month > 12) return;
    const maxDay = daysInMonth(year, month);
    if (day < 1 || day > maxDay) return;
    if (isDatetime) {
      if (h.length !== 2 || mi.length !== 2) return;
      const hour = Number(h), minute = Number(mi);
      if (hour > 23 || minute > 59) return;
      onCommit(new Date(year, month - 1, day, hour, minute));
    } else {
      onCommit(new Date(year, month - 1, day));
    }
  };

  const update = (key, raw, maxLen, nextKey) => {
    const digits = raw.replace(/\D/g, '').slice(0, maxLen);
    const next = { ...seg, [key]: digits };
    setSeg(next);
    if (digits !== seg[key]) onEdit?.();
    if (digits.length === maxLen && nextKey && refs[nextKey].current) {
      refs[nextKey].current.focus();
      refs[nextKey].current.select();
    }
    tryCommit(next);
  };

  const handleBackspace = (key, prevKey) => (e) => {
    if (e.key === 'Backspace' && !e.currentTarget.value && prevKey && refs[prevKey].current) {
      refs[prevKey].current.focus();
    }
  };

  const setContainer = (el) => {
    if (typeof ref === 'function') ref(el);
    else if (ref) ref.current = el;
    if (containerRef) containerRef.current = el;
  };

  const segProps = (key, maxLen, nextKey, prevKey) => ({
    ...segmentAria(key, { id, ariaInvalid, ariaDescribedBy, names: labels.segments }),
    ref: refs[key],
    value: seg[key],
    disabled,
    inputMode: 'numeric',
    autoComplete: 'off',
    onChange: (e) => update(key, e.target.value, maxLen, nextKey),
    onKeyDown: handleBackspace(key, prevKey),
    onFocus: (e) => e.target.select(),
  });

  return (
    <div ref={setContainer} {...groupAria({ ariaLabelledBy, ariaLabel })} className={`myworld-segmented-date ${className}`.trim()}>
      <input {...segProps('y', 4, 'mo', null)} className="myworld-seg myworld-seg--year" placeholder="YYYY" maxLength={4} />
      <span className="myworld-seg-sep">-</span>
      <input {...segProps('mo', 2, 'd', 'y')} className="myworld-seg" placeholder="MM" maxLength={2} />
      <span className="myworld-seg-sep">-</span>
      <input {...segProps('d', 2, isDatetime ? 'h' : null, 'mo')} className="myworld-seg" placeholder="DD" maxLength={2} />
      {isDatetime && (
        <>
          <span className="myworld-seg-sep myworld-seg-sep--wide" />
          <input {...segProps('h', 2, 'mi', 'd')} className="myworld-seg" placeholder="HH" maxLength={2} />
          <span className="myworld-seg-sep">:</span>
          <input {...segProps('mi', 2, null, 'h')} className="myworld-seg" placeholder="mm" maxLength={2} />
        </>
      )}
      <button type="button" className="myworld-seg-calendar-btn" onClick={onClick} disabled={disabled} tabIndex={-1} aria-label={labels.openCalendar}>
        <CalendarIcon />
      </button>
    </div>
  );
});

export default SegmentedDateInput;
