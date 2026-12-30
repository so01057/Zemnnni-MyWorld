import { useEffect, useMemo, useRef, useState } from 'react';
import ReactDatePicker, { registerLocale } from 'react-datepicker';
import { ko, enUS, ja, zhCN } from 'date-fns/locale';
import SegmentedDateInput from './SegmentedDateInput.jsx';
import { calendarReturnFocus, followCalendarDay, isCalendarEscape, isHeldPick } from './calendarEscape.js';
import { DATE_PICKER_LABELS_BY_LOCALE, TIME_LIST_FORMAT, datePickerLabels, formatSelectedAnnouncement, formatYearMonth } from './datePickerLabels.js';
import { SAME_DAY_PICK_PROPS, createSelectedAnnouncer } from './selectedAnnouncer.js';
import 'react-datepicker/dist/react-datepicker.css';
import './datepicker.css';

/* 지원 로케일 등록 — 필요한 언어권이 늘어나면 이 목록과 아래 맵들, datePickerLabels.js의 DATE_PICKER_LABELS_BY_LOCALE에 추가하면 됨 */
const LOCALE_OBJECTS = { ko, en: enUS, ja, zh: zhCN };
Object.entries(LOCALE_OBJECTS).forEach(([code, obj]) => registerLocale(code, obj));

const SUPPORTED_LOCALES = Object.keys(LOCALE_OBJECTS);

/* 브라우저 지역설정(navigator.language)을 등록된 로케일 코드로 매핑, 미지원 언어는 en으로 폴백 */
function resolveLocale(explicit) {
  if (explicit && SUPPORTED_LOCALES.includes(explicit)) return explicit;
  const nav = typeof navigator !== 'undefined' ? navigator.language : 'ko';
  const lang = (nav || 'ko').toLowerCase().split('-')[0];
  return SUPPORTED_LOCALES.includes(lang) ? lang : 'en';
}

const FORMAT_BY_MODE = {
  date: 'yyyy-MM-dd',
  datetime: 'yyyy-MM-dd HH:mm',
};

/* 달 넘김 알림. react-datepicker 달력도 같은 알림(.react-datepicker__aria-live)을 그리지만
   "11월 2026"처럼 월·연 순서가 고정이고 바꿀 prop이 없다. 그 알림은 datepicker.css에서 숨기고,
   달을 넘긴 뒤에만 로케일 어순의 연월(formatYearMonth)을 읽힌다. 처음 열 때는 비워 두는 것도 원래 동작과 같다 */
function MonthLiveRegion({ text }) {
  const openedWith = useRef(text);
  const [moved, setMoved] = useState(false);
  useEffect(() => {
    if (text !== openedWith.current) setMoved(true);
  }, [text]);
  return (
    <span role="status" aria-live="polite" className="myworld-datepicker-live">
      {moved ? text : ''}
    </span>
  );
}

/* 날짜를 고른 뒤의 알림. react-datepicker도 입력칸 옆에 같은 알림(.react-datepicker__aria-live)을 그리지만
   "Selected date:" 앞말이 영어로 고정이고 바꿀 prop이 없다. 그 알림은 datepicker.css에서 숨기고,
   달력에서 고른 뒤에만 로케일 문구(formatSelectedAnnouncement)를 채운다. 처음 그릴 때는 비어 있다.
   글자를 바꾸는 규칙(같은 날짜 다시 읽기, 조각 입력 뒤 비우기)은 useSelectedAnnouncement에 있다 */
function SelectedLiveRegion({ text }) {
  return (
    <span role="status" aria-live="polite" className="myworld-datepicker-live">
      {text}
    </span>
  );
}

/* 선택 알림 글자와 그 글자를 바꾸는 announce·clear. 규칙은 selectedAnnouncer.js에 있다 */
function useSelectedAnnouncement() {
  const [text, setText] = useState('');
  const announcerRef = useRef(null);
  if (!announcerRef.current) announcerRef.current = createSelectedAnnouncer(setText);
  useEffect(() => () => announcerRef.current.dispose(), []);
  return [text, announcerRef.current];
}

const TIME_CAPTION_BY_LOCALE = { ko: '시간', ja: '時間', zh: '时间', en: 'Time' };

/* 달력 팝업 바깥 div(role="dialog")의 이름. react-datepicker CalendarContainer는 "Choose Date and Time"을
   고정으로 붙이고 바꿀 prop이 없어서, 같은 div를 로케일 이름으로 그리는 컨테이너를 calendarContainer로 넘긴다.
   렌더마다 새 컴포넌트를 만들면 달력이 다시 마운트되므로 로케일마다 한 번만 만든다 */
