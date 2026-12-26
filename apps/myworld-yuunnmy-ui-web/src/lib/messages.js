/**
 * @파일명 : messages
 * @설명 : 서버 코드를 화면 한글로 바꾸는 표. 리뷰 상태, 오류 코드별 안내(사용 신청 ACCESS 포함), 초안 검사 이름.
 *        이 서비스만 읽는 짧은 고정 목록이고(yuunnmy.md "테이블"의 CHECK 제약과 같은 목록) 코드 테이블 API가 없어 여기 둔다.
 *        표에 없는 코드는 서버가 준 detail을 그대로 보인다.
 */

/* ui-common errorMessage와 같은 규칙. node:test에서 읽을 수 있게 JSX가 든 ui-common index를 import하지 않는다 */
function fallbackMessage(err) {
  if (err?.name === 'ApiError') return err.detail || '요청 처리 중 오류가 발생했습니다.';
  if (err instanceof TypeError) return '서버에 연결할 수 없습니다.';
  return err?.message || '요청 처리 중 오류가 발생했습니다.';
}

export const STATUS_LABELS = {
  UPLOADED: '작성 중',
  DRAFTED: '초안 있음',
  CONFIRMED: '확정',
  SAVED: '임시저장됨',
  PUBLISHED: '발행됨',
};

export const statusLabel = (status) => STATUS_LABELS[status] ?? status ?? '';

export const DRAFT_STATUS_LABELS = { DRAFT: '초안', CONFIRMED: '확정' };

/* 사진 올리기·순서·지우기 */
const PHOTO_MESSAGES = {
  REVIEW013: '사진은 JPEG, PNG, WebP, HEIC 형식만 올릴 수 있어요.',
  REVIEW014: '사진 한 장은 20MB까지 올릴 수 있어요.',
  REVIEW015: '리뷰 하나에 사진은 200장까지 올릴 수 있어요.',
  REVIEW017: '초안을 만드는 중이라 지금은 사진을 올리거나 바꿀 수 없어요. 끝난 뒤 다시 해 주세요.',
  REVIEW020: '사진 순서가 서버와 달라졌어요. 화면을 새로 고친 뒤 다시 해 주세요.',
};

/* 초안 만들기 거절 */
const DRAFT_MESSAGES = {
  LLM002: '지금은 Claude를 부를 수 없어 초안을 만들 수 없어요. 서버 설정을 관리자에게 알려 주세요.',
  LLM001: '오늘 쓸 수 있는 Claude 호출을 다 썼어요. 내일 다시 해 주세요.',
  REVIEW021: '사진을 한 장 이상 올린 뒤 초안을 만들어 주세요.',
  REVIEW016: '관리자가 말투 가이드를 승인해야 초안을 만들 수 있어요.',
  REVIEW018: '오늘 남은 Claude 호출이 초안 한 번에 필요한 수보다 적어요. 내일 다시 해 주세요.',
  REVIEW017: '이 리뷰의 초안을 이미 만들고 있어요. 끝날 때까지 기다려 주세요.',
  REVIEW023: '고를 수 있는 포스팅 컨셉이 없어요. 관리자에게 컨셉을 만들어 달라고 알려 주세요.',
};

const COMMON_MESSAGES = {
  REVIEW009: '리뷰를 찾을 수 없어요.',
  REVIEW011: '초안 버전을 찾을 수 없어요.',
  REVIEW012: '확정한 리뷰는 고칠 수 없어요.',
  REVIEW047: '저장된 장소가 여러 곳이라 바꿀 수 없어요. vlog인 채로 장소를 한 곳으로 줄여 저장한 뒤 바꿔 주세요.',
  REVIEW022: '사진을 읽지 못했어요. 깨졌거나 너무 큰 사진일 수 있어요.',
  COMMON109: '이 서비스 정회원만 쓸 수 있어요.',
};

/* 사용 신청과 관리자 승인(yuunnmy.md "사용 신청 API") */
const ACCESS_MESSAGES = {
  ACCESS001: '누구인지 1~100자 한 줄로 적어 주세요.',
  ACCESS002: '이미 승인된 신청이에요. 화면을 다시 확인해 주세요.',
  ACCESS003: '관리자 승인이 아직 없어 정회원으로 등록할 수 없어요.',
  ACCESS004: '그 신청을 찾을 수 없어요. 목록을 다시 불러왔어요.',
  ACCESS005: '그사이 신청 상태가 바뀌었어요. 목록을 다시 불러왔어요.',
  ACCESS006: '고를 수 없는 신청 상태예요.',
  ACCESS007: '이미 정회원이 아니에요. 목록을 다시 불러왔어요.',
};

/* 관리자: 컨셉, 말투 가이드, 수집 */
const ADMIN_MESSAGES = {
  REVIEW001: '수집할 블로그 아이디가 서버에 설정되지 않았어요.',
  REVIEW002: '수집이 이미 돌고 있어요. 끝난 뒤 다시 해 주세요.',
  REVIEW004: '그 가이드 버전을 찾을 수 없어요.',
  REVIEW005: '가이드를 만들 글이 없어요. 먼저 수집을 돌려 주세요.',
  REVIEW006: '가이드를 이미 만들고 있어요. 끝날 때까지 기다려 주세요.',
  REVIEW007: '검토 전 버전만 고칠 수 있어요.',
  REVIEW008: '오늘 남은 Claude 호출이 가이드 한 번에 필요한 수보다 적어요. 내일 다시 해 주세요.',
  REVIEW025: '그 컨셉을 찾을 수 없어요. 목록을 다시 불러왔어요.',
  REVIEW026: '이미 보관된 버전이에요. 목록을 다시 불러왔어요.',
  REVIEW027: '컨셉 순서가 서버와 달라졌어요. 목록을 다시 불러왔어요.',
  REVIEW044: '그 협찬 템플릿을 찾을 수 없어요. 목록을 다시 불러왔어요.',
  REVIEW045: '쓰는 중인 협찬 템플릿에 같은 이름이 있어요. 다른 이름을 적어 주세요.',
  LLM002: '지금은 Claude를 부를 수 없어요. 서버 설정을 확인해 주세요.',
};

