/**
 * @파일명 : sponsorTemplates
 * @설명 : 협찬 코드 템플릿 관리 화면 규칙(순수 함수, T-40de·T-139b). 리뷰 사이트마다 하나로 고정인 협찬 코드 HTML을 사이트 이름과 함께 등록한다.
 *        폼 검사·본문(서버 sponsortemplates.Input과 같은 정리·한도), 쓰는 중/꺼짐 나누기.
 *        템플릿 HTML은 화면에 글자로만 넣는다(그리지 않는다): 그 안의 추적 이미지·링크를 브라우저가 부르면 트래픽 집계가 바뀐다.
 */

/* T-139a 전 템플릿의 코드 자리. 서버는 이것이 든 HTML을 받지 않고, 들어 있던 템플릿은 마이그레이션 00022가 껐다 */
const OLD_PLACEHOLDER = '{{code}}';
export const TEMPLATE_LIMITS = { name: 50, html: 8000 };

const len = (s) => [...String(s ?? '')].length;
const oneSpace = (s) => String(s ?? '').trim().split(/\s+/).filter(Boolean).join(' ');

export const emptyTemplateForm = () => ({ name: '', html: '' });

export const templateForm = (t) => ({ name: t?.name ?? '', html: t?.html ?? '' });

/* 서버와 같은 한도: 이름 1~50자(공백은 한 칸으로), HTML 8000자까지. HTML의 내용({{code}}, 링크·이미지)은 서버가 본다. 괜찮으면 빈 객체 */
export function templateErrors(form) {
  const errors = {};
  const name = oneSpace(form.name);
  if (!name) errors.name = '이름을 적어 주세요.';
  else if (len(name) > TEMPLATE_LIMITS.name) errors.name = `이름은 ${TEMPLATE_LIMITS.name}자까지예요.`;
  const html = String(form.html ?? '').trim();
  if (!html) errors.html = '사이트에서 받은 협찬 코드 HTML을 붙여 넣어 주세요.';
  else if (len(html) > TEMPLATE_LIMITS.html) errors.html = `HTML은 ${TEMPLATE_LIMITS.html}자까지예요.`;
  return errors;
}

/* POST·PUT 본문(PUT도 전체) */
export const templateBody = (form) => ({ name: oneSpace(form.name), html: String(form.html ?? '').trim() });

export const sameTemplate = (t, form) => JSON.stringify(templateBody(templateForm(t))) === JSON.stringify(templateBody(form));

export const byName = (a, b) => String(a.name ?? '').localeCompare(String(b.name ?? ''), 'ko');

/* 서버 목록을 쓰는 중(useYn Y)과 꺼짐으로 나누고 저마다 이름 순 */
export function splitTemplates(list) {
  const all = Array.isArray(list) ? [...list].sort(byName) : [];
  return { active: all.filter((t) => t.useYn === 'Y'), off: all.filter((t) => t.useYn !== 'Y') };
}

/* 코드 자리가 있어 꺼진 옛 템플릿인지. 고칠 수 없으므로 새로 등록하라고 알린다 */
export const isOldPlaceholderTemplate = (t) => t?.useYn !== 'Y' && String(t?.html ?? '').includes(OLD_PLACEHOLDER);

/* 쓰는 템플릿이 하나도 없는데 코드 자리 때문에 꺼진 것이 있으면, 꺼진 목록을 펼치지 않아도 보이게 알린다 */
export const OLD_TEMPLATES_TEXT = '전에 만든 템플릿은 코드 자리가 있어 꺼 두었어요. 사이트 이름과 HTML로 다시 등록해 주세요.';
export const oldTemplatesNotice = ({ active, off }) => (active.length === 0 && off.some(isOldPlaceholderTemplate) ? OLD_TEMPLATES_TEXT : '');

export function serverTemplateErrors(err, nameText) {
  const fields = err?.fields && typeof err.fields === 'object' ? err.fields : {};
  if (Object.keys(fields).some((k) => fields[k])) return fields;
  if (err?.code === 'REVIEW045') return { name: nameText };
  return {};
}

/* 폼 아래 일반 안내에 보일 글. 까닭이 모두 칸 아래에 붙었으면 ''. 폼에 없는 칸의 오류가 있으면 보인다 */
export function formErrorText(fieldErrors, text) {
  const keys = Object.keys(fieldErrors ?? {}).filter((k) => fieldErrors[k]);
  return keys.length > 0 && keys.every((k) => k in TEMPLATE_LIMITS) ? '' : text;
}
