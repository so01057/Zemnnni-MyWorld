import { test } from 'node:test';
import assert from 'node:assert/strict';
import { copyRich } from './clipboard.js';

class FakeItem {
  constructor(parts) { this.parts = parts; }
}

/* execCommand('copy')가 copy 이벤트를 부르는 가짜 document */
function fakeDoc({ execResult = true } = {}) {
  const listeners = new Set();
  const data = {};
  const body = { children: [], appendChild(el) { this.children.push(el); el.remove = () => { this.children = this.children.filter((c) => c !== el); }; } };
  const doc = {
    body, data,
    createElement: () => { const el = { style: {}, setAttribute() {}, textContent: '' }; doc.created.push(el); return el; },
    created: [],
    addEventListener: (type, fn) => listeners.add(fn),
    removeEventListener: (type, fn) => listeners.delete(fn),
    execCommand: () => {
      const e = { clipboardData: { setData: (k, v) => { data[k] = v; } }, preventDefault() {} };
      listeners.forEach((fn) => fn(e));
      return execResult;
    },
    listeners,
  };
  return doc;
}

test('Clipboard API가 되면 html·plain 두 형식으로 쓴다', async () => {
  const written = [];
  const nav = { clipboard: { write: async (items) => { written.push(...items); } } };
  assert.equal(await copyRich({ html: '<p>a</p>', plain: 'a' }, { nav, doc: fakeDoc(), Item: FakeItem }), 'clipboard');
  assert.deepEqual(Object.keys(written[0].parts), ['text/html', 'text/plain']);
  assert.equal(await written[0].parts['text/html'].text(), '<p>a</p>');
  assert.equal(await written[0].parts['text/plain'].text(), 'a');
});

test('Clipboard API가 거절하면 선택 복사로, copy 이벤트에 두 형식을 넣고 정리한다', async () => {
  const nav = { clipboard: { write: async () => { throw new Error('NotAllowedError'); } } };
  const doc = fakeDoc();
  assert.equal(await copyRich({ html: '<p>b</p>', plain: 'b' }, { nav, doc, Item: FakeItem }), 'fallback');
  assert.deepEqual(doc.data, { 'text/html': '<p>b</p>', 'text/plain': 'b' });
  assert.equal(doc.body.children.length, 0);
  assert.equal(doc.listeners.size, 0);
});

test('둘 다 안 되면 false', async () => {
  assert.equal(await copyRich({ html: 'x', plain: 'x' }, { nav: {}, doc: fakeDoc({ execResult: false }), Item: undefined }), false);
  assert.equal(await copyRich({ html: 'x', plain: 'x' }, { nav: {}, doc: {}, Item: undefined }), false);
});

test('선택 복사의 화면 밖 칸에는 html이 아니라 plain 글자만 넣는다(협찬 코드 원격 이미지를 부르지 않게, T-40bb)', async () => {
  const doc = fakeDoc();
  const html = '<a href="https://sponsor.example.test/c"><img src="https://sponsor.example.test/t.gif"></a>';
  assert.equal(await copyRich({ html, plain: '[협찬 코드: HTML 복사로 들어가요]' }, { nav: {}, doc, Item: undefined }), 'fallback');
  assert.equal(doc.created[0].textContent, '[협찬 코드: HTML 복사로 들어가요]');
  assert.equal('innerHTML' in doc.created[0], false);
  assert.equal(doc.data['text/html'], html);
});
