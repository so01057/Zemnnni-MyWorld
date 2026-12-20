/**
 * @파일명 : draftEdit
 * @설명 : 초안 고치기의 편집 상태 계산(순수 함수). 블록 옮기기·지우기·더하기, 글 블록의 굵게·가운데 정렬.
 *        화면은 key를 붙인 블록 배열을 들고 있다가 저장할 때 key를 떼고 서버 블록 포맷({type, html|file|text})으로 보낸다.
 *        정리·검사(협찬 문구 맨 위, 사진 이름, 길이)는 서버가 한다.
 */

let seq = 0;
const nextKey = () => `b${(seq += 1)}`;

/* 블록 종류마다 서버가 읽는 칸만 남긴다 */
function plain(block) {
  switch (block.type) {
    case 'text': return { type: 'text', html: block.html ?? '' };
    case 'image': return { type: 'image', file: block.file ?? '' };
    case 'quote':
    case 'heading': return { type: block.type, text: block.text ?? '' };
    case 'divider': return { type: 'divider' };
    /* 지도는 서버가 리뷰의 장소로 다시 채운다. 화면은 자리만 옮기거나 지운다 */
    case 'place': return { type: 'place', name: block.name ?? '', address: block.address ?? '', link: block.link ?? '', mapx: block.mapx ?? '', mapy: block.mapy ?? '' };
    /* 협찬 배너는 서버가 협찬처의 지금 값으로 맨 위에 다시 넣는다. 화면은 받은 그대로 돌려준다 */
    case 'sponsorBanner': {
      /* 협찬 코드(T-40bb)를 담은 블록은 코드째 돌려준다(서버가 리뷰의 지금 코드로 다시 넣는다) */
      if (typeof block.code === 'string' && block.code.trim()) {
        const out = { type: 'sponsorBanner', name: block.name ?? '', code: block.code };
        if (block.sponsorId) out.sponsorId = block.sponsorId;
        return out;
      }
      const out = { type: 'sponsorBanner', sponsorId: block.sponsorId ?? '', name: block.name ?? '', bannerFile: block.bannerFile ?? '' };
      if (block.linkUrl) out.linkUrl = block.linkUrl;
      return out;
    }
    default: return { ...block };
  }
}

/*
 * 협찬 리뷰는 서버가 맨 위에 협찬 배너 블록(협찬처에 배너가 있을 때, T-40ao)과 협찬 문구 글 블록을 넣는다.
 * 화면에서 고치면 서버가 다른 글로 보고 맨 위에 다시 넣어 문구가 두 번 들어가므로, 이 블록들은 sponsor 표시를 달아
 * 고치기·옮기기·지우기를 막는다. 문구는 리뷰 화면의 협찬 문구에서, 배너·링크는 관리자 협찬처 화면에서 바꾼다.
 * 배너 블록은 협찬이 아니어도(서버가 지울 블록) 옮기거나 지우지 않는다.
 */
export function toEditBlocks(blocks, { sponsored = false } = {}) {
  const list = blocks ?? [];
  const noticeAt = list[0]?.type === 'sponsorBanner' ? 1 : 0;
  return list.map((b, i) => ({
    ...plain(b), key: nextKey(),
    ...(b.type === 'sponsorBanner' || (sponsored && i === noticeAt && b.type === 'text') ? { sponsor: true } : {}),
  }));
}

export const isSponsorBlock = (block) => block?.sponsor === true;

export function fromEditBlocks(list) {
  return list.map(({ key, sponsor, ...b }) => plain(b));
}

/* index의 블록을 delta(-1 위, +1 아래)만큼 옮길 수 있는지. 끝이거나 협찬 블록과 자리를 바꾸게 되면 못 옮긴다 */
export function canMove(list, index, delta) {
  const to = index + delta;
  if (index < 0 || index >= list.length || to < 0 || to >= list.length) return false;
  return !isSponsorBlock(list[index]) && !isSponsorBlock(list[to]);
}

/* index의 블록을 delta만큼 옮긴다. 못 옮기면 그대로 */
export function moveBlock(list, index, delta) {
  if (!canMove(list, index, delta)) return list;
  const to = index + delta;
  const next = [...list];
  const [item] = next.splice(index, 1);
  next.splice(to, 0, item);
  return next;
}

/* 사진 블록은 옮기기만 한다(지우면 사진이 빠진 초안이 되므로) */
export const canRemove = (block) => block?.type !== 'image' && !isSponsorBlock(block);

export function removeBlock(list, index) {
  if (!canRemove(list[index])) return list;
  return list.filter((_, i) => i !== index);
}

const EMPTY = {
  text: () => ({ type: 'text', html: '<p></p>' }),
  heading: () => ({ type: 'heading', text: '' }),
  quote: () => ({ type: 'quote', text: '' }),
  divider: () => ({ type: 'divider' }),
};

export const ADDABLE_TYPES = Object.keys(EMPTY);

/* 새 블록을 at 자리(없으면 끝)에 넣는다. 돌려주는 index는 새 블록 자리 */
export function addBlock(list, type, at = list.length) {
  if (!EMPTY[type]) return { list, index: -1 };
  let top = 0;
  while (top < list.length && isSponsorBlock(list[top])) top += 1;
  const index = Math.max(top, Math.min(at, list.length));
  const next = [...list];
  next.splice(index, 0, { ...EMPTY[type](), key: nextKey() });
  return { list: next, index };
}

export function updateBlock(list, index, patch) {
  if (isSponsorBlock(list[index])) return list;
  return list.map((b, i) => (i === index ? { ...b, ...patch } : b));
}

/* 고른 글을 <b>로 감싼다. 고른 것이 없으면 빈 <b></b>를 넣고 커서를 그 안에 둔다 */
export function wrapBold(value, start, end) {
  const from = Math.max(0, Math.min(start, end));
  const to = Math.min(value.length, Math.max(start, end));
  const next = `${value.slice(0, from)}<b>${value.slice(from, to)}</b>${value.slice(to)}`;
  return { value: next, start: from + 3, end: to + 3 };
}

const P_OPEN = /<p(\s[^>]*)?>/gi;
const CENTER = /text-align\s*:\s*center/i;

/* 블록의 모든 문단이 가운데 정렬인지. 문단이 없으면 false */
export function isCentered(html) {
  const opens = String(html ?? '').match(P_OPEN) ?? [];
  return opens.length > 0 && opens.every((tag) => CENTER.test(tag));
}

/* 블록 전체 가운데 정렬을 켜고 끈다. 문단이 없으면 <p>로 감싼다. 정렬 말고 다른 속성은 서버·화면 거르기가 지운다 */
export function toggleCenter(html) {
  const source = String(html ?? '');
  if (!/<p(\s[^>]*)?>/i.test(source)) return `<p style="text-align:center">${source}</p>`;
  const center = !isCentered(source);
  return source.replace(P_OPEN, () => (center ? '<p style="text-align:center">' : '<p>'));
}
