/**
 * @작성자 : zemnnni
 * @파일명 : portfolioForm
 * @작성일 : 2026-12-30
 * @설명 : 만들기·고치기 창이 서버에 보낼 값과, 화면에 보일 기간 글을 만든다.
 */

/* 고치기에서 null은 "그대로 둠", ""은 "지움"이다(docs/reference/services/portfolio.md). 만들기는 빈 날짜를 null로 보낸다 */
export function portfolioRequest(mode, form, links) {
  const emptyDate = mode === 'create' ? null : '';
  return {
    portfolioName: form.name.trim(),
    subtitle: form.subtitle.trim(),
    techStack: form.stacks.join(', '),
    startDt: form.startDt || emptyDate,
    endDt: form.endDt || emptyDate,
    projectRole: form.projectRole.trim(),
    description: form.description.trim(),
    links,
  };
}

/* 공통 날짜 칸은 날짜가 다 차야 값을 알리고 조각을 모두 지운 것은 알리지 않는다. 화면의 조각이 다 비었으면 값을 비운다 */
export function clearedDate(segmentValues) {
  return segmentValues.length > 0 && segmentValues.every((v) => v === '');
}

/* 서버는 값 없음을 null로도 ""로도 준다. 둘은 똑같이 보인다 */
export function cardPeriod({ startDt, endDt }) {
  if (!startDt && !endDt) return '기간 미설정';
  return `${startDt || '—'} ~ ${endDt || '진행 중'}`;
}

export function detailPeriod({ startDt, endDt }) {
  return `${startDt || '미설정'} ~ ${endDt || '진행 중'}`;
}
