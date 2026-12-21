import { test } from 'node:test';
import assert from 'node:assert/strict';
import { imageFiles, imageSetLabel, imageSetNotice } from './imageSet.js';

test('묶음 사진: files 순서, 빈 이름은 빼고 file이 함께 오면 뒤에 붙인다(서버 정리·zip 번호와 같다)', () => {
  assert.deepEqual(imageFiles({ type: 'imageGroup', files: ['01_a.jpg', ' ', '02_b.jpg'] }), ['01_a.jpg', '02_b.jpg']);
  assert.deepEqual(imageFiles({ type: 'imageStrip', files: ['01_a.jpg'], file: '03_c.jpg' }), ['01_a.jpg', '03_c.jpg']);
  assert.deepEqual(imageFiles({ type: 'imageGroup' }), []);
});

test('라벨과 글 복사 안내 줄(T-40bz 문구 그대로)', () => {
  const b = { type: 'imageGroup', files: ['01_a.jpg', '02_b.jpg'] };
  assert.equal(imageSetLabel(b), '콜라주 2장');
  assert.equal(imageSetNotice(b), '[여기 사진 2장은 콜라주로 묶어 주세요]');
  assert.equal(imageSetNotice({ type: 'imageStrip', files: ['a', 'b', 'c', 'd'] }), '[여기 사진 4장은 슬라이드로 묶어 주세요]');
});
