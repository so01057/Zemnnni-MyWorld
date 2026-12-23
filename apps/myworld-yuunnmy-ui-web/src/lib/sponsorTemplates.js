/**
 * @파일명 : sponsorTemplates
 * @설명 : 협찬 코드 템플릿 관리 화면 규칙(순수 함수, T-40de). 리뷰 사이트마다 고정인 협찬 코드 HTML을 코드 자리 {{code}}와 함께 등록한다.
 *        폼 검사·본문(서버 sponsortemplates.Input과 같은 정리·한도), 쓰는 중/꺼짐 나누기, 고른 부분을 {{code}}로 바꾸기.
 *        템플릿 HTML은 화면에 글자로만 넣는다(그리지 않는다): 그 안의 추적 이미지·링크를 브라우저가 부르면 트래픽 집계가 바뀐다.
 */

export const CODE_PLACEHOLDER = '{{code}}';
export const TEMPLATE_LIMITS = { name: 50, html: 8000, codeHint: 300 };
export const SORT_MAX = 9999;
/* 이보다 짧게 고른 글자는 코드 값이 아닌 자리(태그·주소의 같은 글자)에도 있기 쉽다 */
export const CODE_PICK_MIN = 4;

const len = (s) => [...String(s ?? '')].length;
const oneSpace = (s) => String(s ?? '').trim().split(/\s+/).filter(Boolean).join(' ');

export const emptyTemplateForm = () => ({ name: '', html: '', codeHint: '', sortOrder: '0' });

export const templateForm = (t) => ({
  name: t?.name ?? '',
  html: t?.html ?? '',
  codeHint: t?.codeHint ?? '',
  sortOrder: String(t?.sortOrder ?? 0),
});

/* 서버와 같은 한도: 이름 1~50자(공백은 한 칸으로), HTML 8000자까지 {{code}} 한 번 이상, 안내 300자까지 선택, 순서 0~9999. 괜찮으면 빈 객체 */
export function templateErrors(form) {
  const errors = {};
  const name = oneSpace(form.name);
  if (!name) errors.name = '이름을 적어 주세요.';
  else if (len(name) > TEMPLATE_LIMITS.name) errors.name = `이름은 ${TEMPLATE_LIMITS.name}자까지예요.`;
  const html = String(form.html ?? '').trim();
  if (!html) errors.html = '사이트에서 받은 협찬 코드 HTML을 붙여 넣어 주세요.';
  else if (len(html) > TEMPLATE_LIMITS.html) errors.html = `HTML은 ${TEMPLATE_LIMITS.html}자까지예요.`;
  else if (!html.includes(CODE_PLACEHOLDER)) errors.html = `캠페인마다 바뀌는 부분을 골라 ${CODE_PLACEHOLDER}로 바꿔 주세요.`;
  if (len(String(form.codeHint ?? '').trim()) > TEMPLATE_LIMITS.codeHint) errors.codeHint = `안내는 ${TEMPLATE_LIMITS.codeHint}자까지예요.`;
  const sort = String(form.sortOrder ?? '').trim();
  if (!/^\d{1,4}$/.test(sort) || Number(sort) > SORT_MAX) errors.sortOrder = `순서는 0부터 ${SORT_MAX} 사이 숫자예요.`;
  return errors;
}

/* POST·PUT 본문(PUT도 전체). 안내가 비면 null */
export function templateBody(form) {
  const hint = String(form.codeHint ?? '').trim();
  return {
    name: oneSpace(form.name),
    html: String(form.html ?? '').trim(),
    codeHint: hint || null,
    sortOrder: Number(String(form.sortOrder ?? '0').trim() || 0),
  };
}

export const sameTemplate = (t, form) => JSON.stringify(templateBody(templateForm(t))) === JSON.stringify(templateBody(form));

/* 서버 목록(켜진 것이 순서대로 먼저)을 쓰는 중(useYn Y)과 꺼짐으로 */
export function splitTemplates(list) {
  const all = Array.isArray(list) ? list : [];
  return { active: all.filter((t) => t.useYn === 'Y'), off: all.filter((t) => t.useYn !== 'Y') };
}

/*
 * 고른 부분을 {{code}}로(받은 전체 코드에서 캠페인마다 바뀌는 값). 같은 글자가 여러 군데(링크 주소와 이미지 주소)에 있으면 모두 바꾼다.
 * 결과는 { html, count, short } 또는 { error }. 고른 것이 없거나 공백뿐이거나 이미 {{code}}가 섞였으면 바꾸지 않는다.
 * short는 고른 글자가 CODE_PICK_MIN자 미만(막지 않고 알리기만 한다)
 */
export function replaceWithCode(html, start, end) {
  const s = String(html ?? '');
  const from = Math.max(0, Math.min(start ?? 0, end ?? 0));
  const to = Math.min(s.length, Math.max(start ?? 0, end ?? 0));
  const picked = s.slice(from, to);
  if (!picked.trim()) return { error: '캠페인마다 바뀌는 부분(코드 값)을 먼저 끌어서 골라 주세요.' };
  if (picked.includes('{{') || picked.includes('}}')) return { error: `이미 ${CODE_PLACEHOLDER}가 들어간 부분이에요. 코드 값만 골라 주세요.` };
  const parts = s.split(picked);
  return { html: parts.join(CODE_PLACEHOLDER), count: parts.length - 1, short: len(picked) < CODE_PICK_MIN };
}

/* 바꾼 뒤 안내. 짧게 골랐으면 엉뚱한 자리까지 바뀌었을 수 있다고 한 번 더 알린다 */
export function replacedText(out) {
  const done = `고른 글자 ${out.count}군데를 ${CODE_PLACEHOLDER}로 바꿨어요.`;
  return out.short ? `${done} 고른 글자가 ${CODE_PICK_MIN}자 미만이라 엉뚱한 자리까지 바뀌었을 수 있어요. HTML을 확인하고, 아니면 되돌리기를 눌러요.` : done;
}

export const placeholderCount = (html) => String(html ?? '').split(CODE_PLACEHOLDER).length - 1;

export function serverTemplateErrors(err, nameText) {
  const fields = err?.fields && typeof err.fields === 'object' ? err.fields : {};
  if (Object.keys(fields).some((k) => fields[k])) return fields;
  if (err?.code === 'REVIEW045') return { name: nameText };
  return {};
}

/* 폼 아래 일반 안내에 보일 글. 같은 문구를 이미 칸 아래에 붙였으면 ''(두 번 보이지 않게) */
export const formErrorText = (fieldErrors, text) => (Object.values(fieldErrors ?? {}).includes(text) ? '' : text);