const CALENDAR_CONTAINER_BY_LOCALE = Object.fromEntries(
  Object.entries(DATE_PICKER_LABELS_BY_LOCALE).map(([code, labels]) => {
    function LocalizedCalendarContainer({ className, children, showTime = false }) {
      const boxRef = useRef(null);
      const openedRef = useRef(false);
      useEffect(() => {
        followCalendarDay(boxRef.current, !openedRef.current);
        openedRef.current = true;
      });
      /* 포털이어도 React 이벤트는 감싼 모달까지 올라간다. 모달의 Tab 가두기가 달력 안의 포커스를 가져가지 않게 여기서 멈춘다 */
      const keepTab = (e) => { if (e.key === 'Tab') e.stopPropagation(); };
      return (
        <div ref={boxRef} onKeyDown={keepTab} className={className} role="dialog" aria-label={showTime ? labels.dialogDateTime : labels.dialogDate} aria-modal="true">
          {children}
        </div>
      );
    }
    return [code, LocalizedCalendarContainer];
  }),
);

/* 화살표를 react-datepicker 기본 폰트/테두리 트릭 대신 SVG로 그려 기기·폰트에 상관없이 동일하게 렌더링 */
function ChevronIcon({ direction = 'left' }) {
  const points = direction === 'left' ? '15 18 9 12 15 6' : '9 18 15 12 9 6';
  return (
    <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.4" strokeLinecap="round" strokeLinejoin="round">
      <polyline points={points} />
    </svg>
  );
}

/**
 * myworld 공통 DatePicker.
 *
 * Props:
 *   mode             — 'date'(날짜만) | 'datetime'(날짜+시간). 기본 'date'
 *   selected          — 선택된 Date 객체 (또는 null)
 *   onChange          — (date: Date | null) => void. 조각을 모두 지우면 null을 받는다. 값이 꼭 있어야 하는 칸은 null을 무시하면
 *                       칸을 떠날 때 조각이 selected로 되돌아온다
 *   onIncomplete      — () => void. 조각을 덜 적은 상태(없는 날짜 포함)가 될 때마다 불린다. 넘기면 덜 적은 채 떠나도 되돌리지
 *                       않으므로, 부모가 덜 적었다고 알리고 그동안 저장을 막는다. 넘기지 않으면 떠날 때 selected로 되돌린다
 *   locale            — 'ko' | 'en' | 'ja' | 'zh' (생략 시 navigator.language로 자동 판별)
 *   minDate / maxDate — 선택 가능 범위 제한
 *   timeIntervals     — datetime 모드에서 시간 목록 간격(분), 기본 30
 *   disabled          — 비활성화 여부
 *   className         — 입력창에 추가할 클래스 (기본 form-input과 함께 적용)
 *   withPortal        — true면 document.body에 포탈로 렌더링 (모달 내부 사용 시 잘림 방지, 기본 true)
 *   id                — 첫 조각(연도) input의 id. <label htmlFor>로 이어 붙일 때 쓴다
 *   aria-invalid      — 모든 조각 input에 붙는다. 오류가 있으면 'true'
 *   aria-describedby  — 모든 조각 input에 붙는다. 오류·도움 문구의 id
 *   aria-labelledby   — 칸 제목(<label id>)의 id. 조각을 감싼 div가 이 이름의 role="group"이 된다
 *   aria-label        — 칸 제목 글자. 보이는 제목이 없을 때 aria-labelledby 대신 쓴다
 *   (id·aria-invalid·aria-describedby·aria-labelledby는 customInput이 아니라 ReactDatePicker의
 *    id·ariaInvalid·ariaDescribedBy·ariaLabelledBy로 넘긴다. react-datepicker가 customInput을 복제하며
 *    이 이름들을 자기 값으로 덮어쓰기 때문이다. aria-label은 덮어쓰지 않아 customInput에 바로 넘긴다)
 *
 * 달력 안팎의 접근성 이름(달력 열기 버튼, 조각 이름, 달력 dialog, 이전·다음 달, 날짜 칸)은 모두 locale을 따른다.
 * 달력을 열면 포커스가 고른 날짜(없으면 오늘)로 간다. 화살표로 날짜, PageUp·PageDown으로 달을 옮기고 Enter나 Space로 고른다.
 * 고르거나 Escape를 누르거나 바깥을 눌러 달력이 닫히면 포커스는 달력을 연 자리(달력 버튼)로 돌아온다.
 */
