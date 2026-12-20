/**
 * @파일명 : sponsors
 * @설명 : 협찬처(T-40ao) 화면 규칙(순수 함수). 관리자 폼 검사·본문·바뀐 칸만 담는 PATCH, 순서 바꾸기, 배너 파일 검사,
 *        리뷰 입력의 협찬처 고르기, 초안 맨 위 배너 블록(sponsorBanner)의 링크와 복사용 한 줄.
 *        한도는 서버(internal/review/sponsors)와 같다: 이름 1~50자(공백은 하나로), 링크 http·https 한 줄 500자, 문구 한 줄 300자,
 *        배너 JPEG·PNG·GIF·WebP 2MB(2*1024*1024바이트, 서버 MaxBannerBytes = 2 << 20, 넘으면 거절). 이름·문구·링크는 화면에 React 글로만 넣는다.
 */
import { safeHref } from './draftReport.js';

export const SPONSOR_LIMITS = { name: 50, linkUrl: 500, sponsorText: 300 };
const MB = 1024 * 1024;
export const BANNER_MAX_BYTES = 2 * MB;
export const BANNER_TYPES = ['image/jpeg', 'image/png', 'image/gif', 'image/webp'];
export const BANNER_ACCEPT = BANNER_TYPES.join(',');

const len = (s) => [...String(s ?? '')].length;
const squash = (s) => String(s ?? '').trim().split(/\s+/).filter(Boolean).join(' ');
/* 줄바꿈·탭 같은 제어 문자(서버 oneLine과 같다) */
const CONTROL = new RegExp('[\\u0000-\\u001f\\u007f-\\u009f]');

export const emptySponsorForm = () => ({ name: '', linkUrl: '', sponsorText: '', activeYn: 'Y' });

export const sponsorForm = (s) => ({
  name: s?.name ?? '', linkUrl: s?.linkUrl ?? '', sponsorText: s?.sponsorText ?? '', activeYn: s?.activeYn === 'N' ? 'N' : 'Y',
});

