/**
 * @파일명 : copyDraft
 * @설명 : 초안을 네이버 블로그 글쓰기에 붙여 넣을 글로 바꾸는 순수 함수(T-40an). 같은 초안을 text/html과 text/plain 두 가지로 만든다.
 *        문단은 화면과 같은 허용 목록(sanitizeHtml)으로 걸러 서식(정렬·굵게·글자색 인라인 style)째, 소제목은 h3, 인용은 blockquote, 구분선은 hr.
 *        사진은 이미지를 넣지 않고(네이버가 외부 이미지를 막는다) 그 자리에 "[사진 n · 0n_이름.jpg]" 한 줄을 둔다.
 *        n과 파일 이름은 사진 zip(GET .../photos.zip?draftVersion=, yuunnmy.md)의 순서·이름과 같다: 초안 사진 블록에 처음 나온 순서,
 *        안 쓴 사진은 그 뒤에 사진 순서로, 이름은 내보내기 이름의 번호만 그 순서로 바꾼 것(서버 reviews.PhotosZip·FileName).
 *        콜라주(imageGroup)·슬라이드(imageStrip)는 files 순서대로 사진 자리 줄을 넣고 앞에 "[여기 사진 n장은 콜라주로 묶어 주세요]" 안내 줄을 둔다(T-40bz).
 *        지도 블록은 "[지도: 가게 이름 · 주소]" 한 줄(네이버 에디터의 장소 버튼으로 넣으라는 뜻). 글은 모두 이스케이프해 태그가 살아나지 않는다.
 *        협찬 코드(code, T-40bb)를 담은 맨 위 sponsorBanner 블록은 HTML 맨 위에 서버가 거른 코드를 그대로 넣고, 일반 글에는 "[협찬 코드: HTML 복사로 들어가요]" 한 줄.
 *        예전 초안의 협찬처 배너(코드 없는 sponsorBanner)는 넣지 않는다(T-40bo, 협찬처를 없앴다).
 *        초안 태그(tags, T-40db)가 있으면 글 끝에 "#태그 #태그" 한 줄을 가운데 정렬 문단으로 붙인다(서버 내보내기 blocks.TagsBlock과 같은 모양).
 *        "태그 복사"는 그 한 줄만(tagsClipboard).
 */
import { draftTags, hashtagLine } from './draftTags.js';
import { sanitizeHtml } from './sanitize.js';
import { imageFiles, imageSetNotice, isImageSet } from './imageSet.js';
import { placeView } from './place.js';
import { SPONSOR_CODE_PLAIN, hasSponsorCode } from './sponsors.js';

/* 서버 reviews.imageTypes와 같은 목록: 사진을 놓는 블록 */
const IMAGE_TYPES = new Set(['image', 'imageGroup', 'imageStrip']);

