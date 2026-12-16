/**
 * @작성자 : zemnnni
 * @파일명 : daySheet
 * @작성일 : 2026-12-16
 * @설명 : 휴대폰 그날 창(DayDetailSheet)의 제목 글자. DOM 없이 값만 보고 정하므로 node:test로 확인한다. 바탕 누르기 판단은 @myworld/ui-common의 createBackdropPress.
 */

const WEEKDAY_LABELS = ['일', '월', '화', '수', '목', '금', '토'];

/* 그날 창 제목: "12월 16일 (수)" */
export function dayHeading(date) {
  return `${date.getMonth() + 1}월 ${date.getDate()}일 (${WEEKDAY_LABELS[date.getDay()]})`;
}
