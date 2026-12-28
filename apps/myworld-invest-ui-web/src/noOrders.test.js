/* 이 화면은 주문하지 않는다(T-76f에서 주문 창과 주문 API 호출을 없앴다). 그 코드가 되살아나면 여기서 걸린다 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync } from 'node:fs';
import { dirname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';
import { createInvestApi } from './api/investApi.js';

const src = dirname(fileURLToPath(import.meta.url));
const ORDER_CODE = /\/orders?\b|placeOrder|orderType|OrderModal|canOrder|주문/i;

test('서버 호출 모음의 어느 함수도 주문 경로를 부르지 않는다', () => {
  const called = [];
  const record = (method) => (path) => { called.push(`${method} ${path}`); return Promise.resolve(null); };
  const api = createInvestApi(Object.fromEntries(['get', 'post', 'put', 'patch', 'delete'].map((method) => [method, record(method)])));
  for (const call of Object.values(api)) call('id', 'id', 'id');
  assert.equal(called.length, Object.keys(api).length);
  assert.deepEqual(called.filter((line) => /order/i.test(line)), []);
});

test('화면 코드에 주문 창이나 주문 호출이 없다', () => {
  const files = readdirSync(src, { recursive: true, withFileTypes: true })
    .filter((entry) => entry.isFile() && /\.jsx?$/.test(entry.name) && !entry.name.endsWith('.test.js'))
    .map((entry) => join(entry.parentPath, entry.name));
  assert.ok(files.length > 20);
  assert.deepEqual(files.filter((file) => ORDER_CODE.test(readFileSync(file, 'utf8'))).map((file) => relative(src, file)), []);
});
