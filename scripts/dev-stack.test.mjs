/* 로컬 스택 스크립트(scripts/dev-stack.sh)의 시험. 스택을 띄우지 않고 Docker 도 쓰지 않는다. bash scripts/verify.sh lint 가 돌린다. */
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { dirname, join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');

const LOCAL = [
  'http://localhost',
  'http://localhost:8080/v1',
  'http://LOCALHOST:18080',
  'http://localhost:/v1',
  'http://localhost?a=1',
  'http://localhost#a',
  'http://127.0.0.1:9000',
  'https://127.0.0.1/v1/search',
  'http://Host.Docker.Internal:9000/v1',
  'http://fake-naver:8080',
  'http://fake_naver2/v1',
  'http://Fake-Naver',
  'http://user@fake-naver:8080',
  'http://[::1]',
  'http://[::1]:8080/v1',
];
const NOT_LOCAL = [
  '',
  'localhost',
  'http://',
  'http://:8080',
  'https://openapi.example.test',
  'http://a.example.test/v1',
  'http://example.test?a',
  'http://example.test#a',
  'http://example.test?a/b',
  'http://localhost.example.test',
  'http://localhost@example.test',
  'http://example.test\\@localhost',
  'http://127.0.0.2',
  'http://127.1',
  'http://1234',
  'http://9name',
  'http://-name',
  'http://_name',
  'http://na%6de',
  'http://name!',
  'http://name:80a',
  'http://name:80:90',
  'http://[::2]',
  'http://[::1',
  'http://[fe80::1]:8080',
  'http://[::1]a',
  'http://[::1].example.test',
  'http://[example.test]',
];

/* 스크립트에서 함수만 꺼내 한 줄에 주소 하나씩 물어본다: 로컬이면 1, 아니면 0 */
function isLocal(urls) {
  const script = `eval "$(sed -n '/^naver_api_is_local() {$/,/^}$/p' scripts/dev-stack.sh)"
while IFS= read -r url; do if naver_api_is_local "$url"; then echo 1; else echo 0; fi; done`;
  const out = execFileSync('bash', ['-c', script], { cwd: root, input: urls.map((u) => `${u}\n`).join(''), encoding: 'utf8' });
  return out.trim().split(/\r?\n/).map((line) => line === '1');
}

function envOf(extra) {
  return execFileSync('bash', ['scripts/dev-stack.sh', 'env', 'yuunnmy'], { cwd: root, env: { ...process.env, ...extra }, encoding: 'utf8' });
}

test('주소를 로컬로 보는 규칙', () => {
  const urls = [...LOCAL, ...NOT_LOCAL];
  const got = isLocal(urls);
  assert.equal(got.length, urls.length);
  assert.deepEqual(urls.filter((_, i) => got[i]), LOCAL);
});

test('로컬 주소일 때만 그 주소의 키를 넘긴다', () => {
  const local = envOf({ YUUNNMY_NAVER_SEARCH_BASE_URL: 'http://fake-naver:8080', YUUNNMY_NAVER_MAP_BASE_URL: 'https://openapi.example.test' });
  assert.doesNotMatch(local, /^YUUNNMY_NAVER_SEARCH_CLIENT_(ID|SECRET)=/m);
  assert.match(local, /^YUUNNMY_NAVER_MAP_CLIENT_ID=$/m);
  assert.match(local, /^YUUNNMY_NAVER_MAP_CLIENT_SECRET=$/m);
  const none = envOf({ YUUNNMY_NAVER_SEARCH_BASE_URL: '', YUUNNMY_NAVER_MAP_BASE_URL: 'http://[::1]:8080' });
  assert.match(none, /^YUUNNMY_NAVER_SEARCH_CLIENT_ID=$/m);
  assert.doesNotMatch(none, /^YUUNNMY_NAVER_MAP_CLIENT_(ID|SECRET)=/m);
});
