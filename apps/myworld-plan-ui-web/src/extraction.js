/**
 * @작성자 : zemnnni
 * @파일명 : extraction
 * @작성일 : 2026-12-30
 * @설명 : 사진·음성·글에서 뽑은 일정 후보의 규칙. 남은 것 세기, 카드에 보일 글, 고친 칸 가리기, 오류 글, 보내기 전 검사.
 *        React와 네트워크 없이 판단만 두어 node:test로 확인한다. 서버 규칙은 docs/reference/services/plan.md의 "일정 후보 뽑기"에 있다.
 */
import { formatEventTime } from './eventTime.js';
import { isUnsure, SAVE_UNSURE } from './unsure.js';

export const MAX_TEXT = 4000;
const MAX_AUDIO_BYTES = 10 * 1024 * 1024;
export const AUDIO_ACCEPT = 'audio/*,.webm,.ogg,.m4a,.mp4,.mp3,.wav';
const AUDIO_LIMIT = '음성은 3분, 10MB까지 보낼 수 있어요.';
const AUDIO_TYPES = 'WebM, Ogg, MP4(M4A), MP3, WAV 음성만 보낼 수 있어요.';
export const KIND_LABEL = { image: '사진', audio: '음성', text: '글' };

/* 받는 길이 꺼졌을 때의 404. PLAN으로 시작하는 404는 뽑기나 후보 하나가 없는 것이다 */
export const isOff = (e) => e.status === 404 && !String(e.code ?? '').startsWith('PLAN');
/* 이미 버린 뽑기 */
export const isDiscarded = (e) => e.code === 'PLAN059';
/* 카드가 서버의 상태와 다르다: 이미 저장했거나 버린 후보, 없는 후보 */
export const isCardStale = (e) => e.code === 'PLAN066' || e.code === 'PLAN060';
export const isCalendarNeeded = (e) => e.code === 'PLAN056';

export const openItems = (extraction) => extraction.items.filter((item) => item.status === 'OPEN');
export const isNothingFound = (extraction) => extraction.status === 'READY' && extraction.items.length === 0;
/* 사람이 할 일이 남은 뽑기. 단추의 개수는 이것만 센다 */
export const isLeft = (extraction) => extraction.status !== 'READY' || openItems(extraction).length > 0;
/* "모두 저장"이 저장할 카드. 둘보다 적으면 그 단추를 보이지 않는다 */
export const sureItems = (extraction) => openItems(extraction).filter((item) => item.unsureFields.length === 0);

/*
 * 서버 목록(끝나지 않은 것만 온다)으로 바꾼다. 방금 0개로 끝난 것은 목록에 없지만 아직 보이지 못했을 수 있고,
 * 뽑는 중이던 것은 그사이 0개로 끝났을 수 있어 id로 읽을 때까지 둔다
 */
export function mergeList(before, answer) {
  const kept = (before ?? []).filter((x) => (isNothingFound(x) || x.status === 'PENDING') && !answer.some((a) => a.id === x.id));
  return [...kept, ...answer];
}

export function rowText(extraction) {
  if (extraction.status === 'PENDING') return '일정을 뽑는 중이에요';
  if (extraction.status === 'FAILED') return '뽑지 못하고 멈췄어요';
  if (isNothingFound(extraction)) return '뽑을 일정이 없어요';
  return `확인할 일정 ${openItems(extraction).length}개`;
}

const WEEKDAYS = ['일', '월', '화', '수', '목', '금', '토'];
/* 잘못 읽은 해가 드러나도록 해를 늘 보인다 */
function dateText(dt) {
  const [y, m, d] = dt.slice(0, 10).split('-').map(Number);
  return `${y}년 ${m}월 ${d}일 (${WEEKDAYS[new Date(y, m - 1, d).getDay()]})`;
}

export function whenText({ startDt, endDt, allDayYn }) {
  if (!startDt) return '날짜 없음';
  const end = endDt ?? startDt;
  const oneDay = startDt.slice(0, 10) === end.slice(0, 10);
  if (allDayYn === 'Y') return oneDay ? dateText(startDt) : `${dateText(startDt)} ~ ${dateText(end)}`;
  const from = `${dateText(startDt)} ${formatEventTime(startDt)}`;
  if (startDt.slice(0, 16) === end.slice(0, 16)) return from;
  return `${from} ~ ${oneDay ? '' : `${dateText(end)} `}${formatEventTime(end)}`;
}

/* 카드의 줄마다 "확인 필요"를 붙일지 */
export function unsureParts({ unsureFields }) {
  const has = (...names) => names.some((name) => unsureFields.includes(name));
  return { title: has('title'), when: has('startDt', 'endDt', 'allDayYn'), memo: has('memo'), calendar: has('calendarId') };
}

/* 고치는 창에 채울 값 */
export const draftOf = (item, calendarId) => ({
  calendarId: calendarId ?? '', title: item.title ?? '', memo: item.memo ?? '', color: item.color ?? '', allDayYn: item.allDayYn ?? 'N',
  startDt: item.startDt ?? '', endDt: item.endDt ?? '', assigneeUserIds: [],
});

/* 날짜 칸은 분까지, 서버는 초까지 적는다. 빈 날짜는 null이다 */
const toSeconds = (value) => (value ? `${value.slice(0, 16)}:00` : null);

