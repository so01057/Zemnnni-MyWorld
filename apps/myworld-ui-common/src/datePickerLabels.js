/*
 * DatePicker 안팎의 접근성 이름 — 스크린 리더가 화면 언어로 읽도록 로케일마다 고른다.
 *   prev·next        달력 머리의 이전·다음 달 버튼
 *   openCalendar     조각 옆 달력 열기 버튼
 *   dialogDate·dialogDateTime  달력 팝업(role="dialog") 이름. react-datepicker 기본은 "Choose Date"·"Choose Date and Time"
 *   chooseDay·disabledDay      날짜 칸 이름 앞말(react-datepicker chooseDayAriaLabelPrefix·disabledDayAriaLabelPrefix)
 *   month            날짜 목록(role="listbox") 이름 앞말(react-datepicker monthAriaLabelPrefix)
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
    segments: { y: '年', mo: '月', d: '日', h: '时', mi: '分' },
  },
};

export function datePickerLabels(localeCode) {
  return DATE_PICKER_LABELS_BY_LOCALE[localeCode] ?? DATE_PICKER_LABELS_BY_LOCALE.en;
}

/* 달력 머리와 달 넘김 알림의 연월 글자. 어순은 Intl이 로케일마다 정한다
   (ko 2026년 11월, en November 2026, ja·zh 2026年11月). 없는 로케일은 en이다 */
export function formatYearMonth(date, localeCode) {
  const locale = DATE_PICKER_LABELS_BY_LOCALE[localeCode] ? localeCode : 'en';
  return new Intl.DateTimeFormat(locale, { year: 'numeric', month: 'long' }).format(date);
}
