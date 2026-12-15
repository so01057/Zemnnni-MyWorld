/**
 * @파일명 : postEditor
 * @설명 : 관리자 글 화면의 상태와 규칙. 화면 없이 테스트할 수 있게 주소 해석, 폼 변환, 검사, 상태 전이, 오류 문구를 여기에 둔다.
 *        검사는 서버(postadmin.fields)와 같은 규칙으로 미리 알려 줄 뿐이고, 최종 판단은 서버가 한다.
 */

export const STATUS = { DRAFT: 'DRAFT', PUBLISHED: 'PUBLISHED', HIDDEN: 'HIDDEN' };

export const LEAVE_MESSAGE = '저장하지 않은 내용이 있어요. 이 화면을 떠날까요?';

/* 관리 화면 주소. 관리 주소가 아니면 null */
export function adminRoute(path) {
  if (/^\/manage\/?$/.test(path)) return { page: 'posts' };
  if (/^\/manage\/settings\/?$/.test(path)) return { page: 'settings' };
  if (/^\/manage\/posts\/new\/?$/.test(path)) return { page: 'editor', postId: null };
  const m = /^\/manage\/posts\/([^/]+)\/?$/.exec(path);
  if (m) return { page: 'editor', postId: decodeURIComponent(m[1]) };
  return null;
}

export const adminListPath = (status) => (status ? `/manage?status=${encodeURIComponent(status)}` : '/manage');
export const editorPath = (postId) => `/manage/posts/${encodeURIComponent(postId)}`;

export const emptyForm = {
  title: '', slug: '', summary: '', categoryCode: '', seriesCode: '', seriesOrder: '', prNumber: '', tags: '', body: '',
};

/* 서버 글을 입력칸 값(모두 문자열)으로 바꾼다 */
export function formFromPost(p) {
  return {
    title: p.title ?? '',
    slug: p.slug ?? '',
    summary: p.summary ?? '',
    categoryCode: p.categoryCode ?? '',
    seriesCode: p.seriesCode ?? '',
    seriesOrder: p.seriesOrder ? String(p.seriesOrder) : '',
    prNumber: p.prNumber ? String(p.prNumber) : '',
    tags: (p.tags ?? []).join(', '),
    body: p.body ?? '',
  };
}

const toNumber = (v) => {
  const n = Number(String(v).trim());
  return Number.isInteger(n) && n > 0 ? n : 0;
};

export const splitTags = (text) => text.split(',').map((t) => t.trim()).filter(Boolean);

/* 입력칸 값을 PostInput 본문으로 바꾼다 */
export function toInput(form) {
  const seriesCode = form.seriesCode.trim();
  return {
    slug: form.slug.trim(),
    title: form.title.trim(),
    summary: form.summary.trim(),
    body: form.body,
    categoryCode: form.categoryCode,
    seriesCode,
    seriesOrder: seriesCode ? toNumber(form.seriesOrder) : 0,
    prNumber: toNumber(form.prNumber),
    tags: splitTags(form.tags),
  };
}

const SLUG = /^[a-z0-9]+(?:-[a-z0-9]+)*$/;
const isWhole = (v) => String(v).trim() === '' || /^\d+$/.test(String(v).trim());

/* 입력칸별 문제. 없으면 빈 객체 */
export function validate(form) {
  const errors = {};
  const title = form.title.trim();
  const slug = form.slug.trim();
  if (!title || [...title].length > 200) errors.title = '제목은 1~200자로 써 주세요.';
  if (!SLUG.test(slug) || slug.length > 120) errors.slug = '주소는 영문 소문자, 숫자, 하이픈으로 120자 안에서 써 주세요.';
  if (!form.categoryCode) errors.categoryCode = '카테고리를 골라 주세요.';
  if (!form.body.trim()) errors.body = '본문을 써 주세요.';
  if (!isWhole(form.prNumber)) errors.prNumber = 'PR 번호는 0 이상의 숫자로 써 주세요.';
  if (form.seriesCode && (!isWhole(form.seriesOrder) || toNumber(form.seriesOrder) === 0)) {
    errors.seriesOrder = '시리즈에 넣으려면 순서를 1 이상으로 정해 주세요.';
  }
  const tags = splitTags(form.tags);
  if (tags.length > 10) errors.tags = '태그는 10개까지 붙일 수 있습니다.';
  else if (tags.some((t) => [...t].length > 60)) errors.tags = '태그는 60자 안에서 써 주세요.';
  return errors;
}

