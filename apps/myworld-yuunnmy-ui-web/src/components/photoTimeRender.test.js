/*
 * vlog 사진의 찍은 시각 안내와 표시(T-128f). 실제 PhotoManager를 esbuild로 묶어 서버 렌더로 그린다.
 * 종류별 보기(분석이 있을 때)와 올린 순서 보기 모두 같은 표시를 붙이는지, 올리는 중인 사진과 맛집 리뷰에는 없는지 본다.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, dirname } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { build } from 'esbuild';

const here = dirname(fileURLToPath(import.meta.url));

let loaded;
const load = () => (loaded ??= bundle());

async function bundle() {
  const out = await build({
    stdin: {
      contents: `
        import { createElement } from 'react';
        import { renderToStaticMarkup } from 'react-dom/server';
        import { PhotoManager } from './PhotoManager.jsx';
        import { uploads } from '../lib/uploadStore.js';
        export { createElement, renderToStaticMarkup, PhotoManager, uploads };
      `,
      resolveDir: here,
      loader: 'jsx',
    },
    bundle: true, write: false, format: 'esm', platform: 'browser', jsx: 'automatic', logLevel: 'silent',
    loader: { '.js': 'jsx', '.css': 'empty', '.svg': 'empty', '.png': 'empty' },
    define: { 'import.meta.env': '{}', 'process.env.NODE_ENV': '"production"' },
  });
  const dir = mkdtempSync(join(tmpdir(), 'yuunnmy-photo-time-'));
  try {
    const file = join(dir, 'bundle.mjs');
    writeFileSync(file, out.outputFiles[0].text);
    return await import(pathToFileURL(file).href);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

const AT = '2026-05-17T18:00:00';
const photo = (n, part) => ({ photoId: `p${n}`, fileName: `0${n}_fake.png`, url: `/fake/${n}`, caption: null, ...part });
const analysed = { analysisAt: AT, analysis: { kind: 'other', score: 3, note: '' } };

async function draw(photos, { vlog = true, queueId = 'r1' } = {}) {
  const { createElement: h, renderToStaticMarkup, PhotoManager } = await load();
  const noop = () => {};
  const html = renderToStaticMarkup(h(PhotoManager, {
    reviews: {}, accessToken: 'fake', review: { reviewId: 'r1', draftingYn: 'N', menus: [], photos }, queueId, setReview: noop, reload: noop, readOnly: false, menusDirty: false, vlog,
  }));
  return { html, marks: html.split('찍은 시각 없음').length - 1 };
}

test('섞였으면 시각이 없는 사진에만 표시하고 그 수를 말한다', async () => {
  const { html, marks } = await draw([photo(1, { takenAt: AT }), photo(2, { takenAt: null }), photo(3, { takenAt: AT })]);
  assert.equal(marks, 1);
  assert.match(html, /02_fake\.png<\/p><p class="photo-no-time">찍은 시각 없음<\/p>/);
  assert.match(html, /찍은 시각이 없는 사진 1장은 이야기에 맞는 자리에 놓아요/);
});

test('종류별 보기에도 같은 표시가 붙는다', async () => {
  const { html, marks } = await draw([photo(1, { takenAt: AT, ...analysed }), photo(2, { takenAt: null, ...analysed })]);
  assert.match(html, /photo-groups/);
  assert.equal(marks, 1);
});

test('모두 있으면 표시가 없고, 모두 없으면 모두에 붙는다', async () => {
  const all = await draw([photo(1, { takenAt: AT }), photo(2, { takenAt: AT })]);
  assert.equal(all.marks, 0);
  assert.match(all.html, /초안에는 찍은 시간 순서로 들어가요\.<\/p>/);
  const none = await draw([photo(1, { takenAt: null }), photo(2, { takenAt: null })]);
  assert.equal(none.marks, 2);
  assert.match(none.html, /찍은 시각이 없어 올린 순서대로 들어가요\. 순서를 바꿀 수 있어요\.<\/p>/);
});

test('맛집 리뷰에는 표시도 찍은 시각 안내도 없다', async () => {
  const { html } = await draw([photo(1, { takenAt: null }), photo(2, { takenAt: AT })], { vlog: false });
  assert.doesNotMatch(html, /찍은/);
  assert.match(html, /사진을 길게 눌러 끌면 순서가 바뀌어요/);
});

test('takenAt 칸이 없는 옛 답이면 표시가 없고 안내는 예전 그대로다', async () => {
  const { html, marks } = await draw([photo(1), photo(2)]);
  assert.equal(marks, 0);
  assert.match(html, /여기서 바꾼 순서는 찍은 시간이 없는 사진에만 쓰여요/);
});

test('올리는 중인 사진에는 붙이지도 세지도 않는다', async () => {
  const { uploads } = await load();
  uploads.add('q-pending', [new File(['fake'], '09_waiting.png', { type: 'image/png' })], 1);
  const { html, marks } = await draw([photo(1, { takenAt: AT })], { queueId: 'q-pending' });
  assert.match(html, /09_waiting\.png/);
  assert.equal(marks, 0);
  assert.match(html, /초안에는 찍은 시간 순서로 들어가요\.<\/p>/);
});
