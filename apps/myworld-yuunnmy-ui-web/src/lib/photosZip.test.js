import { test } from 'node:test';
import assert from 'node:assert/strict';
import { DownloadError } from './autopost.js';
import { downloadPhotosZip, photosZipFileName, photosZipPath, zipBannerText, zipErrorText, zipProgressText, zipSavedText } from './photosZip.js';

const BYTES = new TextEncoder().encode('지어낸 zip 바이트 PK0123456789');
const URL_ = 'http://localhost:8080/api/v1/yuunnmy/review/reviews/R1/photos.zip?draftVersion=2';

/* 바이트를 두 조각으로 흘려 주는 가짜 fetch. length가 없으면 Content-Length를 주지 않는다(서버가 흘려 보낼 때) */
function fakeFetch(bytes, { status = 200, length = true, seen = [] } = {}) {
  return async (url, init) => {
    seen.push({ url, init });
    if (init.signal?.aborted) throw Object.assign(new Error('aborted'), { name: 'AbortError' });
    const half = Math.floor(bytes.byteLength / 2);
    const body = new ReadableStream({ start(c) { c.enqueue(bytes.slice(0, half)); c.enqueue(bytes.slice(half)); c.close(); } });
    const headers = length ? { 'Content-Length': String(bytes.byteLength) } : {};
    return new Response(status === 200 ? body : null, { status, headers });
  };
}

test('주소·파일 이름: 이 초안 버전, 가게 이름 없음', () => {
  assert.equal(photosZipPath('R 1', 2), '/api/v1/yuunnmy/review/reviews/R%201/photos.zip?draftVersion=2');
  assert.equal(photosZipFileName('R1', 2), 'review-R1-v2-photos.zip');
});

test('Authorization을 붙여 받고 진행을 알린다(크기를 모르면 받은 양만)', async () => {
  const seen = [];
  const progress = [];
  const blob = await downloadPhotosZip({
    url: URL_, accessToken: 'tok', fetchImpl: fakeFetch(BYTES, { length: false, seen }), onProgress: (r, t) => progress.push([r, t]),
  });
  assert.equal(seen[0].url, URL_);
  assert.equal(seen[0].init.headers.Authorization, 'Bearer tok');
  assert.equal(blob.type, 'application/zip');
  assert.deepEqual(new Uint8Array(await blob.arrayBuffer()), BYTES);
  assert.deepEqual(progress.at(0), [0, 0]);
  assert.deepEqual(progress.at(-1), [BYTES.byteLength, 0]);
  const withLength = await downloadPhotosZip({ url: URL_, accessToken: 'tok', fetchImpl: fakeFetch(BYTES) });
  assert.equal(withLength.size, BYTES.byteLength);
});

test('실패 종류', async () => {
  const kind = async (opts) => {
    try { await downloadPhotosZip({ url: URL_, accessToken: 't', ...opts }); return 'ok'; } catch (e) { assert.ok(e instanceof DownloadError); return e.kind; }
  };
  assert.equal(await kind({ fetchImpl: fakeFetch(BYTES, { status: 401 }) }), 'auth');
  assert.equal(await kind({ fetchImpl: fakeFetch(BYTES, { status: 404 }) }), 'gone');
  assert.equal(await kind({ fetchImpl: fakeFetch(BYTES, { status: 500 }) }), 'http');
  assert.equal(await kind({ fetchImpl: fakeFetch(new Uint8Array(0), { length: false }) }), 'empty');
  assert.equal(await kind({ fetchImpl: async () => { throw new TypeError('Failed to fetch'); } }), 'network');
  const abort = new AbortController();
  abort.abort();
  assert.equal(await kind({ fetchImpl: fakeFetch(BYTES), signal: abort.signal }), 'canceled');
});

test('진행·실패 글', () => {
  assert.equal(zipProgressText(1.5 * 1024 * 1024, 0), '사진 1.5MB 받는 중');
  assert.equal(zipProgressText(1024 * 1024, 2 * 1024 * 1024), '사진 1.0MB / 2.0MB 받는 중');
  assert.equal(zipErrorText(new DownloadError('http', 503)), '사진을 받지 못했어요. (503)');
  assert.ok(zipSavedText('review-r1-v2-photos.zip').includes('(review-r1-v2-photos.zip)'));
  assert.ok(zipErrorText(new DownloadError('auth')).includes('로그인'));
  assert.ok(zipErrorText(undefined));
});

test('협찬 배너 한 줄은 zip 맨 앞 파일 이름을 말하고, 이름이 없으면 00_협찬배너', () => {
  assert.ok(zipBannerText('00_협찬배너.png').startsWith('맨 앞 00_협찬배너.png 파일은 협찬 배너예요.'));
  assert.ok(zipBannerText('00_협찬배너.png').includes('협찬처 링크'));
  assert.ok(zipBannerText('').startsWith('맨 앞 00_협찬배너 파일'));
  assert.ok(zipBannerText(undefined).startsWith('맨 앞 00_협찬배너 파일'));
});