export default function DatePicker({
  mode = 'date',
  selected,
  onChange,
  locale,
  minDate,
  maxDate,
  timeIntervals = 30,
  disabled,
  className = '',
  withPortal = true,
  id,
  'aria-invalid': ariaInvalid,
  'aria-describedby': ariaDescribedBy,
  'aria-labelledby': ariaLabelledBy,
  'aria-label': ariaLabel,
  onCalendarOpen,
  onCalendarClose,
  onIncomplete,
  ...rest
}) {
  const resolvedLocale = useMemo(() => resolveLocale(locale), [locale]);
  const labels = datePickerLabels(resolvedLocale);
  const isDatetime = mode === 'datetime';
  const pickerRef = useRef(null);
  const containerRef = useRef(null);
  const openerRef = useRef(null);
  const [open, setOpen] = useState(false);
  const [picks, setPicks] = useState(0);
  const [announcement, announcer] = useSelectedAnnouncement();

  const handlePick = (date, event) => {
    announcer.announce(formatSelectedAnnouncement(date, resolvedLocale, isDatetime));
    onChange?.(date, event);
    setPicks((n) => n + 1);
  };

  /* 포커스가 칸(달력 버튼)에 있든 portal 달력 안에 있든 Escape를 먼저 받아 닫는다.
     capture 단계에서 전파를 멈춰 감싼 모달이 같은 Escape로 함께 닫히지 않게 한다 */
  useEffect(() => {
    if (!open) return undefined;
    const onKeyDown = (event) => {
      const escape = isCalendarEscape(event, true);
      if (!escape && !isHeldPick(event)) return;
      event.preventDefault();
      event.stopPropagation();
      if (escape) pickerRef.current?.setOpen(false);
    };
    document.addEventListener('keydown', onKeyDown, true);
    return () => document.removeEventListener('keydown', onKeyDown, true);
  }, [open]);

  const handleCalendarOpen = () => {
    openerRef.current = typeof document !== 'undefined' ? document.activeElement : null;
    setOpen(true);
    onCalendarOpen?.();
  };
  /* 닫힌 달력에 있던 포커스는 body로 빠진다. 이미 다른 칸으로 옮겨 갔으면 빼앗지 않는다 */
  const handleCalendarClose = () => {
    setOpen(false);
    const active = document.activeElement;
    if (!active || active === document.body) calendarReturnFocus(openerRef.current, containerRef.current)?.focus({ preventScroll: true });
    onCalendarClose?.();
  };

  return (
    <>
      <ReactDatePicker
        selected={selected}
        onChange={handlePick}
        {...SAME_DAY_PICK_PROPS}
        locale={resolvedLocale}
        dateFormat={FORMAT_BY_MODE[isDatetime ? 'datetime' : 'date']}
        showTimeSelect={isDatetime}
        timeIntervals={timeIntervals}
        timeFormat={TIME_LIST_FORMAT}
        timeCaption={TIME_CAPTION_BY_LOCALE[resolvedLocale] ?? 'Time'}
        minDate={minDate}
        maxDate={maxDate}
        disabled={disabled}
        id={id}
        ariaInvalid={ariaInvalid}
        ariaDescribedBy={ariaDescribedBy}
        ariaLabelledBy={ariaLabelledBy}
        chooseDayAriaLabelPrefix={labels.chooseDay}
        disabledDayAriaLabelPrefix={labels.disabledDay}
        monthAriaLabelPrefix={labels.month}
        calendarContainer={CALENDAR_CONTAINER_BY_LOCALE[resolvedLocale]}
        ref={pickerRef}
        onCalendarOpen={handleCalendarOpen}
        onCalendarClose={handleCalendarClose}
        customInput={(
          <SegmentedDateInput
            mode={mode}
            selected={selected}
            onCommit={onChange}
            onEdit={announcer.clear}
            onIncomplete={onIncomplete}
            picks={picks}
            disabled={disabled}
            className={className}
            containerRef={containerRef}
            aria-label={ariaLabel}
            labels={labels}
          />
        )}
        calendarClassName="myworld-datepicker"
        popperClassName="myworld-datepicker-popper"
        withPortal={withPortal}
        portalId="myworld-datepicker-portal"
        shouldCloseOnSelect={!isDatetime}
        renderCustomHeader={({ date, decreaseMonth, increaseMonth, prevMonthButtonDisabled, nextMonthButtonDisabled }) => (
          <div className="myworld-datepicker-header">
            <MonthLiveRegion text={formatYearMonth(date, resolvedLocale)} />
            <button
              type="button"
              aria-label={labels.prev}
              className="react-datepicker__navigation react-datepicker__navigation--previous"
              onClick={decreaseMonth}
              disabled={prevMonthButtonDisabled}
            >
              <ChevronIcon direction="left" />
            </button>
            <span className="react-datepicker__current-month">{formatYearMonth(date, resolvedLocale)}</span>
            <button
              type="button"
              aria-label={labels.next}
              className="react-datepicker__navigation react-datepicker__navigation--next"
              onClick={increaseMonth}
              disabled={nextMonthButtonDisabled}
            >
              <ChevronIcon direction="right" />
            </button>
          </div>
        )}
        {...rest}
      />
      <SelectedLiveRegion text={announcement} />
    </>
  );
}
