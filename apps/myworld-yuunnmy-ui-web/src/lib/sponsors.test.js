import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  CODE_VALUE_LIMIT, SPONSOR_CODE_HINT, SPONSOR_CODE_LABEL, SPONSOR_CODE_LIMIT, SPONSOR_NONE, SPONSOR_PASTE, applySponsorChoice, codeValueError, hasSponsorCode, showsSponsorChoice,
  sponsorChoice, sponsorCodeError, sponsorCodeLabel, sponsorCodeSummary, sponsorCodeSummaryText, sponsorCreateFields, sponsorErrors, sponsorFormFromReview, sponsorOptions, sponsorPatchFields,
} from './sponsors.js';

test('협찬 코드(T-40bb): 요약·자리 표시·한도', () => {
  const code = '<a href="https://Sponsor.example.test/c/fake" target="_blank"><img src="https://img.example.test/t.php?code=FAKE1"></a><img src="https://img.example.test/2.gif">';
  assert.deepEqual(sponsorCodeSummary(code), { linkHost: 'sponsor.example.test', links: 1, images: 2 });
  assert.equal(sponsorCodeSummaryText(code), '코드 있음(링크 sponsor.example.test, 이미지 2개)');
  assert.deepEqual(sponsorCodeSummary('<img src="https://img.example.test/t.gif">'), { linkHost: 'img.example.test', links: 0, images: 1 });
  assert.equal(sponsorCodeSummaryText('<p>글만</p>'), '코드 있음(이미지 0개)');
  const block = { type: 'sponsorBanner', code, codeSummary: { linkHost: 'sponsor.example.test', links: 1, images: 2 } };
  assert.equal(hasSponsorCode(block), true);
  assert.equal(hasSponsorCode({ type: 'sponsorBanner', bannerFile: '00_협찬배너.png' }), false);
  assert.equal(hasSponsorCode({ type: 'text', code }), false);
  assert.equal(sponsorCodeLabel(block), '협찬 코드 · sponsor.example.test · 글 복사·오토 포스팅 때 그대로 들어가요');
  assert.equal(sponsorCodeLabel({ type: 'sponsorBanner', code }), '협찬 코드 · sponsor.example.test · 글 복사·오토 포스팅 때 그대로 들어가요');
  assert.equal(sponsorCodeError('가'.repeat(SPONSOR_CODE_LIMIT)), null);
  assert.match(sponsorCodeError('가'.repeat(SPONSOR_CODE_LIMIT + 1)), /8000자/);
});

test('협찬 코드 칸 이름과 안내(T-40bo)', () => {
  assert.equal(SPONSOR_CODE_LABEL, '협찬 코드(있으면 붙여 넣기)');
  assert.match(SPONSOR_CODE_HINT, /'HTML코드로 삽입' 코드를 그대로 붙여 넣어 주세요/);
  assert.match(SPONSOR_CODE_HINT, /확정 전에 넣어 주세요/);
});

const templates = [
  { templateId: 't2', name: '지어낸 리뷰단', codeHint: null, sortOrder: 5 },
  { templateId: 't1', name: '지어낸 체험단', codeHint: '캠페인 주소 끝의 영문·숫자', sortOrder: 1 },
];
const merged = '<a href="https://sponsor.example.test/c/FAKE1"><img src="https://img.example.test/t.php?code=FAKE1"></a>';

test('협찬 고르기 목록(T-40de): 없음 → 사이트(순서대로) → 직접 붙여 넣기, 꺼진 템플릿은 이름(꺼짐)', () => {
  const opts = sponsorOptions(templates, null);
  assert.deepEqual(opts.map((o) => o.label), ['협찬 없음', '지어낸 체험단', '지어낸 리뷰단', '직접 붙여 넣기']);
  assert.equal(opts[1].codeHint, '캠페인 주소 끝의 영문·숫자');
  assert.equal(showsSponsorChoice(opts), true);
  /* 템플릿이 하나도 없으면 고르기 없이 붙여 넣기 칸만(예전 화면) */
  assert.equal(showsSponsorChoice(sponsorOptions([], null)), false);
  assert.equal(showsSponsorChoice(sponsorOptions(null, null)), false);
  const old = { sponsorTemplateId: 't9', sponsorTemplateName: '지어낸 옛 체험단', sponsorCodeValue: 'FAKE1', sponsorCode: merged };
  const withOff = sponsorOptions(templates, old);
  assert.deepEqual(withOff.at(-2), { value: 't:t9', label: '지어낸 옛 체험단 (꺼짐)', templateId: 't9', codeHint: '', off: true });
  assert.equal(showsSponsorChoice(sponsorOptions([], old)), true);
  /* 목록을 아직 모르면 꺼졌다고 하지 않는다 */
  assert.equal(sponsorOptions(null, old).at(-2).off, false);
  assert.equal(sponsorOptions(null, old).at(-2).label, '지어낸 옛 체험단');
});