export const hasErrors = (errors) => Object.keys(errors).length > 0;

/* 화면 위에서 아래로 놓인 입력칸 순서. 입력칸 id 와 같다. 발행일(publishDate)은 본문 아래에 놓인다 */
export const FIELD_ORDER = ['title', 'slug', 'summary', 'categoryCode', 'seriesCode', 'seriesOrder', 'prNumber', 'tags', 'body', 'publishDate'];

/* 문제가 있는 첫 입력칸. 저장이나 발행이 막히면 여기로 포커스를 옮긴다. 없으면 null */
export function firstInvalidField(errors) {
  return FIELD_ORDER.find((f) => errors[f]) ?? null;
}

/* 칸 없는 오류 안내 상자의 id. 포커스 대상이 된다 */
export const NOTICE_ID = 'editor-notice';

/* 실패 뒤 포커스를 옮길 곳. 칸 오류가 하나라도 있으면 첫 오류 칸, 칸 오류 없이 안내 상자만 있으면 안내 상자, 둘 다 없으면 null */
export function failureFocusTarget(failure) {
  const field = firstInvalidField(failure?.fields ?? {});
  if (field) return field;
  return failure?.title ? NOTICE_ID : null;
}

/* 입력칸에 붙일 접근성 속성. 문제가 있으면 aria-invalid 와 오류 문구를, 없으면 안내 문구를 가리킨다 */
export function fieldAria(id, { error, hint } = {}) {
  if (error) return { 'aria-invalid': 'true', 'aria-describedby': `${id}-error` };
  return { 'aria-invalid': undefined, 'aria-describedby': hint ? `${id}-hint` : undefined };
}

/* 글 머리와 목록의 날짜 문구. 지금 공개된 글만 '발행', 초안이나 숨김으로 내린 글은 '처음 발행'으로 지난 날짜임을 밝힌다 */
export function publishDateLabel(p) {
  if (p.status === STATUS.PUBLISHED) return `발행 ${p.publishDateText}`;
  return p.publishDate ? `처음 발행 ${p.publishDateText}` : '발행 전';
}

/* 저장한 뒤로 바뀐 것이 있는지. 서버에 보낼 값 기준이라 앞뒤 공백만 바꾼 것은 변경이 아니다 */
export function isDirty(form, saved) {
  return JSON.stringify(toInput(form)) !== JSON.stringify(toInput(saved));
}

/* 지금 상태에서 누를 수 있는 단추. save는 늘 있고, 새 글은 상태를 바꿀 수 없다(먼저 저장된다) */
export function statusActions(status) {
  return {
    publish: status !== STATUS.PUBLISHED,
    draft: status === STATUS.PUBLISHED || status === STATUS.HIDDEN,
    hide: status === STATUS.DRAFT || status === STATUS.PUBLISHED,
  };
}

/* 단추를 누른 뒤 보일 안내 */
export const DONE_MESSAGE = {
  save: '저장했어요.',
  publish: '발행했어요. 독자 화면에 바로 보입니다.',
  draft: '초안으로 돌렸어요. 독자 화면에서 내려갔습니다.',
  hide: '숨겼어요. 독자 화면에서 내려갔습니다.',
};

export const ACTION_STATUS = { publish: STATUS.PUBLISHED, draft: STATUS.DRAFT, hide: STATUS.HIDDEN };

