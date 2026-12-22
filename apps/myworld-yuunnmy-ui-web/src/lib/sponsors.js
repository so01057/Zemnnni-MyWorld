/**
 * @파일명 : sponsors
 * @설명 : 협찬 코드 화면 규칙(순수 함수). 협찬은 리뷰마다 붙여 넣는 협찬 코드 하나다(T-40bo, 협찬처·협찬 문구·배너는 없앴다).
 *        리뷰 입력의 코드 칸 검사·요약, 초안 맨 위 코드 블록(sponsorBanner + code)의 자리 표시와 복사용 한 줄.
 */
const len = (s) => [...String(s ?? '')].length;

/*
 * 협찬 코드(T-40ba·T-40bb): 캠페인(리뷰)마다 다른 "블로그 트래픽 확인코드" HTML. 서버(blocks.CleanSponsorCode)가 거르고 거른 값을 돌려준다.
 * 화면은 코드를 그리지 않는다: 그 안의 추적 이미지·링크를 브라우저가 부르면 트래픽 집계가 바뀌므로 글자로만 다룬다.
 * 한도는 서버와 같다(MaxSponsorCode 8000자, 코드 포인트로 셈).
 */
export const SPONSOR_CODE_LIMIT = 8000;
export const SPONSOR_CODE_LABEL = '협찬 코드(있으면 붙여 넣기)';
export const SPONSOR_CODE_HINT = "캠페인 페이지의 'HTML코드로 삽입' 코드를 그대로 붙여 넣어 주세요. 캠페인마다 달라요. 확정 전에 넣어 주세요.";

export const codeLength = (code) => len(code);

/* 화면 검사. 서버가 다시 거르고 링크·이미지가 없으면 400(errors.sponsorCode)으로 알린다. 괜찮으면 null */
export function sponsorCodeError(code) {
  if (len(code) > SPONSOR_CODE_LIMIT) return `협찬 코드는 ${SPONSOR_CODE_LIMIT}자까지예요.`;
  return null;
}

const hostOf = (value) => {
  try {
    return new URL(value).hostname.toLowerCase();
  } catch {
    return '';
  }
};

const attrValues = (code, tag, attr) => {
  const out = [];
  const tagRe = new RegExp(`<${tag}\\b[^>]*>`, 'gi');
  const attrRe = new RegExp(`\\s${attr}\\s*=\\s*("([^"]*)"|'([^']*)'|([^\\s>]+))`, 'i');
  for (const m of String(code ?? '').matchAll(tagRe)) {
    const a = m[0].match(attrRe);
    if (a) out.push(a[2] ?? a[3] ?? a[4] ?? '');
  }
  return out;
};

/*
 * 거른 코드를 읽기만 해서 { linkHost, links, images }. 서버 SummarizeSponsorCode와 같은 규칙:
 * linkHost는 첫 링크의 host, 링크가 없으면 첫 이미지의 host. 서버가 거른 코드(속성은 큰따옴표)를 읽는 용도라 정규식으로 충분하다
 */
export function sponsorCodeSummary(code) {
  const hrefs = attrValues(code, 'a', 'href');
  const srcs = attrValues(code, 'img', 'src');
  return { linkHost: hostOf(hrefs[0]) || hostOf(srcs[0]), links: hrefs.length, images: srcs.length };
}

/* 리뷰 입력에서 저장된 코드 요약 한 줄 */
export function sponsorCodeSummaryText(code) {
  const { linkHost, images } = sponsorCodeSummary(code);
  return linkHost ? `코드 있음(링크 ${linkHost}, 이미지 ${images}개)` : `코드 있음(이미지 ${images}개)`;
}

/* 초안 sponsorBanner 블록이 협찬 코드를 담았는지 */
export const hasSponsorCode = (block) => block?.type === 'sponsorBanner' && typeof block.code === 'string' && block.code.trim() !== '';