/* 서버 ValidLink와 같다: http·https에 호스트가 있고, 한 줄, 공백·"·<·> 없음, 500자까지 */
export function validLink(value) {
  const s = String(value ?? '');
  if (len(s) > SPONSOR_LIMITS.linkUrl || CONTROL.test(s) || /[ "<>]/.test(s)) return false;
  try {
    const u = new URL(s);
    return (u.protocol === 'http:' || u.protocol === 'https:') && u.host !== '';
  } catch {
    return false;
  }
}

/* 괜찮으면 빈 객체 */
export function sponsorErrors(form) {
  const errors = {};
  const name = squash(form.name);
  if (!name) errors.name = '이름을 적어 주세요.';
  else if (len(name) > SPONSOR_LIMITS.name) errors.name = `이름은 ${SPONSOR_LIMITS.name}자까지예요.`;
  const link = String(form.linkUrl ?? '').trim();
  if (link && !validLink(link)) errors.linkUrl = `http:// 나 https:// 로 시작하는 주소를 한 줄로 ${SPONSOR_LIMITS.linkUrl}자까지 적어 주세요.`;
  const text = String(form.sponsorText ?? '').trim();
  if (CONTROL.test(text)) errors.sponsorText = '문구는 한 줄로 적어 주세요.';
  else if (len(text) > SPONSOR_LIMITS.sponsorText) errors.sponsorText = `문구는 ${SPONSOR_LIMITS.sponsorText}자까지예요.`;
  return errors;
}

/* 만들기 본문. 순서는 보내지 않아 서버가 맨 뒤에 둔다 */
export const sponsorBody = (form) => ({
  name: squash(form.name), linkUrl: String(form.linkUrl ?? '').trim(), sponsorText: String(form.sponsorText ?? '').trim(), activeYn: form.activeYn,
});

/* 고치기 PATCH: 바뀐 칸만. 빈 링크·문구는 빈 글자로 보내 지운다. 바뀐 것이 없으면 null */
export function sponsorPatch(sponsor, form) {
  const before = sponsorBody(sponsorForm(sponsor));
  const after = sponsorBody(form);
  const body = {};
  for (const key of Object.keys(after)) if (after[key] !== before[key]) body[key] = after[key];
  return Object.keys(body).length ? body : null;
}

/*
 * index를 delta만큼 옮길 수 있는지. 서버 목록은 켜진 것이 먼저라, 켜진 것과 꺼진 것은 서로 넘나들지 않고 같은 묶음 안에서만 옮긴다
 * (넘나들면 다시 읽을 때 제자리로 돌아간 것처럼 보인다)
 */
export function canMove(list, index, delta) {
  const to = index + delta;
  if (!Array.isArray(list) || index < 0 || index >= list.length || to < 0 || to >= list.length) return false;
  return (list[index].activeYn ?? 'Y') === (list[to].activeYn ?? 'Y');
}

/*
 * 목록의 index를 delta만큼 옮긴 뒤 위에서부터 1, 2, …로 순서를 다시 매기고, 순서가 바뀐 협찬처만 [{ sponsorId, sortOrder }]로.
 * 서버 목록은 켜진 것이 순서대로 먼저라 화면 순서 그대로 매긴다. 못 옮기면(끝이거나 켬/끔 묶음을 넘으면) null
 */
export function reorderPatches(list, index, delta) {
  const to = index + delta;
  if (!canMove(list, index, delta)) return null;
  const next = [...list];
  const [item] = next.splice(index, 1);
  next.splice(to, 0, item);
  return next
    .map((s, i) => ({ sponsorId: s.sponsorId, sortOrder: i + 1, before: s.sortOrder }))
    .filter((p) => p.sortOrder !== p.before)
    .map(({ sponsorId, sortOrder }) => ({ sponsorId, sortOrder }));
}

/* 배너를 보내기 전 검사. 형식은 브라우저가 아는 type으로만 거르고(빈 type은 서버 판별에 맡긴다), 크기는 2MB. 괜찮으면 null */
export function bannerFileError(file) {
  if (!file) return '배너 파일을 골라 주세요.';
  if (file.type && !BANNER_TYPES.includes(file.type)) return '배너는 JPEG·PNG·GIF·WebP 사진만 올릴 수 있어요.';
  if (!file.size) return '빈 파일이에요. 다른 파일을 골라 주세요.';
  if (file.size > BANNER_MAX_BYTES) return `배너는 2MB까지예요. 고른 파일은 ${overSizeText(file.size, BANNER_MAX_BYTES)}예요.`;
  return null;
}

/*
 * 한도를 넘은 크기는 한도보다 큰 숫자로 보인다. sizeText가 반올림으로 한도 이하 숫자가 되면(2MB+1바이트가 "2.0MB")
 * 올림으로 바꾼다: 1MB 위는 소수 둘째 자리("2.01MB"), 아래는 KB 정수. 올린 값은 늘 실제 크기 이상이라 한도보다 크다
 */
export function overSizeText(bytes, limit) {
  const n = Number(bytes) || 0;
  const text = sizeText(n);
  if (n <= limit) return text;
  const shown = Number.parseFloat(text) * (text.endsWith('MB') ? MB : 1024);
  if (shown > limit) return text;
  return n < MB ? `${Math.ceil(n / 1024)}KB` : `${(Math.ceil((n / MB) * 100) / 100).toFixed(2)}MB`;
}

/* 바이트를 KB·MB로. 1MB 아래는 KB 정수, 위는 소수 한 자리(반올림) */
export function sizeText(bytes) {
  const n = Number(bytes) || 0;
  if (n < MB) return `${Math.max(1, Math.round(n / 1024))}KB`;
  return `${(n / MB).toFixed(1)}MB`;
}

/* 서버 협찬처 오류 코드(REVIEW036~040)와 화면 안내는 messages.js ADMIN_MESSAGES에 둔다 */

/* 리뷰가 고른 협찬처를 목록에서. 없으면(꺼졌거나 지금 목록에 없음) null */
export const findSponsor = (list, sponsorId) => (sponsorId ? (list ?? []).find((s) => s.sponsorId === sponsorId) ?? null : null);

/* 협찬 문구 칸의 자리표시: 고른 협찬처의 문구, 없으면 서버 기본 문구를 쓴다는 안내 */
export const DEFAULT_SPONSOR_HINT = '비워 두면 서버 기본 문구를 초안 맨 위에 넣어요.';
export function sponsorTextHint(choice) {
  const text = String(choice?.sponsorText ?? '').trim();
  if (text) return { placeholder: text, hint: `비워 두면 ${choice.name}의 문구(자리표시 글)를 초안 맨 위에 넣어요.` };
  if (choice) return { placeholder: '', hint: `${choice.name}에 문구가 없어 비워 두면 서버 기본 문구를 넣어요.` };
  return { placeholder: '', hint: DEFAULT_SPONSOR_HINT };
}

/* 초안 맨 위 배너 블록을 그릴 값: { name, href(http·https만, 아니면 null), file } */
export function bannerView(block) {
  return {
    name: String(block?.name ?? '').trim(),
    href: safeHref(block?.linkUrl),
    file: String(block?.bannerFile ?? '').trim(),
  };
}

/* "글 복사"의 배너 자리 한 줄 */
export const bannerMarker = (block) => `[협찬 배너 · ${bannerView(block).file || '00_협찬배너'}]`;

/*
 * 협찬 코드(T-40ba·T-40bb): 캠페인(리뷰)마다 다른 "블로그 트래픽 확인코드" HTML. 서버(blocks.CleanSponsorCode)가 거르고 거른 값을 돌려준다.
 * 화면은 코드를 그리지 않는다: 그 안의 추적 이미지·링크를 브라우저가 부르면 트래픽 집계가 바뀌므로 글자로만 다룬다.
 * 한도는 서버와 같다(MaxSponsorCode 8000자, 코드 포인트로 셈).
 */
export const SPONSOR_CODE_LIMIT = 8000;
export const SPONSOR_CODE_HINT = "캠페인 페이지 '블로그 트래픽 확인코드'의 'HTML코드로 삽입' 탭 코드를 붙여 넣어 주세요. 캠페인마다 코드가 달라요.";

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
