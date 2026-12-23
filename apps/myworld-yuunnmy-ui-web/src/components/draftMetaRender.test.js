/*
 * 초안의 태그·대표사진 칸이 그리는 모양(T-40df). 실제 컴포넌트를 esbuild로 묶어 서버 렌더로 그려 본다.
 * 태그 20개일 때 개수 줄이 오류 색이 아닌지, 대표사진 칸의 서버 오류·저절로 풀림 안내가 그룹 설명(aria-describedby)에 이어지는지.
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
const loadComponents = () => (loaded ??= bundle());

async function bundle() {
  const out = await build({
    stdin: {
      contents: `
        import { createElement } from 'react';
        import { renderToStaticMarkup } from 'react-dom/server';
        import { CoverPicker, TagsField } from './DraftMeta.jsx';
        export { createElement, renderToStaticMarkup, CoverPicker, TagsField };
      `,
      resolveDir: here,
      loader: 'jsx',
    },
    bundle: true, write: false, format: 'esm', platform: 'browser', jsx: 'automatic', logLevel: 'silent',
    loader: { '.js': 'jsx', '.css': 'empty', '.svg': 'empty', '.png': 'empty' },
    define: { 'import.meta.env': '{}', 'process.env.NODE_ENV': '"production"' },
  });
  const dir = mkdtempSync(join(tmpdir(), 'yuunnmy-draft-meta-render-'));
  try {
    const file = join(dir, 'bundle.mjs');
    writeFileSync(file, out.outputFiles[0].text);
    return await import(pathToFileURL(file).href);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

const tagsOf = (n) => Array.from({ length: n }, (_, i) => `지어낸태그${i}`);

test('태그가 20개여도 개수 줄은 보통 개수 색이고, 거절 안내는 아직 없다', async () => {
  const { createElement: h, renderToStaticMarkup: render, TagsField } = await loadComponents();
  const full = render(h(TagsField, { tags: tagsOf(20), onChange() {}, error: null }));
  assert.match(full, /<p class="small field-count" id="[^"]+-count">태그 20\/20개 · 10~20개 추천<\/p>/);
  assert.doesNotMatch(full, /field-error|inline-warning/);
  assert.match(full, /placeholder="20개를 다 채웠어요\. 지운 뒤 더해요\."/);
  assert.match(full, /여러 개는 쉼표·줄바꿈이나 #로 나눠 붙여 넣으세요/);
  /* 서버 오류(errors.tags)만 오류 색 */
  const failed = render(h(TagsField, { tags: tagsOf(3), onChange() {}, error: '지어낸 오류' }));
  assert.match(failed, /<p class="field-error small" id="[^"]+-err">지어낸 오류<\/p>/);
});

const photos = [{ photoId: 'P1', fileName: '01_지어낸.jpg', url: '/photos/P1', caption: '지어낸 사진' }];
const blocks = [{ type: 'image', file: '01_지어낸.jpg' }];

test('대표사진 칸의 서버 오류 줄은 id가 있고 그룹의 aria-describedby에 이어진다', async () => {
  const { createElement: h, renderToStaticMarkup: render, CoverPicker } = await loadComponents();
  const html = render(h(CoverPicker, { blocks, photos, accessToken: 'fake', cover: 'P1', onToggle() {}, error: '지어낸 대표 오류' }));
  const id = html.match(/<p class="field-error small" id="([^"]+)">지어낸 대표 오류<\/p>/)?.[1];
  assert.ok(id, html);
  const described = html.match(/role="group"[^>]*aria-describedby="([^"]+)"/)?.[1].split(' ');
  assert.ok(described.includes(id), described.join(' '));
  /* 오류가 없으면 없는 id를 가리키지 않는다 */
  const clean = render(h(CoverPicker, { blocks, photos, accessToken: 'fake', cover: 'P1', onToggle() {}, error: null }));
  assert.equal(clean.match(/role="group"[^>]*aria-describedby="([^"]+)"/)?.[1].split(' ').length, 1);
});

test('대표가 저절로 풀린 안내는 대표사진 칸에 보이고 그룹 설명에 이어진다', async () => {
  const { createElement: h, renderToStaticMarkup: render, CoverPicker } = await loadComponents();
  const html = render(h(CoverPicker, { blocks: [], photos, accessToken: 'fake', cover: null, onToggle() {}, error: null, notice: '대표사진이 블록에서 빠져 풀렸어요.' }));
  const id = html.match(/<p class="inline-warning small" id="([^"]+)">.*?대표사진이 블록에서 빠져 풀렸어요\.<\/p>/)?.[1];
  assert.ok(id, html);
  assert.ok(html.match(/role="group"[^>]*aria-describedby="([^"]+)"/)?.[1].split(' ').includes(id));
  const none = render(h(CoverPicker, { blocks, photos, accessToken: 'fake', cover: null, onToggle() {}, error: null, notice: '' }));
  assert.doesNotMatch(none, /빠져 풀렸어요/);
});
