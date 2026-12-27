/*
 * 협찬 템플릿·코드를 글자로만 그리는지(T-40de). 관리자 API는 템플릿 HTML 원문을 걸러지지 않은 그대로 주고,
 * 리뷰의 협찬 코드에는 추적 이미지가 있다. 화면이 이것을 HTML로 그리면 브라우저가 원격 이미지를 부른다.
 * 실제 컴포넌트를 esbuild로 묶어 서버 렌더로 그려 보고, 이미지·링크 태그가 하나도 없고 원문이 이스케이프된 글자로만 있는지 본다.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, dirname } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { build } from 'esbuild';

const here = dirname(fileURLToPath(import.meta.url));

let loaded;
const loadComponents = () => (loaded ??= bundle());

/* platform browser: react-dom/server의 브라우저 판(스트림 없이 renderToStaticMarkup) */
async function bundle() {
  const out = await build({
    stdin: {
      contents: `
        import { createElement } from 'react';
        import { renderToStaticMarkup } from 'react-dom/server';
        import { TemplateEditor, TemplateItem } from './AdminSponsorTemplates.jsx';
        import { SponsorField } from './ReviewPage.jsx';
        import { ConfirmActions } from './Modal.jsx';
        export { createElement, renderToStaticMarkup, TemplateEditor, TemplateItem, SponsorField, ConfirmActions };
      `,
      resolveDir: here,
      loader: 'jsx',
    },
    bundle: true, write: false, format: 'esm', platform: 'browser', jsx: 'automatic', logLevel: 'silent',
    loader: { '.js': 'jsx', '.css': 'empty', '.svg': 'empty', '.png': 'empty' },
    define: { 'import.meta.env': '{}', 'process.env.NODE_ENV': '"production"' },
  });
  const dir = mkdtempSync(join(tmpdir(), 'yuunnmy-sponsor-render-'));
  try {
    const file = join(dir, 'bundle.mjs');
    writeFileSync(file, out.outputFiles[0].text);
    return await import(pathToFileURL(file).href);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

const raw = '<a href="https://sponsor.example.test/c/{{code}}" onclick="x()"><img src="https://img.example.test/t.php?code={{code}}" onerror="x()"></a><iframe src="https://sponsor.example.test/f"></iframe>';
const merged = '<a href="https://sponsor.example.test/c/FAKE1"><img src="https://img.example.test/t.php?code=FAKE1"></a>';
const template = { templateId: 't1', name: '지어낸 체험단', html: raw, useYn: 'Y', createdAt: '2026-12-22T00:00:00Z' };

/* 그린 결과에 이미지·링크·프레임 같은 태그가 없고, 원문 글자는 이스케이프돼 있다 */
function assertTextOnly(html) {
  assert.doesNotMatch(html, /<(img|a|iframe|script|source|picture|video|object|embed|link)\b/i, html);
  /* 진짜 속성(src="…")만 본다. 이스케이프된 글자는 src=&quot;…로 남는다 */
  assert.doesNotMatch(html, /\s(src|srcset|onerror|onclick)="/i);
}

test('관리 화면은 템플릿 HTML 원문을 글자(<pre>, textarea)로만 보인다', async () => {
  const { createElement: h, renderToStaticMarkup: render, TemplateItem, TemplateEditor } = await loadComponents();
  const item = render(h(TemplateItem, { t: template, busy: false, onEdit() {}, onDisable() {} }));
  assertTextOnly(item);
  assert.match(item, /<pre class="prompt-text sponsor-template-html"[^>]*>&lt;a href=&quot;https:\/\/sponsor\.example\.test\/c\/\{\{code\}\}&quot;/);
  assert.match(item, /&lt;img src=&quot;https:\/\/img\.example\.test/);
  const editor = render(h(TemplateEditor, { template, admin: {}, onCancel() {}, onSaved() {} }));
  assertTextOnly(editor);
  assert.match(editor, /<textarea[^>]*>&lt;a href=&quot;https:\/\/sponsor\.example\.test/);
});

test('등록 폼은 사이트 이름과 HTML 두 칸이다(T-139b)', async () => {
  const { createElement: h, renderToStaticMarkup: render, TemplateEditor } = await loadComponents();
  const editor = render(h(TemplateEditor, { template: null, admin: {}, onCancel() {}, onSaved() {} }));
  assert.equal(editor.match(/<(input|textarea|select)\b/g).length, 2);
  assert.match(editor, /사이트 이름/);
  assert.match(editor, /HTML 코드/);
  assert.match(editor, /사이트에서 받은 HTML을 그대로 붙여 넣어 주세요\./);
  assert.doesNotMatch(editor, /바꾸기|되돌리기|코드 찾는 법|순서/);
});

test('{{code}}가 든 꺼진 옛 템플릿에는 새로 등록하라는 안내가 붙는다(T-139b)', async () => {
  const { createElement: h, renderToStaticMarkup: render, TemplateItem } = await loadComponents();
  const off = render(h(TemplateItem, { t: { ...template, useYn: 'N' }, busy: false }));
  assert.match(off, /\{\{code\}\}가 있어 껐어요\. 받은 HTML 그대로 새로 등록해 주세요\./);
  assert.doesNotMatch(render(h(TemplateItem, { t: { ...template, html: merged, useYn: 'N' }, busy: false })), /있어 껐어요/);
});

test('리뷰 입력의 협찬 칸: 사이트를 고르면 칸이 더 없고, 저장된 코드는 글과 칸 값으로만 보인다', async () => {
  const { createElement: h, renderToStaticMarkup: render, SponsorField } = await loadComponents();
  const fid = (k) => `f-${k}`;
  const templates = { list: [{ templateId: 't1', name: '지어낸 체험단' }], error: null, reload() {} };
  const field = (form, review, list = templates) => render(h(SponsorField, { fid, form, setForm() {}, errors: {}, review, templates: list, readOnly: false }));
  const form = { sponsorMode: 'template', sponsorTemplateId: 't1', sponsorCode: merged };
  const picked = field(form, { sponsorTemplateId: 't1', sponsorTemplateName: '지어낸 체험단', sponsorCode: merged });
  assertTextOnly(picked);
  assert.match(picked, /이 사이트의 협찬 코드가 글 맨 위에 들어가요\./);
  assert.doesNotMatch(picked, /<input|<textarea/);
  /* 꺼진 템플릿을 쓴 옛 리뷰는 이름(꺼짐)으로 열린다 */
  const old = field({ ...form, sponsorTemplateId: 't9' }, { sponsorTemplateId: 't9', sponsorTemplateName: '지어낸 옛 체험단', sponsorCodeValue: 'FAKE1', sponsorCode: merged });
  assert.match(old, /<option value="t:t9" selected="">지어낸 옛 체험단 \(꺼짐\)<\/option>/);
  assert.doesNotMatch(old, /<input|<textarea/);
  const pasted = field({ ...form, sponsorMode: 'paste' }, { sponsorCode: merged });
  assertTextOnly(pasted);
  assert.match(pasted, /<textarea[^>]*>&lt;a href=&quot;https:\/\/sponsor\.example\.test/);
  assert.match(pasted, /코드 있음\(링크 sponsor\.example\.test, 이미지 1개\)/);
  /* 템플릿이 하나도 없으면 고르기 없이 붙여 넣기 칸만 */
  const none = field({ ...form, sponsorMode: 'paste' }, { sponsorCode: merged }, { list: [], error: null });
  assert.doesNotMatch(none, /<select/);
  assert.match(none, /협찬 코드\(있으면 붙여 넣기\)/);
});

test('앱 화면 어디에서도 HTML을 직접 넣는 곳은 걸러 넣는 초안 글 블록(BlockView) 하나뿐이다', () => {
  const files = readdirSync(here).filter((f) => f.endsWith('.jsx'));
  const using = files.filter((f) => /dangerouslySetInnerHTML|\.innerHTML\s*=|insertAdjacentHTML/.test(readFileSync(join(here, f), 'utf8')));
  assert.deepEqual(using, ['BlockView.jsx']);
  assert.match(readFileSync(join(here, 'BlockView.jsx'), 'utf8'), /dangerouslySetInnerHTML=\{\{ __html: sanitizeHtml\(/);
});

test('HTML 보기(T-40df): summary에 숨은 글자로 템플릿 이름이 붙고, HTML 칸은 키보드로 스크롤하도록 포커스를 받는다', async () => {
  const { createElement: h, renderToStaticMarkup: render, TemplateItem } = await loadComponents();
  const item = render(h(TemplateItem, { t: template, busy: false, onEdit() {}, onDisable() {} }));
  assert.match(item, /<summary>HTML 보기<span class="visually-hidden"> \(지어낸 체험단\)<\/span><\/summary>/);
  assert.match(item, /<pre class="prompt-text sponsor-template-html" tabindex="0" role="region" aria-label="지어낸 체험단 HTML">/);
  const css = readFileSync(join(here, '..', 'index.css'), 'utf8');
  /* 뒤에 오는 .prompt-text(60vh, overflow: auto)를 이기려면 두 클래스를 함께 쓴 선택자여야 한다 */
  assert.match(css, /\.prompt-text\.sponsor-template-html \{[^}]*max-height: 16rem;[^}]*overflow-x: hidden;[^}]*overflow-y: auto;/);
  assert.doesNotMatch(css, /(^|[\s,}])\.sponsor-template-html\s*[,{]/);
  const base = css.match(/\.prompt-text, \.guide-content \{[^}]*\}/)?.[0] ?? '';
  assert.match(base, /max-height: 60vh;/);
  assert.doesNotMatch(base, /!important/);
});

test('확인 창 버튼(T-40df): 처리 중에는 disabled가 아니라 aria-disabled이고 누름을 무시한다', async () => {
  const { createElement: h, renderToStaticMarkup: render, ConfirmActions } = await loadComponents();
  const calls = [];
  const props = { onClose: () => calls.push('close'), onConfirm: () => calls.push('confirm'), label: '끄기', busyLabel: '끄는 중…' };
  const busy = render(h(ConfirmActions, { ...props, busy: true }));
  assert.equal(busy.match(/aria-disabled="true"/g)?.length, 2);
  assert.doesNotMatch(busy, /\sdisabled(=|>|\s)/);
  assert.match(busy, /끄는 중…/);
  /* 훅이 없는 컴포넌트라 그대로 불러 버튼의 onClick을 눌러 본다 */
  const press = (el) => el.props.children.forEach((b) => b.props.onClick());
  press(ConfirmActions({ ...props, busy: true }));
  assert.deepEqual(calls, []);
  const idle = render(h(ConfirmActions, { ...props, busy: false }));
  assert.doesNotMatch(idle, /aria-disabled|\sdisabled(=|>|\s)/);
  assert.match(idle, />끄기<\/button>/);
  press(ConfirmActions({ ...props, busy: false }));
  assert.deepEqual(calls, ['close', 'confirm']);
});