/* 사진 메뉴 고르기(T-40be). 400 COMMON400 fields.menu는 그사이 메뉴가 바뀐 것 */
const PHOTO_MENU_MESSAGES = {
  ...PHOTO_MESSAGES,
  COMMON400: '고른 메뉴가 저장된 시킨 메뉴 목록에 없어요. 목록을 다시 불러왔으니 다시 골라 주세요.',
};

/* 의견대로 다시 쓰기(T-40br). 초안 만들기와 같은 거절 코드에 의견 길이(400 COMMON400 errors.feedback)와 DRAFT 아님(409 REVIEW012) */
const REVISE_MESSAGES = {
  ...DRAFT_MESSAGES,
  COMMON400: '의견은 앞뒤 공백을 뺀 1~1000자로 적어 주세요.',
  REVIEW012: '확정한 초안이나 리뷰는 의견대로 다시 쓸 수 없어요. 화면을 새로 고쳐 주세요.',
  REVIEW017: '이 리뷰의 초안을 이미 만들고 있어요. 끝난 뒤 다시 보내 주세요.',
};

/* 사진 분석 다시(T-40bk POST photos/analyze) */
const ANALYZE_MESSAGES = {
  REVIEW021: '사진을 한 장 이상 올린 뒤 분석해 주세요.',
  REVIEW017: '초안을 만드는 중이라 지금은 사진을 분석할 수 없어요. 끝난 뒤 다시 해 주세요.',
  REVIEW042: '오늘 남은 Claude 호출이 사진 분석과 초안 한 번에 필요한 수보다 적어요. 내일 다시 해 주세요.',
  LLM002: '지금은 Claude를 부를 수 없어 사진을 분석할 수 없어요. 서버 설정을 관리자에게 알려 주세요.',
};

/* 사진 종류·넣기/빼기 고치기(T-40bk PATCH kind·use) */
const PHOTO_EDIT_MESSAGES = {
  ...PHOTO_MESSAGES,
  COMMON400: '고를 수 없는 값이에요. 화면을 새로 고친 뒤 다시 골라 주세요.',
};

/* 리뷰·초안 지우기(T-40cz, 서버 T-40cy DELETE reviews/{id}, drafts/{version}) */
const DELETE_MESSAGES = {
  REVIEW009: '이미 지웠거나 찾을 수 없는 리뷰예요. 목록을 다시 불러와 주세요.',
  REVIEW011: '이미 지웠거나 없는 초안 버전이에요. 화면을 새로 고쳐 주세요.',
  REVIEW012: '확정한 초안이나 확정한 리뷰의 초안은 지울 수 없어요. 화면을 새로 고쳐 주세요.',
  REVIEW017: '초안을 만드는 중이라 지금은 지울 수 없어요. 끝난 뒤 지워 주세요.',
};

const TABLES = { photo: PHOTO_MESSAGES, photoEdit: PHOTO_EDIT_MESSAGES, analyze: ANALYZE_MESSAGES, photoMenu: PHOTO_MENU_MESSAGES, draft: DRAFT_MESSAGES, revise: REVISE_MESSAGES, delete: DELETE_MESSAGES, admin: ADMIN_MESSAGES };

/* 오류를 화면 문구로. context는 'photo' | 'photoMenu' | 'photoEdit' | 'analyze' | 'draft' | 'revise' | 'delete' | 'admin' | undefined */
export function errorText(err, context) {
  const code = err?.code;
  const table = TABLES[context];
  if (code && table?.[code]) return table[code];
  if (code && COMMON_MESSAGES[code]) return COMMON_MESSAGES[code];
  if (code && ACCESS_MESSAGES[code]) return ACCESS_MESSAGES[code];
  return fallbackMessage(err);
}

/* 서버 검사 이름(blocks.Check 코드) */
export const CHECK_LABELS = {
  SPONSOR_TOP: '협찬 코드 위치',
  ALLOWED_FORMAT: '허용하지 않은 서식',
  IMAGE_FILES: '사진 블록 문제',
  ALL_PHOTOS_USED: '쓰지 않은 사진',
  BLOCK_CONTENT: '제목·블록 길이',
  PHOTO_TEXT: '사진 설명 글',
  MIN_LENGTH: '본문 분량',
  MENUS_MENTIONED: '빠진 메뉴',
  NO_ADDRESS: '본문에 상세 주소',
  PHOTO_TAIL: '맨 끝에 사진 몰림',
  NO_DISTANCE: '본문에 미터 거리',
  PRICE_SOURCE: '시킨 메뉴에 없는 가격',
  MENU_DEPTH: '시킨 메뉴 설명 2블록 이상',
  PHOTO_MENU_TAG: '사진에 지정한 메뉴',
  PHOTO_PLAN_ORDER: '사진 칸 순서',
  PHOTO_PLAN_TEXT: '사진 칸 곁 글',
  MENUBOARD_TEXT: '메뉴판 목록',
};

export const checkLabel = (code) => CHECK_LABELS[code] ?? code;

/* REVIEW019의 errors({검사코드: 내용})를 [{ code, label, detail }]로. 다른 오류면 빈 배열 */
export function draftCheckErrors(err) {
  if (!err || err.code !== 'REVIEW019') return [];
  return Object.entries(err.fields ?? {}).map(([code, detail]) => ({ code, label: checkLabel(code), detail }));
}
