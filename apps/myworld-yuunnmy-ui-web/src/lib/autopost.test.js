import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import {
  DownloadError, downloadErrorText, downloadRelease, formatMb, formatReleaseDate, joinChunks, latestView, progressPercent, progressText,
  sameSha256, toHex,
} from './autopost.js';

const BYTES = new TextEncoder().encode('지어낸 zip 바이트 0123456789');
const SHA = createHash('sha256').update(BYTES).digest('hex');
const RELEASE = { version: '0.0.1-test', fileName: 'autopost-0.0.1-test-win64.zip', byteSize: BYTES.byteLength, sha256: SHA };
const URL_ = 'http://localhost:8080/api/v1/yuunnmy/review/desktop-releases/latest/file';

/* 받은 바이트를 두 조각으로 흘려 주는 가짜 fetch */
function fakeFetch(bytes, { status = 200, seen = [] } = {}) {
  return async (url, init) => {
    seen.push({ url, init });
    if (init.signal?.aborted) throw Object.assign(new Error('aborted'), { name: 'AbortError' });
    const half = Math.floor(bytes.byteLength / 2);
    const body = new ReadableStream({
      start(c) { c.enqueue(bytes.slice(0, half)); c.enqueue(bytes.slice(half)); c.close(); },
    });
    return new Response(status === 200 ? body : null, { status, headers: { 'Content-Length': String(bytes.byteLength) } });
  };
}

test('MB·날짜·진행 글', () => {
  assert.equal(formatMb(1.5 * 1024 * 1024), '1.5MB');
  assert.equal(formatMb(150 * 1024 * 1024), '150MB');
  assert.equal(formatMb(undefined), '');
  assert.equal(formatReleaseDate('2026-12-09T10:20:30+09:00'), '2026년 12월 9일');
  assert.equal(formatReleaseDate(null), '');
  assert.equal(progressPercent(50, 200), 25);
  assert.equal(progressPercent(10, 0), 0);
  assert.equal(progressText(3 * 1024 * 1024, 12 * 1024 * 1024), '3.0MB / 12MB 받는 중 (25%)');
  assert.equal(progressText(3 * 1024 * 1024, 0), '3.0MB 받는 중');
});

test('latest가 404면 아직 없음, 다른 실패는 오류', () => {
  assert.deepEqual(latestView(RELEASE, null), { view: 'release', release: RELEASE });
  assert.deepEqual(latestView(null, { status: 404, code: 'REVIEW035' }), { view: 'none' });
  const err = { status: 500 };
  assert.deepEqual(latestView(null, err), { view: 'error', error: err });
});

test('해시·조각 잇기', () => {
  assert.equal(toHex(new Uint8Array([0, 15, 255]).buffer), '000fff');
  assert.ok(sameSha256('AB', 'ab'));
  assert.ok(!sameSha256('', ''));
  assert.deepEqual([...joinChunks([new Uint8Array([1, 2]), new Uint8Array([3])], 3)], [1, 2, 3]);
});

test('Authorization을 붙여 받고, 진행을 알리고, 해시가 맞으면 zip Blob', async () => {
  const seen = [];
  const progress = [];
  const blob = await downloadRelease({
    url: URL_, accessToken: 'tok', release: RELEASE, fetchImpl: fakeFetch(BYTES, { seen }), onProgress: (r, t) => progress.push([r, t]),
  });
  assert.equal(seen[0].init.headers.Authorization, 'Bearer tok');
  assert.equal(blob.size, BYTES.byteLength);
  assert.equal(blob.type, 'application/zip');
  assert.deepEqual(progress.at(-1), [BYTES.byteLength, BYTES.byteLength]);
  assert.equal(progress.length, 3);
});

test('해시가 다르면 Blob을 만들지 않고 hash 오류', async () => {
  await assert.rejects(
    downloadRelease({ url: URL_, accessToken: 't', release: { ...RELEASE, sha256: '0'.repeat(64) }, fetchImpl: fakeFetch(BYTES) }),
    (e) => e instanceof DownloadError && e.kind === 'hash',
  );
  assert.match(downloadErrorText(new DownloadError('hash')), /저장하지 않았어요/);
});

test('크기가 다르거나 401·404·500·끊김·취소·Web Crypto 없음', async () => {
  const kind = async (opts) => {
    try {
      await downloadRelease({ url: URL_, accessToken: 't', release: RELEASE, fetchImpl: fakeFetch(BYTES), ...opts });
      return 'ok';
    } catch (e) { return e.kind; }
  };
  assert.equal(await kind({ release: { ...RELEASE, byteSize: BYTES.byteLength - 1 } }), 'size');
  assert.equal(await kind({ release: { ...RELEASE, byteSize: BYTES.byteLength + 1 } }), 'size');
  assert.equal(await kind({ fetchImpl: fakeFetch(BYTES, { status: 401 }) }), 'auth');
  assert.equal(await kind({ fetchImpl: fakeFetch(BYTES, { status: 404 }) }), 'gone');
  assert.equal(await kind({ fetchImpl: fakeFetch(BYTES, { status: 500 }) }), 'http');
  assert.equal(await kind({ fetchImpl: async () => { throw new TypeError('Failed to fetch'); } }), 'network');
  const controller = new AbortController();
  controller.abort();
  assert.equal(await kind({ signal: controller.signal }), 'canceled');
  assert.equal(await kind({ subtle: null }), 'crypto');
  assert.equal(downloadErrorText(new DownloadError('http', 502)), '내려받지 못했어요. (502)');
});
