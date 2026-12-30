/**
 * @작성자 : zemnnni
 * @파일명 : bundle
 * @작성일 : 2026-12-30
 * @설명 : 시험에서만 쓴다(앱이 가져오지 않는다). ui-common 컴포넌트(jsx)를 esbuild로 묶어 node에서 불러온다.
 */
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { build } from 'esbuild';

const require = createRequire(import.meta.url);
const src = join(dirname(fileURLToPath(import.meta.url)), '..');
const reactDir = dirname(createRequire(require.resolve('react-dom/package.json')).resolve('react/package.json'));
/* package.json이 type: module인 여기서 부르면 esbuild가 react-datepicker의 default를 한 겹 싼 객체로 준다. Vite처럼 ES 묶음을 읽는다 */
const pickerEsm = {
  name: 'react-datepicker-esm',
  setup: ({ onResolve }) => onResolve({ filter: /^react-datepicker$/ }, () => ({
    path: join(dirname(require.resolve('react-datepicker/package.json')), 'dist', 'es', 'index.js'),
  })),
};

/* contents는 src/에 놓인 jsx 파일처럼 읽힌다. 그 모듈이 내보낸 것을 돌려준다 */
export async function bundle(contents) {
  const out = await build({
    stdin: { contents, resolveDir: src, loader: 'jsx' },
    bundle: true, write: false, format: 'esm', platform: 'browser', jsx: 'automatic', logLevel: 'silent',
    define: { 'process.env.NODE_ENV': '"production"' },
    loader: { '.css': 'empty' },
    alias: { react: reactDir },
    plugins: [pickerEsm],
  });
  const dir = mkdtempSync(join(tmpdir(), 'ui-common-test-'));
  try {
    const file = join(dir, 'bundle.mjs');
    writeFileSync(file, out.outputFiles[0].text);
    return await import(pathToFileURL(file).href);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}
