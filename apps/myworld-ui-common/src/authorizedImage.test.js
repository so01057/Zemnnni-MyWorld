import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { bundle } from './testing/bundle.js';
import { PREVIEW_TEXT, fetchAuthorizedBlob, isHeifType, loadingLabel, placeholderLabel, previewState } from './authorizedImage.js';

test('HEIC·HEIF type을 대소문자·매개변수와 상관없이 알아본다', () => {
  assert.equal(isHeifType('image/heic'), true);
  assert.equal(isHeifType('IMAGE/HEIF'), true);
  assert.equal(isHeifType('image/heic; charset=binary'), true);
  assert.equal(isHeifType('image/png'), false);
  assert.equal(isHeifType(''), false);
  assert.equal(isHeifType(undefined), false);
});

test('받는 중·그림·HEIC·실패를 가른다', () => {
  assert.equal(previewState({ src: null, failed: false }), 'loading');
  assert.equal(previewState({ src: null, failed: true }), 'failed');
  assert.equal(previewState({ src: 'blob:x', type: 'image/png' }), 'image');
  assert.equal(previewState({ src: 'blob:x', type: 'image/heic' }), 'heic');
  assert.equal(previewState({ src: 'blob:x', type: 'image/heic', decodeFailed: true }), 'heic');
  assert.equal(previewState({ src: 'blob:x', type: 'image/jpeg', decodeFailed: true }), 'failed');
  assert.equal(previewState({ src: 'blob:x', type: '', decodeFailed: true }), 'failed');
});

test('자리 표시 문구', () => {
  assert.equal(PREVIEW_TEXT.heic.long, '이 브라우저에서는 미리보기를 볼 수 없는 형식(HEIC)이에요');
  assert.equal(PREVIEW_TEXT.failed.long, '사진을 불러오지 못했어요');
});

test('Authorization 헤더와 중단 신호를 붙여 받고, ok면 blob을 준다', async () => {
  const calls = [];
  const blob = { type: 'image/png' };
  const signal = new AbortController().signal;
  const fetchImpl = async (url, init) => { calls.push({ url, init }); return { ok: true, blob: async () => blob }; };
  assert.equal(await fetchAuthorizedBlob('https://gw/x.png', 'tok', { signal, fetchImpl }), blob);
  assert.deepEqual(calls, [{ url: 'https://gw/x.png', init: { headers: { Authorization: 'Bearer tok' }, signal } }]);
});

test('401 등 실패 응답은 재발급·재시도 없이 null', async () => {
  let count = 0;
  const fetchImpl = async () => { count += 1; return { ok: false, status: 401, blob: async () => assert.fail('본문을 읽지 않는다') }; };
  assert.equal(await fetchAuthorizedBlob('/x', 'tok', { fetchImpl }), null);
  assert.equal(count, 1);
});

test('훅은 url·토큰이 바뀌거나 사라질 때 요청을 중단하고 blob URL을 revoke한다', () => {
  const hook = readFileSync(new URL('./useAuthorizedImage.js', import.meta.url), 'utf8');
  assert.match(hook, /controller\.abort\(\);/);
  assert.match(hook, /if \(objectUrl\) URL\.revokeObjectURL\(objectUrl\);/);
  assert.match(hook, /\}, \[url, accessToken\]\);/);
});

test('자리 표시 접근성 이름은 alt가 비거나 없으면 안내 글만', () => {
  assert.equal(placeholderLabel('1번째 사진', '사진을 불러오지 못했어요'), '1번째 사진: 사진을 불러오지 못했어요');
  assert.equal(placeholderLabel('', '사진을 불러오지 못했어요'), '사진을 불러오지 못했어요');
  assert.equal(placeholderLabel(undefined, '사진을 불러오지 못했어요'), '사진을 불러오지 못했어요');
  assert.equal(loadingLabel('국수'), '국수 (불러오는 중)');
  assert.equal(loadingLabel(''), '불러오는 중');
});

/* authorizedImage.css의 바탕 규칙은 이 클래스에 걸린다. 앱 className도 함께 남아야 크기가 정해진다 */
test('자리 표시는 myworld-authorized-image 클래스를 그린다', async () => {
  const { default: render } = await bundle(`
    import { createElement } from 'react';
    import { renderToStaticMarkup } from 'react-dom/server';
    import AuthorizedImage from './AuthorizedImage.jsx';
    export default (props) => renderToStaticMarkup(createElement(AuthorizedImage, props));
  `);
  for (const placeholder of ['text', 'blank']) {
    const html = render({ url: 'https://gw/x.png', accessToken: 'tok', alt: '국수', className: 'photo', placeholder });
    const classes = /^<span class="([^"]*)"/.exec(html)?.[1].split(/\s+/) ?? [];
    for (const name of ['myworld-authorized-image', 'myworld-photo-placeholder', 'photo']) assert.ok(classes.includes(name), `${placeholder}: ${html}`);
  }
});