test('협찬 모드: 리뷰 → 폼(템플릿·붙여 넣기·없음), 고르기 바꾸기는 다른 칸 값을 남긴다', () => {
  assert.deepEqual(sponsorFormFromReview({ sponsorTemplateId: 't1', sponsorCodeValue: 'FAKE1', sponsorCode: merged }),
    { sponsorMode: 'template', sponsorTemplateId: 't1', sponsorCodeValue: 'FAKE1', sponsorCode: merged });
  /* 전에 직접 넣은 리뷰는 직접 붙여 넣기로 열린다 */
  assert.equal(sponsorFormFromReview({ sponsorCode: merged }).sponsorMode, SPONSOR_PASTE);
  assert.equal(sponsorFormFromReview({ sponsorCode: null }).sponsorMode, SPONSOR_NONE);
  assert.equal(sponsorFormFromReview(null).sponsorMode, SPONSOR_NONE);

  let form = sponsorFormFromReview({ sponsorCode: merged });
  assert.equal(sponsorChoice(form), 'paste');
  form = applySponsorChoice(form, 't:t1');
  assert.deepEqual([form.sponsorMode, form.sponsorTemplateId, form.sponsorCodeValue, form.sponsorCode], ['template', 't1', '', merged]);
  assert.equal(sponsorChoice(form), 't:t1');
  form = { ...form, sponsorCodeValue: 'FAKE2' };
  assert.equal(applySponsorChoice(form, 't:t1').sponsorCodeValue, 'FAKE2');
  /* 다른 사이트로 바꾸면 코드 값은 비운다(사이트마다 값이 다르다) */
  assert.equal(applySponsorChoice(form, 't:t2').sponsorCodeValue, '');
  const none = applySponsorChoice(form, 'none');
  assert.equal(sponsorChoice(none), 'none');
  assert.equal(none.sponsorCodeValue, 'FAKE2');
  assert.equal(applySponsorChoice(none, 'paste').sponsorCode, merged);
});

test('협찬 본문: 만들기는 고른 방식의 칸만, PATCH는 바뀌었을 때만(템플릿은 id와 값을 함께, 없음은 sponsorCode: null)', () => {
  const blank = sponsorFormFromReview(null);
  assert.deepEqual(sponsorCreateFields(blank), {});
  assert.deepEqual(sponsorCreateFields({ ...blank, sponsorMode: 'template', sponsorTemplateId: 't1', sponsorCodeValue: ' FAKE1 ', sponsorCode: merged }),
    { sponsorTemplateId: 't1', sponsorCodeValue: 'FAKE1' });
  assert.deepEqual(sponsorCreateFields({ ...blank, sponsorMode: 'paste', sponsorCode: `  ${merged}\n` }), { sponsorCode: merged });
  assert.deepEqual(sponsorCreateFields({ ...blank, sponsorMode: 'paste', sponsorCode: '  ' }), {});
  assert.deepEqual(sponsorCreateFields({ ...blank, sponsorMode: 'none', sponsorCode: merged }), {});

  const byTemplate = sponsorFormFromReview({ sponsorTemplateId: 't1', sponsorCodeValue: 'FAKE1', sponsorCode: merged });
  assert.deepEqual(sponsorPatchFields(byTemplate, byTemplate), {});
  assert.deepEqual(sponsorPatchFields(byTemplate, { ...byTemplate, sponsorCodeValue: 'FAKE1 ' }), {});
  assert.deepEqual(sponsorPatchFields(byTemplate, { ...byTemplate, sponsorCodeValue: 'FAKE2' }), { sponsorTemplateId: 't1', sponsorCodeValue: 'FAKE2' });
  assert.deepEqual(sponsorPatchFields(byTemplate, applySponsorChoice({ ...byTemplate, sponsorCodeValue: 'FAKE1' }, 't:t2')), { sponsorTemplateId: 't2', sponsorCodeValue: '' });
  assert.deepEqual(sponsorPatchFields(byTemplate, applySponsorChoice(byTemplate, 'none')), { sponsorCode: null });
  assert.deepEqual(sponsorPatchFields(byTemplate, applySponsorChoice(byTemplate, 'paste')), { sponsorCode: merged });

  const pasted = sponsorFormFromReview({ sponsorCode: merged });
  assert.deepEqual(sponsorPatchFields(pasted, { ...pasted, sponsorCode: `${merged}\n` }), {});
  assert.deepEqual(sponsorPatchFields(pasted, { ...pasted, sponsorCode: '' }), { sponsorCode: null });
  assert.deepEqual(sponsorPatchFields(pasted, applySponsorChoice(pasted, 'none')), { sponsorCode: null });
  assert.deepEqual(sponsorPatchFields(pasted, { ...applySponsorChoice(pasted, 't:t1'), sponsorCodeValue: 'FAKE1' }), { sponsorTemplateId: 't1', sponsorCodeValue: 'FAKE1' });
  assert.deepEqual(sponsorPatchFields(blank, applySponsorChoice(blank, 'paste')), {});
  assert.deepEqual(sponsorPatchFields(blank, applySponsorChoice(blank, 'none')), {});
});

test('코드 값 검사: 서버 CheckCodeValue와 같은 1~200자, 영문·숫자·._~-=%+/', () => {
  for (const ok of ['FAKE1', 'a.b_c~d-e=f%2B+g/h', 'x'.repeat(CODE_VALUE_LIMIT)]) assert.equal(codeValueError(ok), null, ok);
  assert.match(codeValueError(''), /넣어 주세요/);
  for (const bad of ['a b', 'a"b', '<img>', 'a&b=c', 'a#b', 'javascript:x', '가나', 'x'.repeat(CODE_VALUE_LIMIT + 1)]) assert.match(codeValueError(bad), /200자까지/, bad);
  assert.deepEqual(sponsorErrors({ sponsorMode: 'template', sponsorTemplateId: 't1', sponsorCodeValue: 'a b', sponsorCode: '' }).sponsorCodeValue !== undefined, true);
  assert.deepEqual(sponsorErrors({ sponsorMode: 'none', sponsorTemplateId: '', sponsorCodeValue: 'a b', sponsorCode: 'a'.repeat(9000) }), {});
  assert.match(sponsorErrors({ sponsorMode: 'paste', sponsorTemplateId: '', sponsorCodeValue: '', sponsorCode: 'a'.repeat(8001) }).sponsorCode, /8000자/);
});
