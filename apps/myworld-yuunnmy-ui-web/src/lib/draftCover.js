/**
 * @파일명 : draftCover
 * @설명 : 초안 대표사진(T-40db)의 순수 함수. 대표는 초안 사진 블록(image·imageGroup·imageStrip)에 실제로 쓴 이 리뷰의 사진 하나다
 *        (서버 reviews.coverIn과 같다). 블록은 사진을 fileName으로, 대표는 사진 id(coverPhotoId)로 가리킨다.
 *        고른 사진을 다시 누르면 풀고, 고친 블록에서 그 사진이 빠지면 풀린다(서버 keptCover와 같다).
 *        블록을 고쳐 저절로 풀린 때만 안내(COVER_DROPPED_TEXT)를 보인다. 사람이 직접 풀거나 다시 고르면 안내를 지운다.
 */
import { imageFiles } from './imageSet.js';

export const COVER_NONE_TEXT = '정하지 않으면 네이버가 골라요.';
export const COVER_DROPPED_TEXT = '대표사진이 블록에서 빠져 풀렸어요.';
export const COVER_MANUAL_TEXT = '손으로 옮길 때는 대표사진을 네이버 글쓰기에서 직접 골라 주세요.';

/* 블록이 쓴 사진 파일 이름, 처음 나온 순서로 한 번씩 */
export function usedFiles(blocks) {
  const out = [];
  for (const b of Array.isArray(blocks) ? blocks : []) {
    const files = b?.type === 'image' ? [String(b.file ?? '').trim()] : b?.type === 'imageGroup' || b?.type === 'imageStrip' ? imageFiles(b) : [];
    for (const f of files) if (f && !out.includes(f)) out.push(f);
  }
  return out;
}

/* 고를 수 있는 사진: 블록이 쓴 사진 가운데 이 리뷰에 있는 것, 블록 순서로. [{ photo, file }] */
export function coverChoices(blocks, photos) {
  const list = Array.isArray(photos) ? photos : [];
  return usedFiles(blocks).map((file) => ({ file, photo: list.find((p) => p.fileName === file) })).filter((c) => c.photo);
}

/* 대표가 지금 블록에 남아 있으면 그대로, 아니면 null */
export function keptCover(coverId, blocks, photos) {
  if (!coverId) return null;
  return coverChoices(blocks, photos).some((c) => c.photo.photoId === coverId) ? coverId : null;
}

/* 블록을 고친 뒤의 대표. dropped는 대표가 있었는데 이번에 블록에서 빠져 저절로 풀렸는지 */
export function coverAfterBlocks(coverId, blocks, photos) {
  const cover = keptCover(coverId, blocks, photos);
  return { cover, dropped: !!coverId && cover === null };
}

/* 누른 사진으로 대표를 바꾼다: 같은 사진이면 풀고, 쓰지 않은 사진이면 그대로 */
export function toggleCover(coverId, photoId, blocks, photos) {
  if (!coverChoices(blocks, photos).some((c) => c.photo.photoId === photoId)) return coverId ?? null;
  return coverId === photoId ? null : photoId;
}

/* 대표사진의 fileName(블록이 가리키는 이름). 없으면 null */
export function coverFileName(coverId, photos) {
  if (!coverId) return null;
  return (Array.isArray(photos) ? photos : []).find((p) => p.photoId === coverId)?.fileName ?? null;
}
