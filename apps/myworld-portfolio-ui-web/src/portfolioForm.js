/**
 * @작성자 : zemnnni
 * @파일명 : portfolioForm
 * @작성일 : 2026-12-30
 * @설명 : 만들기·고치기 창이 서버에 보낼 값과, 화면에 보일 기간 글을 만든다.
 */

/* 창을 열 때의 칸 값. 만들기(portfolio 없음)면 모두 비어 있다. 서버가 null로 준 칸과 ""로 준 칸은 같다 */
export function formOf(portfolio) {
  return {
    name: portfolio?.portfolioName ?? '',
    subtitle: portfolio?.subtitle ?? '',
    stacks: (portfolio?.techStack ?? '').split(',').map((s) => s.trim()).filter(Boolean),
    startDt: portfolio?.startDt ?? '',
    endDt: portfolio?.endDt ?? '',
    projectRole: portfolio?.projectRole ?? '',
    description: portfolio?.description ?? '',
    links: (portfolio?.links ?? []).map((l) => ({ linkType: l.linkType || '', linkLabel: l.linkLabel || '', linkUrl: l.linkUrl || '' })),
  };
}

/* 주소가 빈 링크 줄은 보내지 않는다. 직접 입력하는 종류(etcYn)만 적은 레이블을 쓰고 나머지는 코드 이름을 쓴다 */
function linksToSend(links, linkTypeCodes) {
  return links
    .filter((l) => l.linkUrl.trim())
    .map((l, i) => {
      const code = linkTypeCodes.find((c) => c.code === l.linkType);
      const label = code?.etcYn === 'Y' ? l.linkLabel.trim() : (code?.codeName ?? l.linkLabel);
      return { linkType: l.linkType || 'ETC', linkLabel: label || l.linkType, linkUrl: l.linkUrl.trim(), sortOrder: i };
    });
}

const fieldsOf = (form, linkTypeCodes) => ({
  portfolioName: form.name.trim(),
  subtitle: form.subtitle.trim(),
  techStack: form.stacks.join(', '),
  startDt: form.startDt,
  endDt: form.endDt,
  projectRole: form.projectRole.trim(),
  description: form.description.trim(),
  links: linksToSend(form.links, linkTypeCodes),
});

/* 만들기는 모든 칸을 보내고 빈 날짜는 null이다 */
export function createRequest(form, linkTypeCodes) {
  const fields = fieldsOf(form, linkTypeCodes);
  return { ...fields, startDt: fields.startDt || null, endDt: fields.endDt || null };
}

/*
 * 고치기는 창을 열 때(opened)와 달라진 칸만 보내고 지운 칸은 ""이다(docs/reference/services/portfolio.md).
 * 열어 둔 값이 낡았어도 건드리지 않은 칸을 덮어쓰지 않는다. 보낼 칸이 없으면 null
 * unsure는 답 없이 끝난 저장에 실려 서버 값을 모르는 칸이다. 달라지지 않았어도 보낸다(unansweredSaves.js)
 */
export function updateRequest(opened, form, linkTypeCodes, unsure = new Set()) {
  const before = fieldsOf(opened, linkTypeCodes);
  const toSend = Object.entries(fieldsOf(form, linkTypeCodes))
    .filter(([key, value]) => unsure.has(key) || JSON.stringify(value) !== JSON.stringify(before[key]));
  return toSend.length ? Object.fromEntries(toSend) : null;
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
