/*
 * 날짜 칸의 최소 폭(datepicker.css): 규칙이 DatePicker가 실제로 그리는 요소에 걸리는지, 조각의 폭이 글자보다 넓은지 본다.
 * withPortal인 react-datepicker는 바깥 상자에 클래스를 주지 않아, .react-datepicker-wrapper에 건 규칙은 어느 앱에서도 걸리지 않았다(#448).
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { build } from 'esbuild';

const here = dirname(fileURLToPath(import.meta.url));
const reactDir = dirname(createRequire(createRequire(import.meta.url).resolve('react-dom/package.json')).resolve('react/package.json'));
/* package.json이 type: module인 여기서 부르면 esbuild가 react-datepicker의 default를 한 겹 싼 객체로 준다. Vite처럼 ES 묶음을 읽는다 */
const pickerEsm = {
  name: 'react-datepicker-esm',
  setup: ({ onResolve }) => onResolve({ filter: /^react-datepicker$/ }, () => ({
    path: join(dirname(createRequire(import.meta.url).resolve('react-datepicker/package.json')), 'dist', 'es', 'index.js'),
  })),
};
const css = readFileSync(new URL('./datepicker.css', import.meta.url), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
const phoneAt = css.indexOf('@media (max-width: 480px)');

function rules(text) {
  return [...text.matchAll(/([^{}]+)\{([^{}]*)\}/g)].map((m) => ({ selector: m[1].trim(), body: m[2] }));
}
function valueOf(text, selector, property) {
  const found = rules(text).filter((r) => r.selector === selector).map((r) => new RegExp(`(?:^|[;\\s])${property}:\\s*([^;]+);`).exec(r.body)?.[1]).filter(Boolean);
  assert.equal(found.length, 1, `${selector}의 ${property}가 ${found.length}개다`);
  return found[0];
}

async function renderDatePicker(props) {
  const out = await build({
    stdin: {
      contents: `
        import { createElement } from 'react';
        import { renderToStaticMarkup } from 'react-dom/server';
        import DatePicker from './DatePicker.jsx';
        export default (props) => renderToStaticMarkup(createElement(DatePicker, props));
      `,
      resolveDir: here,
      loader: 'jsx',
    },
    bundle: true, write: false, format: 'esm', platform: 'browser', jsx: 'automatic', logLevel: 'silent',
    define: { 'process.env.NODE_ENV': '"production"' },
    loader: { '.css': 'empty' },
    alias: { react: reactDir },
    plugins: [pickerEsm],
  });
  const dir = mkdtempSync(join(tmpdir(), 'ui-common-datepicker-'));
  try {
    const file = join(dir, 'bundle.mjs');
    writeFileSync(file, out.outputFiles[0].text);
    return (await import(pathToFileURL(file).href)).default(props);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

test('최소 폭 규칙은 DatePicker가 그리는 날짜 칸 상자에 걸린다', async () => {
  const sized = rules(css).filter((r) => /min-width:\s*max-content/.test(r.body));
  assert.equal(sized.length, 1);
  const className = /^\.([\w-]+)$/.exec(sized[0].selector)?.[1];
  assert.ok(className, `클래스 하나로 고르지 않는다: ${sized[0].selector}`);
  const html = await renderDatePicker({ selected: null, onChange() {}, locale: 'ko' });
  const classes = [...html.matchAll(/class="([^"]*)"/g)].flatMap((m) => m[1].split(/\s+/));
  assert.ok(classes.includes(className), `.${className}이 그려지지 않는다: ${[...new Set(classes)].join(' ')}`);
});

/* "MM"은 글자 크기의 1.7배, "YYYY"는 2.54배다(Pretendard) */
test('조각의 폭은 글자 100%와 200%에서 "YYYY"와 "MM"보다 넓다', () => {
  const px = (value, em) => {
    const m = /^max\((\d+)px, calc\(([\d.]+)em \+ (\d+)px\)\)$/.exec(value);
    assert.ok(m, `폭을 읽지 못했다: ${value}`);
    return Math.max(Number(m[1]), Number(m[2]) * em + Number(m[3]));
  };
  const side = (value) => Number(/^\d+px (\d+)px$/.exec(value)[1]) * 2;
  const wide = css.slice(0, phoneAt);
  const phone = css.slice(phoneAt);
  for (const [text, sizes] of [[wide, [14.4, 21.6, 28.8]], [phone, [16]]]) {
    const padding = side(valueOf(text, '.myworld-seg', 'padding'));
    for (const em of sizes) {
      assert.ok(px(valueOf(text, '.myworld-seg', 'width'), em) - padding >= 1.7 * em, `MM ${em}px`);
      assert.ok(px(valueOf(text, '.myworld-seg--year', 'width'), em) - padding >= 2.54 * em, `YYYY ${em}px`);
    }
  }
});