/*
 * API 실패를 안내로 바꾼다. 서버 ProblemDetail의 detail이 사람이 읽을 문구다.
 * 입력칸이 있는 필드 오류(ApiError.fields, 주소 중복 BLOG006 포함)는 { fields: { 필드: 문구 } }로 칸 옆에 보이고,
 * 칸이 없는 필드(status 등)나 그 밖의 실패는 { title, body } 안내 상자로 보인다. 둘 다 올 수 있다.
 * describe는 부르는 쪽의 errorMessage다.
 */
export function apiFailure(err, describe) {
  if (err?.status === 409 && err.code === 'BLOG006') {
    return { fields: { slug: err.fields?.slug || err.detail || '이미 쓰고 있는 주소입니다.' } };
  }
  if (err?.status === 404) return { title: '글을 찾을 수 없어요', body: '삭제됐거나 주소가 잘못됐어요. 목록에서 다시 골라 주세요.' };
  if (err?.status === 401 || err?.status === 403) return { title: '권한을 확인해 주세요', body: '관리자로 다시 로그인한 뒤 시도해 주세요.' };
  if (err?.status === 400) {
    const entries = Object.entries(err.fields ?? {});
    const known = entries.filter(([f]) => FIELD_ORDER.includes(f));
    const unknown = entries.filter(([f]) => !FIELD_ORDER.includes(f));
    if (known.length === 0) return { title: '입력을 확인해 주세요', body: describe(err) };
    const failure = { fields: Object.fromEntries(known) };
    if (unknown.length > 0) {
      return { ...failure, title: '입력을 확인해 주세요', body: unknown.map(([, m]) => m).filter(Boolean).join(' ') || describe(err) };
    }
    return failure;
  }
  return { title: '저장하지 못했어요', body: describe(err) };
}

export const initialEditorState = {
  loading: false, post: null, form: emptyForm, saved: emptyForm, errors: {}, notice: null, message: '', pending: '', publishDate: '',
};

export function editorReducer(state, action) {
  switch (action.type) {
    case 'load':
      return { ...initialEditorState, loading: true };
    case 'reset':
      return initialEditorState;
    case 'loaded': {
      const form = formFromPost(action.post);
      return { ...initialEditorState, post: action.post, form, saved: form };
    }
    case 'loadFailed':
      return { ...state, loading: false, notice: action.notice };
    case 'change': {
      const errors = { ...state.errors };
      delete errors[action.field];
      return { ...state, form: { ...state.form, [action.field]: action.value }, errors, message: '' };
    }
    case 'publishDate': {
      const errors = { ...state.errors };
      delete errors.publishDate;
      return { ...state, publishDate: action.value, errors };
    }
    case 'invalid':
      return { ...state, errors: action.errors, notice: null, message: '' };
    case 'request':
      return { ...state, pending: action.kind, notice: null, message: '' };
    case 'saved': {
      /* 저장 중에 고친 내용이 있으면 그것은 남겨 둔다. 저장된 기준만 서버 값으로 바꾼다 */
      const saved = formFromPost(action.post);
      const form = isDirty(state.form, action.sent ?? state.form) ? state.form : saved;
      return { ...state, post: action.post, form, saved, errors: {}, notice: null };
    }
    case 'done':
      return { ...state, pending: '', message: action.message, publishDate: '' };
    case 'failed': {
      const { fields, ...notice } = action.failure;
      return {
        ...state,
        pending: '',
        errors: fields ? { ...state.errors, ...fields } : state.errors,
        notice: notice.title ? notice : null,
      };
    }
    default:
      return state;
  }
}

/* DatePicker의 Date와 서버 날짜 문자열(YYYY-MM-DD) 사이 변환. 시간대 밀림을 막으려고 로컬 날짜 부분만 쓴다 */
export function dateToIso(d) {
  if (!d) return '';
  const pad = (n) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

export function isoToDate(s) {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(s || '');
  return m ? new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3])) : null;
}
