import { forwardRef, useEffect, useRef, useState } from 'react';
import { datePickerLabels } from './datePickerLabels.js';
import { groupAria, segmentAria } from './segmentAria.js';
import { segmentsFromDate, showsValue, valueOfSegments } from './segmentValue.js';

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
 * onCommit은 다 찬 날짜면 Date, 조각을 모두 지웠으면 null을 받는다. 덜 적은 채(또는 없는 날짜인 채) 칸을 떠나거나
 * Enter를 누르면 조각을 selected로 되돌린다. onIncomplete를 넘긴 칸은 되돌리지 않고, 덜 적은 상태가 될 때마다 그 함수를 부른다.
 * picks는 달력에서 고른 횟수다. 같은 날짜를 다시 골라도 조각을 selected로 맞춘다.
 */
const SegmentedDateInput = forwardRef(function SegmentedDateInput(
  {
    mode = 'date', selected, onCommit, onEdit, onIncomplete, picks = 0, onClick, disabled, className = '', id, containerRef, labels = datePickerLabels('ko'),
    'aria-invalid': ariaInvalid, 'aria-describedby': ariaDescribedBy, 'aria-labelledby': ariaLabelledBy, 'aria-label': ariaLabel,
  },
  ref
) {
  const isDatetime = mode === 'datetime';
  const [seg, setSeg] = useState(() => segmentsFromDate(selected));
  const refs = { y: useRef(null), mo: useRef(null), d: useRef(null), h: useRef(null), mi: useRef(null) };

  /* 값이 바뀌거나 달력에서 고르면 조각도 맞춘다. 부모가 다시 그리며 같은 날짜를 새 Date로 넘겨도 적던 조각은 그대로 둔다 */
  const selectedTime = selected ? selected.getTime() : null;
  useEffect(() => {
    setSeg(segmentsFromDate(selected));
  }, [selectedTime, picks]);

  const revertible = () => !onIncomplete && !showsValue(seg, selected, isDatetime);
  const revert = () => setSeg(segmentsFromDate(selected));

  const update = (key, raw, maxLen, nextKey) => {
    const digits = raw.replace(/\D/g, '').slice(0, maxLen);
    const next = { ...seg, [key]: digits };
    setSeg(next);
    if (digits === seg[key]) return;
    onEdit?.();
    if (digits.length === maxLen && nextKey && refs[nextKey].current) {
      refs[nextKey].current.focus();
      refs[nextKey].current.select();
    }
    const value = valueOfSegments(next, isDatetime);
    if (value === undefined) onIncomplete?.();
    else onCommit?.(value);
  };

  const handleKeyDown = (prevKey) => (e) => {
    const input = e.currentTarget;
    if (e.key === 'Backspace' && !input.value && prevKey && refs[prevKey].current) {
      refs[prevKey].current.focus();
    }
    /* 덜 적은 채 Enter로 폼을 보내면 화면과 다른 옛 값이 간다. 보내지 않고 되돌려 보인다 */
    if (e.key === 'Enter' && revertible()) {
      e.preventDefault();
      revert();
      setTimeout(() => input.select());
    }
  };

  /* 마우스를 떼면 브라우저가 포커스 때 고른 글자를 푼다(WebKit은 늘, 다른 브라우저는 이미 포커스가 있던 조각에서). 찬 조각은
     maxLength에 걸려 새 숫자가 들어가지 않으므로 고른 채로 둔다. 끌어서 일부만 고른 것은 건드리지 않는다 */
  const keepFullSelected = (e) => {
    const input = e.currentTarget;
    const picked = input.selectionEnd - input.selectionStart;
    if (input.value.length < input.maxLength || (picked > 0 && picked < input.value.length)) return;
    e.preventDefault();
    input.select();
  };

  /* 조각 사이를 옮기거나 다른 창에 다녀오는 것은(activeElement가 남는다) 떠난 것이 아니다 */
  const handleBlur = (e) => {
    const box = e.currentTarget;
    if (box.contains(e.relatedTarget) || box.contains(document.activeElement)) return;
    if (revertible()) revert();
  };

  /* Safari는 버튼을 눌러도 포커스를 주지 않는다. 달력을 닫을 때 여기로 돌아오도록 먼저 준다 */
  const handleCalendarClick = (e) => {
    e.currentTarget.focus();
    onClick?.(e);
  };

  /* 달력에서 Enter를 누르고 있으면 닫힌 뒤 이 버튼이 이어받아 달력을 다시 연다 */
  const ignoreHeldKey = (e) => {
    if (e.repeat && (e.key === 'Enter' || e.key === ' ')) e.preventDefault();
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
    onKeyDown: handleKeyDown(prevKey),
    onMouseUp: keepFullSelected,
    onFocus: (e) => e.target.select(),
  });

  return (
    <div ref={setContainer} onBlur={handleBlur} {...groupAria({ ariaLabelledBy, ariaLabel })} className={`myworld-segmented-date ${className}`.trim()}>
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
      <button type="button" className="myworld-seg-calendar-btn" onClick={handleCalendarClick} onKeyDown={ignoreHeldKey} disabled={disabled} aria-label={labels.openCalendar}>
        <CalendarIcon />
      </button>
    </div>
  );
});

export default SegmentedDateInput;
