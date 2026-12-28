import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  emptyTemplateForm, formErrorText, isOldPlaceholderTemplate, oldTemplatesNotice, sameTemplate, serverTemplateErrors, splitTemplates, templateBody, templateErrors, templateForm,
} from './sponsorTemplates.js';

const html = '<a href="https://sponsor.example.test/c/FAKE1"><img src="https://img.example.test/t.php?code=FAKE1"></a>';
const template = { templateId: 't1', name: '지어낸 체험단', html, useYn: 'Y' };

test('협찬 템플릿 폼 ↔ 본문(T-139b): 이름과 HTML만, 이름 공백은 한 칸', () => {
  assert.deepEqual(templateForm(template), { name: '지어낸 체험단', html });
  assert.deepEqual(templateForm(null), emptyTemplateForm());
  assert.deepEqual(templateBody({ name: '  지어낸   체험단 ', html: `\n${html}  ` }), { name: '지어낸 체험단', html });
  assert.equal(sameTemplate(template, { ...templateForm(template), name: '지어낸  체험단 ' }), true);
  assert.equal(sameTemplate(template, { ...templateForm(template), html: `${html}<br>` }), false);
});

test('협찬 템플릿 검사: 서버와 같은 한도. HTML의 내용({{code}})은 서버가 본다', () => {
  const ok = templateForm(template);
  assert.deepEqual(templateErrors(ok), {});
  assert.match(templateErrors({ ...ok, name: '   ' }).name, /이름/);
  assert.match(templateErrors({ ...ok, name: '가'.repeat(51) }).name, /50자/);
  assert.equal(templateErrors({ ...ok, name: '가'.repeat(50) }).name, undefined);
  assert.match(templateErrors({ ...ok, html: '' }).html, /붙여 넣어/);
  assert.match(templateErrors({ ...ok, html: `${html}${'a'.repeat(8000)}` }).html, /8000자/);
  assert.equal(templateErrors({ ...ok, html: '<a href="https://sponsor.example.test/c/{{code}}">x</a>' }).html, undefined);
});

test('목록을 쓰는 중과 꺼짐으로 나누고 이름 순으로 놓는다', () => {
  const list = [{ ...template, templateId: 't2', name: '지어낸 체험단' }, { ...template, templateId: 't1', name: '지어낸 리뷰단' }, { ...template, templateId: 't3', useYn: 'N' }];
  const { active, off } = splitTemplates(list);
  assert.deepEqual(active.map((t) => t.name), ['지어낸 리뷰단', '지어낸 체험단']);
  assert.deepEqual(off.map((t) => t.templateId), ['t3']);
  assert.deepEqual(splitTemplates(null), { active: [], off: [] });
});

test('{{code}}가 든 꺼진 옛 템플릿만 새로 등록하라고 알린다', () => {
  const old = '<a href="https://sponsor.example.test/c/{{code}}">x</a>';
  assert.equal(isOldPlaceholderTemplate({ ...template, html: old, useYn: 'N' }), true);
  assert.equal(isOldPlaceholderTemplate({ ...template, html: old }), false);
  assert.equal(isOldPlaceholderTemplate({ ...template, useYn: 'N' }), false);
});

test('서버 오류 → 칸 오류(T-40de): 빈 fields여도 REVIEW045는 이름 칸에 붙는다', () => {
  const text = '같은 이름이 있어요.';
  assert.deepEqual(serverTemplateErrors({ code: 'REVIEW045', fields: {} }, text), { name: text });
  assert.deepEqual(serverTemplateErrors({ code: 'REVIEW045' }, text), { name: text });
  assert.deepEqual(serverTemplateErrors({ code: 'X', fields: { html: '틀림' } }, text), { html: '틀림' });
  assert.deepEqual(serverTemplateErrors({ code: 'X', fields: {} }, text), {});
  assert.deepEqual(serverTemplateErrors(null, text), {});
});

test('칸 아래에 붙인 문구는 폼 아래 일반 안내에 다시 두지 않는다(T-40df): 이름 중복이 한 번만 보인다', () => {
  const text = '같은 이름이 있어요.';
  const dup = { code: 'REVIEW045', fields: {} };
  assert.equal(formErrorText(serverTemplateErrors(dup, text), text), '');
  /* 칸으로 옮기지 못한 오류, 폼에 없는 칸의 오류는 일반 안내에 그대로 */
  assert.equal(formErrorText(serverTemplateErrors({ code: 'X' }, text), text), text);
  assert.equal(formErrorText(serverTemplateErrors({ code: 'COMMON400', fields: { html: '틀림' } }, text), text), '');
  assert.equal(formErrorText({ codeHint: '틀림' }, text), text);
  assert.equal(formErrorText({ html: '틀림', codeHint: '틀림' }, text), text);
  assert.equal(formErrorText(undefined, text), text);
});

test('쓰는 템플릿이 없고 {{code}} 때문에 꺼진 것이 있을 때만 다시 등록하라고 알린다', () => {
  const old = { ...template, templateId: 't9', useYn: 'N', html: '<a href="https://sponsor.example.test/c/{{code}}">x</a>' };
  assert.match(oldTemplatesNotice(splitTemplates([old])), /코드 자리가 있어 꺼 두었어요\. 사이트 이름과 HTML로 다시 등록해 주세요\./);
  assert.equal(oldTemplatesNotice(splitTemplates([old, template])), '');
  assert.equal(oldTemplatesNotice(splitTemplates([{ ...template, useYn: 'N' }])), '');
  assert.equal(oldTemplatesNotice(splitTemplates([])), '');
});
