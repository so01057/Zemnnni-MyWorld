import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  ADDABLE_TYPES, addBlock, canMove, canRemove, isSponsorBlock, fromEditBlocks, isCentered, moveBlock, removeBlock, toEditBlocks, toggleCenter, updateBlock, wrapBold,
} from './draftEdit.js';

const sample = () => toEditBlocks([
  { type: 'text', html: '<p>첫 문단</p>' },
  { type: 'image', file: '01_a.jpg' },
  { type: 'heading', text: '소제목' },
]);

test('key를 붙였다 떼면 서버 블록 포맷만 남는다', () => {
  const list = toEditBlocks([{ type: 'text', html: '<p>a</p>', extra: 1 }, { type: 'divider', text: 'x' }]);
  assert.ok(list.every((b) => typeof b.key === 'string'));
  assert.notEqual(list[0].key, list[1].key);
  assert.deepEqual(fromEditBlocks(list), [{ type: 'text', html: '<p>a</p>' }, { type: 'divider' }]);
});

test('블록을 위아래로 옮기고 끝에서는 그대로 둔다', () => {
  const list = sample();
  assert.deepEqual(moveBlock(list, 0, 1).map((b) => b.type), ['image', 'text', 'heading']);
  assert.deepEqual(moveBlock(list, 2, -1).map((b) => b.type), ['text', 'heading', 'image']);
  assert.equal(moveBlock(list, 0, -1), list);
  assert.equal(moveBlock(list, 2, 1), list);
});

test('사진 블록은 지우지 않는다', () => {
  const list = sample();
  assert.equal(canRemove(list[1]), false);
  assert.equal(removeBlock(list, 1), list);
  assert.deepEqual(removeBlock(list, 0).map((b) => b.type), ['image', 'heading']);
});

test('소제목·인용·구분선·글 블록을 원하는 자리에 더한다', () => {
  const list = sample();
  const added = addBlock(list, 'quote', 1);
  assert.equal(added.index, 1);
  assert.deepEqual(added.list.map((b) => b.type), ['text', 'quote', 'image', 'heading']);
  assert.deepEqual(fromEditBlocks([added.list[1]]), [{ type: 'quote', text: '' }]);
  assert.equal(addBlock(list, 'divider').index, 3);
  assert.deepEqual(addBlock(list, 'image'), { list, index: -1 });
});

test('블록 하나만 고친다', () => {
  const list = sample();
  const next = updateBlock(list, 2, { text: '바뀐 소제목' });
  assert.equal(next[2].text, '바뀐 소제목');
  assert.equal(next[2].key, list[2].key);
  assert.equal(next[0], list[0]);
});

test('굵게: 고른 글을 <b>로 감싸고 고른 것이 없으면 빈 태그 안에 커서를 둔다', () => {
  assert.deepEqual(wrapBold('<p>맛있다</p>', 3, 6), { value: '<p><b>맛있다</b></p>', start: 6, end: 9 });
  assert.deepEqual(wrapBold('ab', 1, 1), { value: 'a<b></b>b', start: 4, end: 4 });
  assert.deepEqual(wrapBold('abc', 3, 1), { value: 'a<b>bc</b>', start: 4, end: 6 });
});

test('가운데 정렬을 블록 전체에 켜고 끈다', () => {
  assert.equal(toggleCenter('<p>a</p><p>b</p>'), '<p style="text-align:center">a</p><p style="text-align:center">b</p>');
  assert.equal(toggleCenter('<p style="text-align:center">a</p>'), '<p>a</p>');
  assert.equal(toggleCenter('<p style="text-align:center">a</p><p>b</p>'), '<p style="text-align:center">a</p><p style="text-align:center">b</p>');
  assert.equal(toggleCenter('그냥 글'), '<p style="text-align:center">그냥 글</p>');
  assert.equal(isCentered('<p style="text-align: center">a</p>'), true);
  assert.equal(isCentered('<pre>a</pre>'), false);
  assert.equal(isCentered(''), false);
});

test('협찬 코드가 없으면 첫 블록도 보통 블록이다(예전 협찬 문구도 본문 글이다)', () => {
  const list = toEditBlocks([{ type: 'text', html: '<p>a</p>' }, { type: 'text', html: '<p>b</p>' }]);
  assert.equal(isSponsorBlock(list[0]), false);
  assert.equal(canMove(list, 1, -1), true);
  assert.equal(canRemove(list[0]), true);
});

