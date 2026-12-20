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
