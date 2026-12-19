/**
 * @파일명 : access
 * @설명 : 사용 신청 화면 규칙(순수 함수). 게이트웨이가 막은 사용자인지, 정회원 확인 뒤 어느 화면을 보일지, 신청 한 줄(note) 검사,
 *        서버 시각(KST 벽시계 ISO) 표시, 관리자 화면의 구역과 확인 창 문구.
 */

/*
 * 정회원 확인(membership/status, access/requests/me)의 실패가 게이트웨이 허용 목록 검사로 막힌 것인지.
 * 게이트웨이는 목록 밖 사용자에게 404 COMMON404 ProblemDetail(T-40s, #183)을 준다. 그 전 게이트웨이는 403 COMMON403이었다.
 * 이때는 서비스가 있다는 티를 내지 않는 "페이지를 찾을 수 없어요" 화면만 보인다.
 * 그 밖의 404(코드가 다르거나 없음)와 서비스가 주는 403(ACCESS003, COMMON109 등)은 오류 + 다시 시도다.
 */
export function isGatewayBlocked(err) {
  if (err?.status === 404) return err?.code === 'COMMON404';
  return err?.status === 403 && err?.code === 'COMMON403';
}

/*
 * GET access/requests/me 응답({ status, member, request })으로 보일 화면.
 *   'member'  정회원. 리뷰 화면으로
 *   'join'    승인됐는데 아직 정회원이 아니다(가입이 실패했던 경우). join을 한 번 부른다
 *   'apply'   신청한 적 없다. 신청 폼
 *   'pending' 관리자 승인을 기다린다
 *   'reapply' 거절·취소됐다. 지난 결과와 다시 신청 폼
 */
export function accessView(me) {
  if (me?.member) return 'member';
  switch (me?.status) {
    case 'APPROVED': return 'join';
    case 'PENDING': return 'pending';
    case 'REJECTED':
    case 'REVOKED': return 'reapply';
    default: return 'apply';
  }
}

export const NOTE_MAX = 100;

/* 서버(utf8.RuneCountInString)처럼 코드 포인트로 센다. 이모지 하나가 2로 세지지 않게 */
export const noteLength = (note) => [...String(note ?? '').trim()].length;

/* 서버 cleanNote와 같은 규칙: 앞뒤 공백을 뗀 1~100자, 줄바꿈·탭·제어 문자·줄 구분자 없음. 괜찮으면 null */
export function noteError(note) {
  const value = String(note ?? '').trim();
  if (!value) return '누구인지 한 줄로 적어 주세요.';
  if (noteLength(value) > NOTE_MAX) return `${NOTE_MAX}자까지 적을 수 있어요.`;
  if (/[\u0000-\u001f\u007f-\u009f\u2028\u2029]/.test(value)) return '줄바꿈 없이 한 줄로 적어 주세요.';
  return null;
}

/* 서버 시각은 KST 벽시계에 +09:00이 붙은 ISO다. 브라우저 시간대와 상관없이 'YYYY-MM-DD HH:mm'으로 */
export function formatTime(iso) {
  const m = /^(\d{4}-\d{2}-\d{2})T(\d{2}:\d{2})/.exec(String(iso ?? ''));
  return m ? `${m[1]} ${m[2]}` : '';
}

/* 신청 시각: note를 고치거나 다시 신청하면 modifiedAt이 바뀐다 */
export const requestedAt = (request) => formatTime(request?.modifiedAt ?? request?.createdAt);

/* 거절·취소 뒤 다시 신청 화면의 지난 결과 한 줄 */
export function pastResultText(me) {
  const at = formatTime(me?.request?.decidedAt);
  const when = at ? `(${at})` : '';
  if (me?.status === 'REJECTED') return `지난 신청이 거절됐어요${when}. 다시 신청할 수 있어요.`;
  if (me?.status === 'REVOKED') return `사용 권한이 취소됐어요${when}. 다시 신청할 수 있어요.`;
  return '';
}

export const ADMIN_TABS = [
  { value: 'pending', label: '대기' },
  { value: 'members', label: '정회원' },
  { value: 'history', label: '지난 신청' },
];

export const HISTORY_STATUSES = [
  { value: 'APPROVED', label: '승인' },
  { value: 'REJECTED', label: '거절' },
  { value: 'REVOKED', label: '취소' },
];

export const historyLabel = (status) => HISTORY_STATUSES.find((s) => s.value === status)?.label ?? status ?? '';

/* 관리자 확인 창. kind는 'approve' | 'reject' | 'revoke' */
export const DECISIONS = {
  approve: { title: '신청 승인', verb: '승인', busy: '승인하는 중…', done: '신청을 승인했어요.', tone: 'primary', text: '이 사용자를 정회원으로 등록할까요? 바로 리뷰 노트를 쓸 수 있게 돼요.' },
  reject: { title: '신청 거절', verb: '거절', busy: '거절하는 중…', done: '신청을 거절했어요.', tone: 'danger', text: '이 신청을 거절할까요? 신청한 사람은 다시 신청할 수 있어요.' },
  revoke: { title: '정회원 취소', verb: '취소하기', busy: '취소하는 중…', done: '정회원을 취소했어요.', tone: 'danger', text: '이 사용자의 정회원을 취소할까요? 리뷰 노트를 더 쓸 수 없고, 다시 신청해야 해요.' },
};

/* 그사이 다른 관리자·탭이 먼저 처리해 지금 할 수 없는 결정. 안내하고 목록을 다시 읽는다 */
export const STALE_CODES = ['ACCESS004', 'ACCESS005', 'ACCESS007'];
export const isStale = (err) => STALE_CODES.includes(err?.code);

/* 관리자 목록이 어느 구역(지난 신청이면 상태까지)의 것인지 나타내는 열쇠 */
export const listKey = (tab, historyStatus) => (tab === 'history' ? `history:${historyStatus}` : tab);

/* 읽기를 시작할 때의 상태. 같은 구역을 다시 읽으면(결정 뒤) 목록을 남기고, 구역이 바뀌면 비운다 */
export const startListLoad = (prev, key) => ({
  key,
  items: prev?.key === key ? prev.items : null,
  error: null,
  loading: true,
});

/* 지금 구역의 목록만 그린다. 앞 구역 목록이 새 구역 모양으로 그려지지 않게 한다 */
export const visibleItems = (state, key) => (state?.key === key ? state.items : null);