test('지도(place) 블록은 칸을 그대로 보내고, 옮기기·지우기는 되며 새로 더할 수는 없다', () => {
  const place = { type: 'place', name: '지어낸 국수집', address: '지어낸로 1', link: 'https://example.com/p', mapx: '1', mapy: '2' };
  const list = toEditBlocks([{ type: 'text', html: '<p>a</p>' }, place]);
  assert.deepEqual(fromEditBlocks(list)[1], place);
  assert.equal(canRemove(list[1]), true);
  assert.deepEqual(fromEditBlocks(removeBlock(list, 1)), [{ type: 'text', html: '<p>a</p>' }]);
  assert.deepEqual(fromEditBlocks(moveBlock(list, 1, -1)).map((b) => b.type), ['place', 'text']);
  assert.equal(ADDABLE_TYPES.includes('place'), false);
});

test('예전 협찬처 배너(코드 없는 sponsorBanner)는 편집 목록과 저장 본문에서 빠진다(T-40bo)', () => {
  const blocks = [
    { type: 'sponsorBanner', sponsorId: 's1', name: '지어낸 체험단', linkUrl: 'https://example.test/s', bannerFile: '00_협찬배너.png' },
    { type: 'text', html: '<p style="text-align:center"><b>지어낸 협찬 문구</b></p>' },
    { type: 'image', file: '01_a.jpg' },
  ];
  const list = toEditBlocks(blocks);
  assert.deepEqual(list.map((b) => b.type), ['text', 'image']);
  assert.deepEqual(list.map(isSponsorBlock), [false, false]);
  assert.equal(canRemove(list[0]), true);
  assert.deepEqual(fromEditBlocks(list), blocks.slice(1));
});

test('협찬 코드 블록(T-40bb)은 막고 새 블록은 그 아래에만 넣으며, 저장할 때 코드만 그대로 보낸다', () => {
  const code = '<a href="https://sponsor.example.test/c/fake"><img src="https://sponsor.example.test/t.php?code=FAKE1"></a>';
  const blocks = [
    { type: 'sponsorBanner', code, codeSummary: { linkHost: 'sponsor.example.test', links: 1, images: 1 } },
    { type: 'text', html: '<p>본문</p>' },
    { type: 'image', file: '01_a.jpg' },
  ];
  const list = toEditBlocks(blocks);
  assert.deepEqual(list.map(isSponsorBlock), [true, false, false]);
  assert.equal(canRemove(list[0]), false);
  assert.equal(removeBlock(list, 0), list);
  assert.equal(updateBlock(list, 0, { code: '<p>x</p>' }), list);
  assert.equal(canMove(list, 0, 1), false);
  assert.equal(canMove(list, 1, -1), false);
  assert.equal(canMove(list, 1, 1), true);
  assert.equal(addBlock(list, 'heading', 0).index, 1);
  assert.deepEqual(fromEditBlocks(list), [{ type: 'sponsorBanner', code }, blocks[1], blocks[2]]);
  /* 예전 서버가 준 name·sponsorId는 보내지 않는다 */
  assert.deepEqual(fromEditBlocks(toEditBlocks([{ ...blocks[0], name: '지어낸 체험단', sponsorId: 's1' }])), [{ type: 'sponsorBanner', code }]);
});

test('콜라주·슬라이드 블록은 지우지 못하고 files째 그대로 돌려준다(T-40bz)', () => {
  const group = { type: 'imageGroup', files: ['01_a.jpg', '02_b.jpg', '03_c.jpg'] };
  const strip = { type: 'imageStrip', files: ['01_a.jpg', '02_b.jpg', '03_c.jpg', '04_d.jpg', '05_e.jpg'] };
  const list = toEditBlocks([{ type: 'text', html: '<p>글</p>' }, group, strip]);
  assert.equal(canRemove(list[1]), false);
  assert.equal(removeBlock(list, 2), list);
  assert.deepEqual(fromEditBlocks(moveBlock(list, 1, 1)), [{ type: 'text', html: '<p>글</p>' }, strip, group]);
});
