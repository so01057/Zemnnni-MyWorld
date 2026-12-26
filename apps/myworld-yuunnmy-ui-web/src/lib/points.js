/**
 * @파일명 : points
 * @설명 : 리뷰 포인트 줄 편집(순수 함수). 한 줄에 포인트 하나, 줄 추가·지우기, 여러 줄 붙여넣기 나누기,
 *        보낼 때의 정리(서버 cleanPoints와 같은 규칙: 줄바꿈으로 나누고 앞뒤 공백을 뗀 뒤 빈 줄 빼기), 길이 검사.
 *        글자 수는 서버(utf8 rune)처럼 코드 포인트로 센다.
 */

export const POINT_MAX_LINES = 15;
export const POINT_MAX_CHARS = 200;

export const pointLength = (line) => [...String(line ?? '')].length;

/* 서버 리뷰의 points로 편집 줄을 만든다. 없으면 빈 줄 하나 */
export function pointsFromReview(points) {
  const lines = Array.isArray(points) ? points.map((p) => String(p ?? '')) : [];
  return lines.length ? lines : [''];
}

/*
 * index 줄을 value로 바꾼다. value에 줄바꿈이 있으면(여러 줄 붙여넣기) 그 자리에서 여러 줄로 나눈다.
 * 최대 줄 수를 넘는 줄은 마지막 줄 끝에 붙이지 않고 버린다. { lines, focus } — focus는 커서를 둘 줄.
 */
export function setPointLine(lines, index, value) {
  const parts = String(value ?? '').split(/\r\n|\r|\n/);
  if (parts.length === 1) {
    const next = [...lines];
    next[index] = parts[0];
    return { lines: next, focus: index };
  }
  const before = lines.slice(0, index);
  const after = lines.slice(index + 1);
  const room = Math.max(1, POINT_MAX_LINES - before.length - after.length);
  const added = parts.slice(0, room);
  return { lines: [...before, ...added, ...after], focus: index + added.length - 1, dropped: parts.length - added.length };
}

/* 끝에 빈 줄 하나. 최대 줄 수면 그대로 */
export function addPointLine(lines) {
  if (lines.length >= POINT_MAX_LINES) return { lines, focus: lines.length - 1 };
  return { lines: [...lines, ''], focus: lines.length };
}

/* index 줄을 지운다. 마지막 한 줄은 지우지 않고 비운다. focus는 지운 자리로 올라온 줄(맨 끝이었으면 새 마지막 줄) */
export function removePointLine(lines, index) {
  if (lines.length <= 1) return { lines: [''], focus: 0 };
  const next = lines.filter((_, i) => i !== index);
  return { lines: next, focus: Math.min(index, next.length - 1) };
}

/* 보낼 값: 줄 안 줄바꿈도 나누고, 앞뒤 공백을 떼고, 빈 줄은 뺀다 */
export function cleanPoints(lines) {
  return (lines ?? [])
    .flatMap((l) => String(l ?? '').split(/\r\n|\r|\n/))
    .map((l) => l.trim())
    .filter(Boolean);
}

export const samePoints = (a, b) => JSON.stringify(cleanPoints(a)) === JSON.stringify(cleanPoints(b));

/*
 * 검사. 문제가 없으면 빈 객체. { points: '전체 문제', 'points.N': 'N번째 줄 문제' }
 * 줄 번호 N은 편집 줄의 index다(빈 줄을 빼기 전).
 * what은 "포인트를"·"포인트는"처럼 조사를 붙인 카드 이름이다(vlog는 "그날 있었던 일").
 */
const POINTS_NAME = { object: '포인트를', topic: '포인트는' };
export function pointErrors(lines, what = POINTS_NAME) {
  const errors = {};
  const clean = cleanPoints(lines);
  if (clean.length === 0) errors.points = `${what.object} 한 줄 이상 적어 주세요.`;
  else if (clean.length > POINT_MAX_LINES) errors.points = `${what.topic} ${POINT_MAX_LINES}줄까지예요.`;
  (lines ?? []).forEach((line, i) => {
    if (pointLength(String(line ?? '').trim()) > POINT_MAX_CHARS) errors[`points.${i}`] = `한 줄은 ${POINT_MAX_CHARS}자까지예요.`;
  });
  return errors;
}
