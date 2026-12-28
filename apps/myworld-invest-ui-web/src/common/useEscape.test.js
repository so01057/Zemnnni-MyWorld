/* 겹친 두 화면이 Escape를 나눠 받는가. 실제 훅을 작은 실행기로 돌리고 document는 필요한 것만 흉내 낸다 */
import { afterEach, test } from 'node:test';
import assert from 'node:assert/strict';
import React from 'react';
import { mountHooks } from '../../../myworld-ui-common/src/testing/mountHooks.js';
import { useEscape } from './useEscape.js';

afterEach(() => { delete globalThis.document; });

test('위에 창이 있으면 Escape는 그 창만 닫고, 창이 닫힌 뒤의 Escape는 뒤 화면을 닫는다', async () => {
  const listeners = new Set();
  globalThis.document = {
    addEventListener: (type, run) => listeners.add(run),
    removeEventListener: (type, run) => listeners.delete(run),
  };
  const open = { search: true, detail: true };
  const closeSearch = () => { open.search = false; };
  const closeDetail = () => { open.detail = false; };
  const detail = mountHooks(React, () => useEscape(closeDetail, !open.search));
  const search = mountHooks(React, () => useEscape(closeSearch, open.search));
  const press = async (key) => {
    [...listeners].forEach((run) => run({ key }));
    await detail.settle();
    await search.settle();
  };
  await detail.settle();
  await search.settle();

  await press('a');
  assert.deepEqual(open, { search: true, detail: true });
  await press('Escape');
  assert.deepEqual(open, { search: false, detail: true });
  await press('Escape');
  assert.deepEqual(open, { search: false, detail: false });
});
