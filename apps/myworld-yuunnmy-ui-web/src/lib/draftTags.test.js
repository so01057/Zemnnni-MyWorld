import { test } from 'node:test';
import assert from 'node:assert/strict';
import { MAX_TAGS, TAGS_INPUT_HINT, addTags, backspaceTagIndex, cleanTag, draftTags, hashtagLine, rejectedText, removeTag, removedTagText, sameTags, splitTagInput, tagCountText } from './draftTags.js';

test('태그 정리는 서버 CleanTag와 같다: 한글·영문·숫자만', () => {
  assert.equal(cleanTag('#지어낸 국수!'), '지어낸국수');
  assert.equal(cleanTag('Noodle_2호'), 'Noodle2호');
  assert.equal(cleanTag('  '), '');
});

test('입력 나누기: 쉼표·줄바꿈·# 앞 공백', () => {
  assert.deepEqual(splitTagInput('지어낸국수, 가상구맛집'), ['지어낸국수', '가상구맛집']);
  assert.deepEqual(splitTagInput('#지어낸국수 #가상구맛집 #국수'), ['#지어낸국수', '#가상구맛집', '#국수']);
  assert.deepEqual(splitTagInput('지어낸 국수\n가상구,,'), ['지어낸 국수', '가상구']);
  assert.deepEqual(splitTagInput(' , '), []);
});

test('더하기: 정리해서 넣고, 짧은 것·긴 것·같은 것은 이유와 함께 뺀다', () => {
  const r = addTags(['지어낸국수'], '#지어낸 국수, 가, 국물맛집, 지어낸국수, ' + '가'.repeat(21));
  assert.deepEqual(r.tags, ['지어낸국수', '국물맛집']);
  assert.equal(r.added, 1);
  assert.deepEqual(r.rejected.map((x) => x.reason), ['dup', 'short', 'dup', 'long']);
  /* 대소문자만 다른 것도 같은 태그 */
  assert.deepEqual(addTags(['Noodle'], 'noodle').rejected.map((x) => x.reason), ['dup']);
});

test('20개를 넘으면 막는다', () => {
  const full = Array.from({ length: MAX_TAGS - 1 }, (_, i) => `태그${i}`);
  const r = addTags(full, '하나더, 둘더, 셋더');
  assert.equal(r.tags.length, MAX_TAGS);
  assert.equal(r.tags.at(-1), '하나더');
  assert.deepEqual(r.rejected.map((x) => x.reason), ['full', 'full']);
  assert.match(rejectedText(r.rejected), /20개까지예요\. 2개는 넣지 않았어요/);
});

test('지우기·개수 글·해시태그 줄', () => {
  assert.deepEqual(removeTag(['가나', '다라', '마바'], 1), ['가나', '마바']);
  assert.equal(tagCountText(['가나', '다라']), '태그 2/20개 · 10~20개 추천');
  assert.equal(hashtagLine(['지어낸국수', '가상구맛집']), '#지어낸국수 #가상구맛집');
  assert.equal(hashtagLine([]), '');
  assert.equal(rejectedText([]), '');
});

test('옛 초안은 태그가 없다', () => {
  assert.deepEqual(draftTags({}), []);
  assert.deepEqual(draftTags({ tags: null }), []);
  assert.deepEqual(draftTags({ tags: ['가나', 3, ''] }), ['가나']);
  assert.equal(sameTags(['가나'], ['가나']), true);
  assert.equal(sameTags(['가나'], ['다라']), false);
});

test('빈 입력 칸의 Backspace는 마지막 태그를 지운다(T-40df)', () => {
  const tags = ['지어낸국수', '국물맛집'];
  const key = { key: 'Backspace', isComposing: false, keyCode: 8, repeat: false };
  assert.equal(backspaceTagIndex(key, '', tags), 1);
  assert.equal(removedTagText(tags[1], removeTag(tags, 1)), '국물맛집 태그를 지웠어요. 태그 1/20개 · 10~20개 추천');
  /* 칸에 글자가 있으면(공백뿐이어도) 글자를 지우는 Backspace다 */
  assert.equal(backspaceTagIndex(key, '국', tags), -1);
  assert.equal(backspaceTagIndex(key, ' ', tags), -1);
  assert.equal(backspaceTagIndex(key, '', []), -1);
  assert.equal(backspaceTagIndex({ ...key, key: 'Delete' }, '', tags), -1);
});

test('한글 조합 중이거나 누르고 있어 되풀이되는 Backspace는 태그를 지우지 않는다(T-40df)', () => {
  const tags = ['지어낸국수', '국물맛집'];
  assert.equal(backspaceTagIndex({ key: 'Backspace', isComposing: true, keyCode: 8, repeat: false }, '', tags), -1);
  /* 옛 브라우저는 조합 중 keydown을 keyCode 229로 준다 */
  assert.equal(backspaceTagIndex({ key: 'Backspace', isComposing: false, keyCode: 229, repeat: false }, '', tags), -1);
  assert.equal(backspaceTagIndex({ key: 'Backspace', isComposing: false, keyCode: 8, repeat: true }, '', tags), -1);
});

test('안내 문장: 여러 개는 쉼표·줄바꿈이나 #로 나눈다고 알리고, 공백만으로는 나누지 않는다(T-40df)', () => {
  assert.match(TAGS_INPUT_HINT, /여러 개는 쉼표·줄바꿈이나 #로 나눠 붙여 넣으세요/);
  assert.deepEqual(splitTagInput('지어낸 국수 국물 맛집'), ['지어낸 국수 국물 맛집']);
});
