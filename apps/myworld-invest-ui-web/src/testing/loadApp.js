/**
 * @작성자 : zemnnni
 * @파일명 : loadApp
 * @작성일 : 2026-12-28
 * @설명 : 시험에서만 쓴다(앱이 가져오지 않는다). 실제 App을 esbuild로 묶고 세션 훅만 바꿔 끼운다. 나머지는 모두 실제 코드다.
 *        세션 상태는 시험이 globalThis.__investTestSession에 둔다. 돌려주는 것은 { React, App }이고 React는 App이 쓰는 바로 그 묶음이다.
 */
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join, dirname } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { build } from 'esbuild';

const src = join(dirname(fileURLToPath(import.meta.url)), '..');
const reactDir = dirname(createRequire(import.meta.url).resolve('react/package.json'));

const fakeSession = {
  name: 'fake-session',
  setup(b) {
    b.onLoad({ filter: /[\\/]auth[\\/]useAuthSession\.js$/ }, () => ({
      contents: 'export const useAuthSession = () => globalThis.__investTestSession;',
      loader: 'js',
    }));
  },
};

export async function loadApp() {
  const out = await build({
    stdin: {
      contents: `
        import * as React from 'react';
        import App from './App.jsx';
        export { React, App };
      `,
      resolveDir: src,
      loader: 'jsx',
    },
    bundle: true, write: false, format: 'esm', platform: 'browser', jsx: 'automatic', logLevel: 'silent',
    plugins: [fakeSession],
    /* 앱과 공통 UI가 저마다 다른 react를 찾으면 기록기가 한쪽에만 걸린다. 한 벌로 묶는다(vite의 dedupe와 같다) */
    alias: { react: reactDir },
    loader: { '.js': 'jsx', '.css': 'empty', '.svg': 'empty', '.png': 'empty' },
    define: { 'import.meta.env': '{}', 'process.env.NODE_ENV': '"production"' },
  });
  const dir = mkdtempSync(join(tmpdir(), 'invest-app-'));
  try {
    const file = join(dir, 'bundle.mjs');
    writeFileSync(file, out.outputFiles[0].text);
    return await import(pathToFileURL(file).href);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}
