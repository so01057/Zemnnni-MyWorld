/* 달력 머리의 이전·다음 달 버튼 이름 — 스크린 리더가 화면 언어로 읽도록 로케일마다 고른다 */
export const NAV_LABELS_BY_LOCALE = {
  ko: { prev: '이전 달', next: '다음 달' },
  en: { prev: 'Previous month', next: 'Next month' },
  ja: { prev: '前の月', next: '次の月' },
  zh: { prev: '上个月', next: '下个月' },
};

export function navLabels(localeCode) {
  return NAV_LABELS_BY_LOCALE[localeCode] ?? NAV_LABELS_BY_LOCALE.en;
}
