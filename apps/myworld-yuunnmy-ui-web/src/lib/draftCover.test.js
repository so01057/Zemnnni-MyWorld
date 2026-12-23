import { test } from 'node:test';
import assert from 'node:assert/strict';
import { COVER_DROPPED_TEXT, coverAfterBlocks, coverChoices, coverFileName, keptCover, toggleCover, usedFiles } from './draftCover.js';

/* 지어낸 사진 네 장. 04는 초안에 쓰지 않는다 */
const photos = [
  { photoId: 'P1', fileName: '01_외관.jpg' },
  { photoId: 'P2', fileName: '02_지어낸_국수.jpg' },
  { photoId: 'P3', fileName: '03_메뉴판.png' },
  { photoId: 'P4', fileName: '04_안씀.jpg' },
];
const blocks = [
  { type: 'text', html: '<p>지어낸 글</p>' },
  { type: 'image', file: '02_지어낸_국수.jpg' },
  { type: 'imageGroup', files: ['01_외관.jpg', '02_지어낸_국수.jpg'] },
  { type: 'imageStrip', files: ['03_메뉴판.png', '09_없는.png'] },
];

test('고를 수 있는 사진: 낱장·콜라주·슬라이드 안 사진을 블록 순서로 한 번씩, 리뷰에 없는 것은 뺀다', () => {
  assert.deepEqual(usedFiles(blocks), ['02_지어낸_국수.jpg', '01_외관.jpg', '03_메뉴판.png', '09_없는.png']);
  assert.deepEqual(coverChoices(blocks, photos).map((c) => c.photo.photoId), ['P2', 'P1', 'P3']);
});

test('하나만 고르고, 다시 누르면 풀고, 안 쓴 사진은 고를 수 없다', () => {
  assert.equal(toggleCover(null, 'P3', blocks, photos), 'P3');
  assert.equal(toggleCover('P3', 'P1', blocks, photos), 'P1');
  assert.equal(toggleCover('P1', 'P1', blocks, photos), null);
  assert.equal(toggleCover('P1', 'P4', blocks, photos), 'P1');
  assert.equal(toggleCover(null, 'P4', blocks, photos), null);
});

test('고른 사진 블록을 지우면 대표도 풀린다', () => {
  assert.equal(keptCover('P3', blocks, photos), 'P3');
  assert.equal(keptCover('P3', blocks.slice(0, 3), photos), null);
  /* 다른 블록에 같은 사진이 남아 있으면 그대로 */
  assert.equal(keptCover('P2', blocks.filter((b) => b.type !== 'image'), photos), 'P2');
  assert.equal(keptCover(null, blocks, photos), null);
});

test('대표사진의 파일 이름', () => {
  assert.equal(coverFileName('P1', photos), '01_외관.jpg');
  assert.equal(coverFileName('없음', photos), null);
  assert.equal(coverFileName(null, photos), null);
});

test('블록을 고쳐 대표가 저절로 풀린 때만 dropped다(T-40df)', () => {
  assert.equal(COVER_DROPPED_TEXT, '대표사진이 블록에서 빠져 풀렸어요.');
  /* 대표(P3)가 든 슬라이드 블록을 지움 */
  assert.deepEqual(coverAfterBlocks('P3', blocks.slice(0, 3), photos), { cover: null, dropped: true });
  /* 대표가 남아 있음, 다른 블록에 같은 사진이 남아 있음 */
  assert.deepEqual(coverAfterBlocks('P3', blocks, photos), { cover: 'P3', dropped: false });
  assert.deepEqual(coverAfterBlocks('P2', blocks.filter((b) => b.type !== 'image'), photos), { cover: 'P2', dropped: false });
  /* 대표가 없었으면(사람이 직접 푼 뒤 포함) 블록을 지워도 풀림이 아니다 */
  assert.deepEqual(coverAfterBlocks(null, blocks.slice(0, 1), photos), { cover: null, dropped: false });
  assert.deepEqual(coverAfterBlocks(toggleCover('P3', 'P3', blocks, photos), blocks.slice(0, 3), photos), { cover: null, dropped: false });
});