/* 초안의 코드 자리 표시 한 줄. host는 서버 codeSummary를 먼저, 없으면 코드에서 읽는다 */
export function sponsorCodeLabel(block) {
  const host = String(block?.codeSummary?.linkHost ?? '').trim() || sponsorCodeSummary(block?.code).linkHost;
  return host ? `협찬 코드 · ${host} · 글 복사·오토 포스팅 때 그대로 들어가요` : '협찬 코드 · 글 복사·오토 포스팅 때 그대로 들어가요';
}

/* "글 복사"의 일반 글(text/plain)에 들어가는 코드 자리 한 줄 */
export const SPONSOR_CODE_PLAIN = '[협찬 코드: HTML 복사로 들어가요]';

/*
 * 협찬 고르기(T-40de). 리뷰의 협찬은 세 가지 가운데 하나다.
 *   none      협찬 없음
 *   template  관리자가 등록한 사이트 템플릿(sponsorTemplateId)과 캠페인 코드 값(sponsorCodeValue). 서버가 {{code}}에 넣어 합친다
 *   paste     사이트에서 받은 코드를 통째로 붙여 넣기(sponsorCode, 예전 방식)
 * 고르기 값은 'none' | 'paste' | 't:<templateId>'. 고를 사이트가 하나도 없으면 고르기 없이 붙여 넣기 칸만 둔다(예전 화면).
 */
export const SPONSOR_NONE = 'none';
export const SPONSOR_PASTE = 'paste';
export const SPONSOR_MODES = [SPONSOR_NONE, 'template', SPONSOR_PASTE];
const TEMPLATE_PREFIX = 't:';

export const CODE_VALUE_LIMIT = 200;
const CODE_VALUE_RE = /^[A-Za-z0-9._~=%+/-]+$/;

/* 서버 blocks.CheckCodeValue와 같은 규칙: 1~200자, 영문·숫자·._~-=%+/만. 괜찮으면 null */
export function codeValueError(value) {
  const v = String(value ?? '').trim();
  if (!v) return '코드 값을 넣어 주세요.';
  if (len(v) > CODE_VALUE_LIMIT || !CODE_VALUE_RE.test(v)) return `코드 값은 ${CODE_VALUE_LIMIT}자까지 영문, 숫자, ._~-=%+/ 만 넣을 수 있어요.`;
  return null;
}

/* 서버 리뷰의 협찬을 폼 칸으로. 템플릿으로 만든 리뷰는 template, 코드만 있으면 paste(전에 직접 넣은 리뷰), 없으면 none */
export function sponsorFormFromReview(review) {
  const templateId = review?.sponsorTemplateId ?? '';
  const code = review?.sponsorCode ?? '';
  return {
    sponsorMode: templateId ? 'template' : code ? SPONSOR_PASTE : SPONSOR_NONE,
    sponsorTemplateId: templateId,
    sponsorCodeValue: review?.sponsorCodeValue ?? '',
    sponsorCode: code,
  };
}

export const sponsorChoice = (form) => (form.sponsorMode === 'template' && form.sponsorTemplateId ? `${TEMPLATE_PREFIX}${form.sponsorTemplateId}` : form.sponsorMode === SPONSOR_PASTE ? SPONSOR_PASTE : SPONSOR_NONE);

/* 고르기를 바꾼 폼. 다른 방식의 칸 값은 남겨 둔다(다시 고르면 그대로). 본문은 고른 방식의 칸만 담는다 */
export function applySponsorChoice(form, choice) {
  if (String(choice).startsWith(TEMPLATE_PREFIX)) {
    const id = String(choice).slice(TEMPLATE_PREFIX.length);
    return { ...form, sponsorMode: 'template', sponsorTemplateId: id, sponsorCodeValue: id === form.sponsorTemplateId ? form.sponsorCodeValue : '' };
  }
  return { ...form, sponsorMode: choice === SPONSOR_PASTE ? SPONSOR_PASTE : SPONSOR_NONE };
}

