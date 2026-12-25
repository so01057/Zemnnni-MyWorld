import assert from 'node:assert/strict';
import { EventEmitter } from 'node:events';
import { test } from 'node:test';
import { runInNewContext } from 'node:vm';
import { SETTLE_MS, toastCount } from './toast.js';
import { watchTitle } from './title-watch.js';
import { parseUnreadTitle } from './unread.js';

const settle = () => new Promise((resolve) => setImmediate(resolve));

/*
 * Electron 45 에서 재 본 제목의 움직임을 흉내 낸 창. watchTitle 이 문서 안에서 돌리는 코드를 그대로 실행한다.
 * - 제목은 문서와 히스토리 항목이 따로 갖는다. 문서 제목이 바뀌면 지금 항목에 적고, 항목의 제목이 달라졌을 때만 page-title-updated 가 온다.
 * - pushState 는 지금 제목을 가진 새 항목을 만들고, history.back() 은 문서 제목을 두고 앞 항목의 옛 제목을 page-title-updated 로 보낸다.
 */
class FakeContents extends EventEmitter {
  load(title) {
    this.observers = new Set();
    this.document = { title, head: {} };
    this.entries = [title];
    this.index = 0;
    this.emit('did-navigate', {});
    this.emit('dom-ready', {});
  }

  setTitle(title) {
    this.document.title = title;
    for (const observer of [...this.observers]) observer.callback();
    if (this.entries[this.index] === title) return;
    this.entries[this.index] = title;
    this.emit('page-title-updated', {}, title);
  }

  pushState() {
    this.entries = [...this.entries.slice(0, this.index + 1), this.document.title];
    this.index += 1;
    this.emit('did-navigate-in-page', {});
  }

  back() {
    this.index -= 1;
    this.emit('did-navigate-in-page', {});
    if (this.entries[this.index] !== this.document.title) this.emit('page-title-updated', {}, this.entries[this.index]);
  }

  executeJavaScriptInIsolatedWorld(_worldId, [{ code }]) {
    const { document, observers } = this;
    class MutationObserver {
      constructor(callback) {
        this.callback = callback;
      }
      observe() {
        observers.add(this);
      }
      disconnect() {
        observers.delete(this);
      }
    }
    return runInNewContext(code, { document, MutationObserver, Promise });
  }
}

async function open(title) {
  const contents = new FakeContents();
  const seen = [];
  watchTitle(contents, (next) => seen.push(next));
  contents.load(title);
  await settle();
  return { contents, seen };
}

test('watchTitle: 방을 읽고 history.back() 으로 돌아와도 옛 수가 되살아나지 않는다', async () => {
  const { contents, seen } = await open('알림');
  const events = [];
  contents.on('page-title-updated', (_event, title) => events.push(title));
  contents.setTitle('(3) 알림');
  await settle();
  contents.pushState();
  contents.setTitle('알림');
  await settle();
  contents.back();
  await settle();
  assert.equal(events.at(-1), '(3) 알림', '이벤트의 제목은 옛 것이다');
  assert.deepEqual(seen, ['알림', '(3) 알림', '알림']);
});

test('watchTitle: 돌아온 뒤의 새 알림은 이벤트가 오지 않는 수여도 토스트가 된다', async () => {
  const { contents, seen } = await open('알림');
  contents.setTitle('(1) 알림');
  await settle();
  contents.pushState();
  contents.setTitle('알림');
  await settle();
  contents.back();
  await settle();
  let events = 0;
  contents.on('page-title-updated', () => (events += 1));
  contents.setTitle('(1) 알림');
  await settle();
  assert.equal(events, 0, '옛 항목의 제목과 같아서 이벤트가 없다');
  const [previous, next] = seen.slice(-2).map(parseUnreadTitle);
  assert.equal(toastCount({ previous, next, visible: false, focused: false, msSinceLoad: SETTLE_MS }), 1);
});

test('watchTitle: 문서가 바뀌면 새 문서만 본다', async () => {
  const { contents, seen } = await open('(2) 알림');
  const old = contents.observers;
  const oldDocument = contents.document;
  contents.load('로그인');
  await settle();
  oldDocument.title = '(9) 알림';
  for (const observer of [...old]) observer.callback();
  await settle();
  assert.deepEqual(seen, ['(2) 알림', '로그인']);
  contents.setTitle('알림');
  await settle();
  assert.deepEqual(seen, ['(2) 알림', '로그인', '알림']);
});

test('watchTitle: 읽지 못하면 멈췄다가 다음 문서에서 다시 본다', async () => {
  const contents = new FakeContents();
  const seen = [];
  const run = contents.executeJavaScriptInIsolatedWorld;
  contents.executeJavaScriptInIsolatedWorld = () => Promise.reject(new Error('문서가 없다'));
  watchTitle(contents, (next) => seen.push(next));
  contents.load('(1) 알림');
  await settle();
  assert.deepEqual(seen, []);
  contents.executeJavaScriptInIsolatedWorld = run;
  contents.load('(2) 알림');
  await settle();
  assert.deepEqual(seen, ['(2) 알림']);
});
