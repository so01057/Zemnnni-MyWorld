/*
 * 관리자 화면의 떠나기 확인(T-40ee). setLeaveGuard는 물을 것 { text, why }나 null을 받고, 창은 router.jsx가 한 번만 띄운다.
 * 예전처럼 참·거짓을 돌려주면 "취소"해도 떠나거나 빈 창이 뜬다. 실제 폼과 router를 묶어 옮겨 본다.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, dirname } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { build } from 'esbuild';
import { elementsIn, mountHooks } from '../../../myworld-ui-common/src/testing/mountHooks.js';

const here = dirname(fileURLToPath(import.meta.url));

/* 부를 때마다 새로 묶어 앞 시험이 건 떠나기 확인이 남지 않는다 */
async function bundle() {
  const out = await build({
    stdin: {
      contents: `
        export { default as React } from 'react';
        export { ConceptEditor } from './AdminConcepts.jsx';
        export { TemplateEditor } from './AdminSponsorTemplates.jsx';
        export { navigate } from '../router.jsx';
      `,
      resolveDir: here,
      loader: 'jsx',
    },
    bundle: true, write: false, format: 'esm', platform: 'browser', jsx: 'automatic', logLevel: 'silent',
    loader: { '.css': 'empty' },
    define: { 'import.meta.env': '{}', 'process.env.NODE_ENV': '"production"' },
  });
  const dir = mkdtempSync(join(tmpdir(), 'yuunnmy-admin-guard-'));
  try {
    const file = join(dir, 'bundle.mjs');
    writeFileSync(file, out.outputFiles[0].text);
    return await import(pathToFileURL(file).href);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}
function fakeWindow(path, answer) {
  const shown = [];
  const location = { pathname: path, search: '', hash: '' };
  globalThis.window = {
    location,
    history: { pushState: (state, title, url) => { location.pathname = url; } },
    dispatchEvent: () => {},
    scrollTo: () => {},
    confirm: (...args) => { shown.push(args[0]); return answer; },
  };
  return shown;
}

for (const [name, editor, path] of [['컨셉', 'ConceptEditor', '/admin/concepts'], ['협찬 템플릿', 'TemplateEditor', '/admin/sponsor-templates']]) {
  const open = async () => {
    const { React, navigate, [editor]: Editor } = await bundle();
    const view = mountHooks(React, () => Editor({ admin: {}, onCancel() {}, onSaved() {} }));
    await view.settle();
    const nameField = () => elementsIn(view.result).find((el) => el.type === 'input');
    return { view, nameField, navigate };
  };

  test(`${name}: 고치던 중 "취소"하면 한 번만 묻고, 화면도 고친 것도 그대로다. "확인"하면 떠난다`, async () => {
    const { view, nameField, navigate } = await open();
    nameField().props.onChange({ target: { value: '지어낸 이름' } });
    await view.settle();
    const kept = fakeWindow(path, false);
    assert.equal(navigate('/'), false);
    assert.deepEqual(kept, ['고친 내용을 저장하지 않고 나갈까요?']);
    assert.equal(window.location.pathname, path);
    await view.settle();
    assert.equal(nameField().props.value, '지어낸 이름');

    const left = fakeWindow(path, true);
    assert.equal(navigate('/'), true);
    assert.deepEqual(left, ['고친 내용을 저장하지 않고 나갈까요?']);
  });

  test(`${name}: 고친 것이 없으면 묻지 않는다`, async () => {
    const { navigate } = await open();
    const shown = fakeWindow(path, false);
    assert.equal(navigate('/'), true);
    assert.deepEqual(shown, []);
  });
}

test('떠나기 확인을 거는 곳은 스스로 창을 띄우지 않는다', () => {
  const calls = readdirSync(here).filter((file) => file.endsWith('.jsx'))
    .flatMap((file) => [...readFileSync(join(here, file), 'utf8').matchAll(/setLeaveGuard\([\s\S]*?\), \[/g)].map(([call]) => ({ file, call })));
  assert.ok(calls.length >= 5);
  for (const { file, call } of calls) assert.doesNotMatch(call, /confirm\(/, file);
});