/* 고치는 창의 값을 후보 저장 API의 본문으로. 빈 메모, 색, 캘린더는 null이다 */
export const candidateBody = (form) => ({
  title: form.title.trim(), memo: form.memo.trim() || null, calendarId: form.calendarId || null, color: form.color || null,
  allDayYn: form.allDayYn, startDt: toSeconds(form.startDt), endDt: toSeconds(form.endDt),
});

/*
 * 창을 연 때와 달라진 칸만. 없으면 null이다. 보낸 칸은 서버가 "확인 필요"에서 빼므로 손대지 않은 칸은 보내지 않는다.
 * 비운 제목과 날짜는 서버가 받지 않아 보내지 않는다(앞의 값이 남는다)
 */
export function candidateChanges(initial, form) {
  const before = candidateBody(initial);
  const now = candidateBody(form);
  const kept = Object.keys(now).filter((key) => now[key] !== before[key] && (now[key] || ['memo', 'calendarId', 'color'].includes(key)));
  return kept.length > 0 ? Object.fromEntries(kept.map((key) => [key, now[key]])) : null;
}

const FAIL_TEXT = {
  CLAUDE_FAILED: '일정을 읽는 서비스가 답하지 않았어요.',
  CLAUDE_TIMEOUT: '일정을 뽑는 데 너무 오래 걸려 멈췄어요.',
  CLAUDE_LIMIT: '지금은 요청이 많아 뽑지 못했어요. 잠시 뒤 다시 해 주세요.',
  CLAUDE_REFUSED: '이 자료에서는 일정을 읽을 수 없어요.',
  BAD_ANSWER: '뽑은 결과를 읽지 못했어요.',
  STT_FAILED: '음성을 글로 옮기지 못했어요.',
  STT_TIMEOUT: '음성을 글로 옮기는 데 너무 오래 걸려 멈췄어요.',
  AUDIO_TOO_LONG: AUDIO_LIMIT,
  SOURCE_GONE: '올린 자료가 남아 있지 않아요. 새로 올려 주세요.',
  INTERRUPTED: '뽑는 도중에 멈췄어요.',
};
export const failCodeText = (code) => FAIL_TEXT[code] ?? '일정을 뽑다가 멈췄어요.';

const CARD_CLOSED = '이미 저장했거나 버린 일정이에요.';
const ERROR_TEXT = {
  PLAN056: '일정을 넣을 캘린더를 골라 주세요.',
  PLAN057: '지금 다른 일정을 뽑는 중이에요. 잠시 뒤 다시 해 주세요.',
  PLAN058: '오늘은 더 뽑을 수 없어요. 내일 다시 해 주세요.',
  PLAN059: '이미 버린 자료예요. 새로 올려 주세요.',
  PLAN060: CARD_CLOSED,
  PLAN062: AUDIO_TYPES,
  PLAN063: AUDIO_LIMIT,
  PLAN064: '지금은 음성을 받을 수 없어요. 다른 방법으로 해 주세요.',
  PLAN065: '더 다시 시도할 수 없어요. 새로 올려 주세요.',
  PLAN066: CARD_CLOSED,
  PLAN067: AUDIO_LIMIT,
};
/* 그 밖의 코드는 서버의 글을 보인다. 브라우저가 던진 영어 원문은 보이지 않는다 */
export const errorText = (e) => ERROR_TEXT[e.code] ?? e.detail ?? '끝내지 못했어요. 잠시 뒤 다시 시도해 주세요.';
export const saveErrorText = (e) => (isUnsure(e) ? SAVE_UNSURE : errorText(e));
export const actionErrorText = (e) => (isUnsure(e) ? '됐는지 알 수 없어요. 다시 눌러 주세요.' : errorText(e));
export function sendErrorText(e) {
  if (isUnsure(e)) return '보냈는지 알 수 없어요. 다시 보내도 두 번 들어가지 않아요.';
  return isDiscarded(e) ? '이미 버린 자료예요. 다시 보내면 새로 뽑아요.' : errorText(e);
}

/* 같은 자료를 다시 보내 볼 만한 실패인지. 하루 한도, 형식, 크기처럼 다시 보내도 같은 거절이면 아니다 */
const RESEND_CODES = ['PLAN055', 'PLAN057', 'PLAN059'];
export const canResend = (e) => isUnsure(e) || RESEND_CODES.includes(e.code) || (e.status === 429 && e.code !== 'PLAN058');
/* 다시 시도 단추를 없앨 거절 */
export const endsRetry = (e) => e.code === 'PLAN058' || e.code === 'PLAN065';

/* 보내기 전 검사. 통과하면 null. 브라우저가 형식을 모르거나 동영상으로 알면 서버 판별에 맡긴다 */
export function checkAudioFile(file) {
  if (file.size > MAX_AUDIO_BYTES) return AUDIO_LIMIT;
  if (file.type && !/^(audio\/|video\/(mp4|webm|ogg)|application\/ogg)/.test(file.type)) return AUDIO_TYPES;
  return null;
}

/* 서버처럼 글자(코드 포인트)로 센다 */
export const textLength = (text) => [...text.trim()].length;

/* material: { kind, file 또는 text, uploadKey } */
export function materialBody({ kind, file, text, uploadKey }) {
  const body = new FormData();
  body.append('kind', kind);
  body.append('uploadKey', uploadKey);
  if (kind === 'text') body.append('text', text.trim());
  else body.append('file', file);
  return body;
}
