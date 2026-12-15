/*
 * DatePicker 안팎의 접근성 이름 — 스크린 리더가 화면 언어로 읽도록 로케일마다 고른다.
 *   prev·next        달력 머리의 이전·다음 달 버튼
 *   openCalendar     조각 옆 달력 열기 버튼
 *   dialogDate·dialogDateTime  달력 팝업(role="dialog") 이름. react-datepicker 기본은 "Choose Date"·"Choose Date and Time"
 *   chooseDay·disabledDay      날짜 칸 이름 앞말(react-datepicker chooseDayAriaLabelPrefix·disabledDayAriaLabelPrefix)
 *   month            날짜 목록(role="listbox") 이름 앞말(react-datepicker monthAriaLabelPrefix)
 *   selected         날짜를 고른 뒤 읽히는 알림의 앞말(formatSelectedAnnouncement)
 *   segments         연·월·일·시·분 조각 input 이름
 */
export const DATE_PICKER_LABELS_BY_LOCALE = {
  ko: {
    prev: '이전 달',
    next: '다음 달',
    openCalendar: '달력 열기',
    dialogDate: '날짜 선택',
    dialogDateTime: '날짜와 시간 선택',
    chooseDay: '선택',
    disabledDay: '선택 불가',
    month: '달력',
    selected: '선택한 날짜',
    segments: { y: '연도', mo: '월', d: '일', h: '시', mi: '분' },
  },
  en: {
    prev: 'Previous month',
    next: 'Next month',
    openCalendar: 'Open calendar',
    dialogDate: 'Choose Date',
    dialogDateTime: 'Choose Date and Time',
    chooseDay: 'Choose',
    disabledDay: 'Not available',
    month: 'Month',
    selected: 'Selected date',
    segments: { y: 'Year', mo: 'Month', d: 'Day', h: 'Hour', mi: 'Minute' },
  },
  ja: {
    prev: '前の月',
    next: '次の月',
    openCalendar: 'カレンダーを開く',
    dialogDate: '日付を選択',
    dialogDateTime: '日付と時刻を選択',
    chooseDay: '選択',
    disabledDay: '選択不可',
    month: 'カレンダー',
    selected: '選択した日付',
    segments: { y: '年', mo: '月', d: '日', h: '時', mi: '分' },
  },
  zh: {
    prev: '上个月',
    next: '下个月',
    openCalendar: '打开日历',
    dialogDate: '选择日期',
    dialogDateTime: '选择日期和时间',
    chooseDay: '选择',
    disabledDay: '不可选',
    month: '日历',
    selected: '已选日期',
    segments: { y: '年', mo: '月', d: '日', h: '时', mi: '分' },
  },
};

/* 달력 시간 목록의 글자 형식(date-fns). 기본값 'p'는 로케일마다 12·24시간제가 달라(en 3:00 PM, ko 15:00)
   시 조각(0~23)과 선택 알림(hourCycle h23)에 맞춰 24시간제로 고정한다 */
export const TIME_LIST_FORMAT = 'HH:mm';

export function datePickerLabels(localeCode) {
  return DATE_PICKER_LABELS_BY_LOCALE[localeCode] ?? DATE_PICKER_LABELS_BY_LOCALE.en;
}

/* 달력 머리와 달 넘김 알림의 연월 글자. 어순은 Intl이 로케일마다 정한다
   (ko 2026년 11월, en November 2026, ja·zh 2026年11月). 없는 로케일은 en이다 */
export function formatYearMonth(date, localeCode) {
  const locale = DATE_PICKER_LABELS_BY_LOCALE[localeCode] ? localeCode : 'en';
  return new Intl.DateTimeFormat(locale, { year: 'numeric', month: 'long' }).format(date);
}

/* 날짜를 고른 뒤 읽히는 알림 글자(ko 선택한 날짜: 2026년 11월 15일). withTime이면 시각까지 붙인다
   (ko 2026년 11월 15일 15:00). 시각은 시간 목록(TIME_LIST_FORMAT)·시 조각과 같은 24시간제(hourCycle h23)다.
   날짜와 시각의 어순은 Intl이 로케일마다 정한다. 빈 값이면 빈 글자다 */
export function formatSelectedAnnouncement(date, localeCode, withTime = false) {
  if (!(date instanceof Date) || Number.isNaN(date.getTime())) return '';
  const locale = DATE_PICKER_LABELS_BY_LOCALE[localeCode] ? localeCode : 'en';
  const options = { year: 'numeric', month: 'long', day: 'numeric' };
  if (withTime) Object.assign(options, { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });
  const text = new Intl.DateTimeFormat(locale, options).format(date);
  return `${DATE_PICKER_LABELS_BY_LOCALE[locale].selected}: ${text}`;
}
