import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { runInNewContext } from 'node:vm';
import { RETRY_URL } from '../lib/navigation.js';

const read = (path) => readFileSync(new URL(path, import.meta.url), 'utf8').replaceAll('\r\n', '\n');

function openPage(search = '') {
  const element = (text = '') => ({
    textContent: text,
    attributes: {},
    focused: false,
    getAttribute(name) {
      return this.attributes[name] ?? null;
    },
    setAttribute(name, value) {
      this.attributes[name] = value;
    },
    addEventListener(_type, listener) {
      this.click = listener;
    },
    focus() {
      this.focused = true;
    },
  });
  const elements = { retry: element('다시 시도'), status: element() };
  const visited = [];
  const timers = [];
  runInNewContext(read('./offline.js'), {
    document: { getElementById: (id) => elements[id] },
    location: { search, assign: (url) => visited.push(url) },
    setTimeout: (run) => timers.push(run),
    URLSearchParams,
  });
  return { ...elements, visited, runTimers: () => timers.splice(0).forEach((run) => run()) };
}

test('다시 시도: 누르면 "다시 시도하는 중…"이 되고 또 눌러도 한 번만 부른다', () => {
  const { retry, status, visited, runTimers } = openPage();
  assert.equal(status.textContent, '');
  retry.click();
  retry.click();
  assert.equal(retry.textContent, '다시 시도하는 중…');
  assert.equal(retry.getAttribute('aria-disabled'), 'true');
  runTimers();
  assert.deepEqual(visited, [RETRY_URL]);
});

test('또 실패하면 시각을 보인다. 눌러서 실패했으면 단추로 초점을 돌리고 뜬 뒤에 적어 읽히게 한다', () => {
  const failedAt = Date.now();
  const line = `아직 연결되지 않았어요(${new Date(failedAt).toLocaleTimeString('ko-KR')})`;
  const auto = openPage(`?failedAt=${failedAt}&manual=0`);
  assert.equal(auto.status.textContent, line);
  assert.equal(auto.retry.focused, false);
  const manual = openPage(`?failedAt=${failedAt}&manual=1`);
  assert.equal(manual.retry.focused, true);
  assert.equal(manual.status.textContent, '');
  manual.runTimers();
  assert.equal(manual.status.textContent, line);
});

test('offline.css: 색이 주석에 적은 디자인 토큰의 라이트·다크 값과 같다', () => {
  const css = read('./offline.css');
  const tokens = read('../../../myworld-ui-common/src/themeTokens.css');
  const tokenValues = (name) => [...tokens.matchAll(new RegExp(`${name}: (#[0-9a-f]{6});`, 'g'))].map((match) => match[1]);
  const [light, dark] = css.split('@media (prefers-color-scheme: dark)');
  for (const [block, index] of [[light, 0], [dark, 1]]) {
    const colors = [...block.matchAll(/^\s*--[\w-]+: (#[0-9a-f]{6}); \/\* (--mw-color-[\w-]+) \*\/$/gm)];
    assert.equal(colors.length, 7);
    for (const [, value, name] of colors) assert.equal(value, tokenValues(name)[index], `${name} ${index ? '다크' : '라이트'}`);
  }
  assert.equal(css.match(/#[0-9a-f]{3,8}\b/gi).length, 14, '주석 없는 색이 없다');
});
