/**
 * @작성자 : zemnnni
 * @파일명 : daySheet
 * @작성일 : 2026-12-16
 * @설명 : 휴대폰 그날 창(DayDetailSheet)과 plan 모달의 판단. 제목 글자, 바탕 누름으로 닫을지 여부를 DOM 없이 값만 보고 정하므로 node:test로 확인한다.
 */

const WEEKDAY_LABELS = ['일', '월', '화', '수', '목', '금', '토'];

/* 그날 창 제목: "12월 16일 (수)" */
export function dayHeading(date) {
  return `${date.getMonth() + 1}월 ${date.getDate()}일 (${WEEKDAY_LABELS[date.getDay()]})`;
}

/*
 * 바탕(어두운 겉 틀) 자체를 눌렀을 때만 닫는다. 창 안을 누르고 바탕에서 손을 떼는 경우까지 닫지 않도록
 * mousedown의 target이 겉 틀 자신인지만 본다
 */
export function isBackdropPress(target, overlay) {
  return target != null && target === overlay;
}