const HTML_ESCAPES = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' };
export const escapeHtml = (text) => String(text ?? '').replace(/[&<>"']/g, (c) => HTML_ESCAPES[c]);

const NAMED = { amp: '&', lt: '<', gt: '>', quot: '"', apos: "'", nbsp: ' ' };

/* 문자 참조를 글자로. 모르는 이름은 그대로 둔다 */
export function decodeEntities(text) {
  return String(text ?? '').replace(/&(#\d{1,7}|#x[0-9a-f]{1,6}|[a-z][a-z0-9]{1,31});/gi, (whole, ref) => {
    if (ref[0] !== '#') return NAMED[ref.toLowerCase()] ?? whole;
    const code = ref[1] === 'x' || ref[1] === 'X' ? parseInt(ref.slice(2), 16) : parseInt(ref.slice(1), 10);
    return code > 0 && code <= 0x10ffff ? String.fromCodePoint(code) : whole;
  });
}

/* 걸러진 문단 html을 글로: <br>은 줄바꿈, 문단 끝은 줄바꿈, 나머지 태그는 뗀다 */
export function htmlToPlain(html) {
  const text = sanitizeHtml(html)
    .replace(/<br>/g, '\n')
    .replace(/<\/p>/g, '\n')
    .replace(/<[^>]*>/g, '');
  return decodeEntities(text).replace(/\n+$/, '');
}

/* 내보내기 이름의 앞 번호만 n으로 바꾼다(서버 FileName의 "%02d_줄기.확장자") */
export const zipName = (fileName, n) => `${String(n).padStart(2, '0')}_${String(fileName ?? '').replace(/^\d+_/, '')}`;

/*
 * 사진 zip과 같은 순서·이름. 돌려주는 Map은 초안 블록의 파일 이름(사진의 fileName) → { n, name }.
 * photos는 리뷰 응답의 사진 목록(사진 순서대로).
 */
export function photoNumbers(blocks, photos) {
  const list = Array.isArray(photos) ? photos : [];
  const known = new Set(list.map((p) => p.fileName));
  const order = [];
  for (const b of Array.isArray(blocks) ? blocks : []) {
    if (!IMAGE_TYPES.has(b?.type)) continue;
    /* 서버 blocks.PhotoFiles: image는 file, 묶음은 files 뒤에 file */
    const files = b.type === 'image' ? [b.file] : [...(Array.isArray(b.files) ? b.files : []), ...(b.file ? [b.file] : [])];
    for (const f of files) {
      const file = String(f ?? '').trim();
      if (known.has(file) && !order.includes(file)) order.push(file);
    }
  }
  for (const p of list) if (!order.includes(p.fileName)) order.push(p.fileName);
  return new Map(order.map((file, i) => [file, { n: i + 1, name: zipName(file, i + 1) }]));
}

/* 사진 자리 한 줄. 이 리뷰에 없는 사진이면 번호 없이 이름만 */
export function photoMarker(file, numbers) {
  const hit = numbers.get(String(file ?? '').trim());
  return hit ? `[사진 ${hit.n} · ${hit.name}]` : `[사진 없음 · ${String(file ?? '').trim()}]`;
}

export function placeMarker(block) {
  const view = placeView(block);
  if (!view) return null;
  return view.address ? `[지도: ${view.name} · ${view.address}]` : `[지도: ${view.name}]`;
}

/* 블록 하나 → { html, plain }. 붙일 것이 없으면 null */
function blockParts(block, numbers) {
  switch (block?.type) {
    case 'text': {
      const html = sanitizeHtml(block.html);
      const plain = htmlToPlain(block.html);
      if (!plain.trim()) return null;
      return { html: /^<p[\s>]/.test(html) ? html : `<p>${html}</p>`, plain };
    }
    case 'heading': {
      const text = String(block.text ?? '').trim();
      return text ? { html: `<h3>${escapeHtml(text)}</h3>`, plain: text } : null;
    }
    case 'quote': {
      const text = String(block.text ?? '').trim();
      return text ? { html: `<blockquote><p>${escapeHtml(text)}</p></blockquote>`, plain: `“${text}”` } : null;
    }
    case 'divider':
      return { html: '<hr>', plain: '────────' };
    case 'place': {
      const line = placeMarker(block);
      return line ? { html: `<p>${escapeHtml(line)}</p>`, plain: line } : null;
    }
    case 'sponsorBanner':
      /* 서버(blocks.CleanSponsorCode)가 거른 코드. 캠페인이 준 그대로여야 사이트의 확인이 통과하므로 바꾸지 않는다 */
      return hasSponsorCode(block) ? { html: block.code.trim(), plain: SPONSOR_CODE_PLAIN } : null;
    case 'imageGroup':
    case 'imageStrip': {
      const files = imageFiles(block);
      if (files.length === 0) return null;
      const lines = [imageSetNotice(block), ...files.map((f) => photoMarker(f, numbers))];
      return { html: lines.map((l) => `<p>${escapeHtml(l)}</p>`).join('\n'), plain: lines.join('\n') };
    }
    default:
      if (IMAGE_TYPES.has(block?.type)) {
        const line = photoMarker(block.file, numbers);
        return { html: `<p>${escapeHtml(line)}</p>`, plain: line };
      }
      return null;
  }
}

/*
 * 초안 본문 → { html, plain, photoCount, hasCode }. hasCode는 협찬 코드가 있을 때다. 제목은 넣지 않는다(네이버 글쓰기의 제목 칸에 따로 붙인다, "제목 복사").
 * 협찬 코드는 서버가 맨 위에 넣었으므로 그대로 맨 위에 온다.
 */
export function draftClipboard(draft, photos) {
  const blocks = Array.isArray(draft?.blocks) ? draft.blocks : [];
  const numbers = photoNumbers(blocks, photos);
  const parts = blocks.map((b) => blockParts(b, numbers)).filter(Boolean);
  const tags = tagsClipboard(draft);
  if (tags) parts.push(tags);
  return {
    html: parts.map((p) => p.html).join('\n'),
    plain: parts.map((p) => p.plain).join('\n\n'),
    photoCount: blocks.reduce((n, b) => n + (isImageSet(b) ? imageFiles(b).length : IMAGE_TYPES.has(b?.type) ? 1 : 0), 0),
    hasCode: blocks.some(hasSponsorCode),
  };
}

/* 해시태그 한 줄 { html, plain }. 태그가 없으면 null */
export function tagsClipboard(draft) {
  const line = hashtagLine(draftTags(draft));
  return line ? { html: `<p style="text-align:center">${escapeHtml(line)}</p>`, plain: line } : null;
}

export const COPIED_TEXT = '복사했어요. 네이버 글쓰기에 붙여 넣고 [사진 n] 자리에 사진을 넣어 주세요.';
export const CODE_COPIED_TEXT = '맨 위 협찬 코드도 HTML로 함께 들어갔어요.';
export const copiedText = (hasCode = false) => (hasCode ? `${COPIED_TEXT} ${CODE_COPIED_TEXT}` : COPIED_TEXT);
export const TITLE_COPIED_TEXT = '제목을 복사했어요. 네이버 글쓰기의 제목 칸에 붙여 넣어 주세요.';
export const TAGS_COPIED_TEXT = '태그를 복사했어요. 글 끝에 붙여 넣으면 네이버가 해시태그를 글 태그로 써요.';
export const COPY_FAILED_TEXT = '이 브라우저에서는 복사하지 못했어요. 미리보기 글을 직접 골라 복사해 주세요.';