/*
 * 고르기 목록 [{ value, label, templateId, codeHint, off }]. 협찬 없음 → 사이트들(순서대로) → 직접 붙여 넣기.
 * 리뷰가 쓴 템플릿이 목록에 없으면(꺼짐) 그 이름으로 한 줄 더 둔다(off: true). 그 템플릿은 코드 값을 새로 넣을 수 없다.
 * 목록을 아직 모르면(templates가 배열이 아님) 꺼졌는지 모르므로 이름만 둔다
 */
export function sponsorOptions(templates, review) {
  const list = [...(Array.isArray(templates) ? templates : [])].sort((a, b) => (a.sortOrder ?? 0) - (b.sortOrder ?? 0));
  const sites = list.map((t) => ({ value: `${TEMPLATE_PREFIX}${t.templateId}`, label: t.name, templateId: t.templateId, codeHint: t.codeHint ?? '', off: false }));
  const savedId = review?.sponsorTemplateId;
  if (savedId && !list.some((t) => t.templateId === savedId)) {
    const off = Array.isArray(templates);
    const name = review.sponsorTemplateName || '고른 템플릿';
    sites.push({ value: `${TEMPLATE_PREFIX}${savedId}`, label: off ? `${name} (꺼짐)` : name, templateId: savedId, codeHint: '', off });
  }
  return [{ value: SPONSOR_NONE, label: '협찬 없음' }, ...sites, { value: SPONSOR_PASTE, label: '직접 붙여 넣기' }];
}

/* 고를 사이트가 있어 고르기를 보일지. 없으면 붙여 넣기 칸만(예전 화면) */
export const showsSponsorChoice = (options) => options.some((o) => o.templateId);

/*
 * 협찬을 비교하는 한 값: 없음 | 템플릿(id, 값) | 붙여 넣기(코드). 붙여 넣기 칸이 비면 없음과 같다.
 * template인데 id가 없으면 없음으로 본다(고르기에서 생기지 않는다)
 */
export function sponsorState(form) {
  if (form.sponsorMode === 'template' && form.sponsorTemplateId) return { mode: 'template', id: form.sponsorTemplateId, value: String(form.sponsorCodeValue ?? '').trim() };
  const code = String(form.sponsorCode ?? '').trim();
  if (form.sponsorMode === SPONSOR_PASTE && code) return { mode: SPONSOR_PASTE, code };
  return { mode: SPONSOR_NONE };
}

/* 만들기 본문에 넣을 협찬 칸. 없음이면 빈 객체 */
export function sponsorCreateFields(form) {
  const s = sponsorState(form);
  if (s.mode === 'template') return { sponsorTemplateId: s.id, sponsorCodeValue: s.value };
  if (s.mode === SPONSOR_PASTE) return { sponsorCode: s.code };
  return {};
}

/*
 * PATCH 본문에 넣을 협찬 칸(바뀌었을 때만). 템플릿은 id와 값을 함께(서버는 하나만 오면 400), 붙여 넣기는 sponsorCode,
 * 없음으로 바꾸면 sponsorCode: null(서버가 코드와 템플릿 칸을 모두 비운다). 같으면 빈 객체
 */
export function sponsorPatchFields(before, form) {
  const a = sponsorState(before);
  const b = sponsorState(form);
  if (JSON.stringify(a) === JSON.stringify(b)) return {};
  if (b.mode === SPONSOR_NONE) return { sponsorCode: null };
  return sponsorCreateFields(form);
}

/* 협찬 칸 검사. { 칸: 문구 } */
export function sponsorErrors(form) {
  if (form.sponsorMode === 'template') {
    const msg = codeValueError(form.sponsorCodeValue);
    return msg ? { sponsorCodeValue: msg } : {};
  }
  if (form.sponsorMode === SPONSOR_PASTE) {
    const msg = sponsorCodeError(form.sponsorCode);
    return msg ? { sponsorCode: msg } : {};
  }
  return {};
}
