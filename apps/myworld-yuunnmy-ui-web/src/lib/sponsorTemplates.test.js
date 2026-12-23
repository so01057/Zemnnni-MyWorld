import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  CODE_PLACEHOLDER, emptyTemplateForm, placeholderCount, replaceWithCode, sameTemplate, serverTemplateErrors, splitTemplates, templateBody, templateErrors, templateForm,
} from './sponsorTemplates.js';

const html = '<a href="https://sponsor.example.test/c/{{code}}"><img src="https://img.example.test/t.php?code={{code}}"></a>';
const template = { templateId: 't1', name: '지어낸 체험단', html, codeHint: '캠페인 주소 끝의 영문·숫자', useYn: 'Y', sortOrder: 2 };

test('협찬 템플릿 폼 ↔ 본문(T-40de): 이름 공백은 한 칸, 빈 안내는 null, 순서는 숫자', () => {
  assert.deepEqual(templateForm(template), { name: '지어낸 체험단', html, codeHint: '캠페인 주소 끝의 영문·숫자', sortOrder: '2' });
  assert.deepEqual(templateForm(null), emptyTemplateForm());
  assert.deepEqual(templateBody({ name: '  지어낸   체험단 ', html: `\n${html}  `, codeHint: '  ', sortOrder: ' 7 ' }),
    { name: '지어낸 체험단', html, codeHint: null, sortOrder: 7 });
  assert.equal(sameTemplate(template, templateForm(template)), true);
  assert.equal(sameTemplate(template, { ...templateForm(template), name: '지어낸  체험단 ' }), true);
  assert.equal(sameTemplate(template, { ...templateForm(template), codeHint: '바뀐 안내' }), false);
});

test('협찬 템플릿 검사: 서버와 같은 한도, {{code}}가 있어야 한다', () => {
  const ok = templateForm(template);
  assert.deepEqual(templateErrors(ok), {});
  assert.match(templateErrors({ ...ok, name: '   ' }).name, /이름/);
  assert.match(templateErrors({ ...ok, name: '가'.repeat(51) }).name, /50자/);
  assert.equal(templateErrors({ ...ok, name: '가'.repeat(50) }).name, undefined);
  assert.match(templateErrors({ ...ok, html: '' }).html, /붙여 넣어/);
  assert.match(templateErrors({ ...ok, html: '<a href="https://sponsor.example.test/c/FAKE1">x</a>' }).html, /\{\{code\}\}/);
  assert.match(templateErrors({ ...ok, html: `${html}${'a'.repeat(8000)}` }).html, /8000자/);
  assert.match(templateErrors({ ...ok, codeHint: '가'.repeat(301) }).codeHint, /300자/);
  for (const bad of ['-1', '10000', '1.5', '', '가']) assert.ok(templateErrors({ ...ok, sortOrder: bad }).sortOrder, bad);
  for (const good of ['0', '9999', ' 12 ']) assert.equal(templateErrors({ ...ok, sortOrder: good }).sortOrder, undefined, good);
});

test('고른 부분을 {{code}}로 바꾸기: 같은 글자는 모두, 빈·공백·이미 자리인 선택은 거절', () => {
  const raw = '<a href="https://sponsor.example.test/c/FAKE123"><img src="https://img.example.test/t.php?code=FAKE123"></a>';
  const at = raw.indexOf('FAKE123');
  const out = replaceWithCode(raw, at, at + 'FAKE123'.length);
  assert.equal(out.html, '<a href="https://sponsor.example.test/c/{{code}}"><img src="https://img.example.test/t.php?code={{code}}"></a>');
  assert.equal(out.count, 2);
  assert.equal(placeholderCount(out.html), 2);
  /* 끝에서 앞으로 고른 선택도 같다 */
  assert.deepEqual(replaceWithCode(raw, at + 7, at), out);
  assert.match(replaceWithCode(raw, at, at).error, /골라/);
  assert.match(replaceWithCode('a   b', 1, 4).error, /골라/);
  assert.match(replaceWithCode(out.html, out.html.indexOf(CODE_PLACEHOLDER), out.html.indexOf(CODE_PLACEHOLDER) + 4).error, /이미/);
  assert.match(replaceWithCode(raw, undefined, undefined).error, /골라/);
});

test('목록을 쓰는 중과 꺼짐으로 나눈다(서버 순서 그대로)', () => {
  const list = [template, { ...template, templateId: 't2', name: '지어낸 리뷰단', sortOrder: 5 }, { ...template, templateId: 't3', useYn: 'N' }];
  const { active, off } = splitTemplates(list);
  assert.deepEqual(active.map((t) => t.templateId), ['t1', 't2']);
  assert.deepEqual(off.map((t) => t.templateId), ['t3']);
  assert.deepEqual(splitTemplates(null), { active: [], off: [] });
});

test('서버 오류 → 칸 오류(T-40de): 빈 fields여도 REVIEW045는 이름 칸에 붙는다', () => {
  const text = '같은 이름이 있어요.';
  assert.deepEqual(serverTemplateErrors({ code: 'REVIEW045', fields: {} }, text), { name: text });
  assert.deepEqual(serverTemplateErrors({ code: 'REVIEW045' }, text), { name: text });
  assert.deepEqual(serverTemplateErrors({ code: 'X', fields: { html: '틀림' } }, text), { html: '틀림' });
  assert.deepEqual(serverTemplateErrors({ code: 'X', fields: {} }, text), {});
  assert.deepEqual(serverTemplateErrors(null, text), {});
});
