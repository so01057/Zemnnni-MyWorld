import test from 'node:test';
import assert from 'node:assert/strict';
import { VIEW_STORAGE_KEY, pushView, rememberView, resolveView, searchWithout } from './calendarView.js';

const store = (value) => {
  const data = value ? { [VIEW_STORAGE_KEY]: value } : {};
  return { getItem: (k) => data[k] ?? null, setItem: (k, v) => { data[k] = v; } };
};
/* 주소 쌓기와 뒤로 가기만 흉내 낸 브라우저 */
function browser(search, storage) {
  const stack = [`/${search}`];
  const location = { pathname: '/', get search() { return stack.at(-1).slice(1); } };
  const history = { state: null, replaceState: (_s, _t, url) => { stack[stack.length - 1] = url; }, pushState: (_s, _t, url) => { stack.push(url); } };
  return { env: { location, history, storage }, stack, back: () => stack.pop() };
}

test('주소, 기억한 값, 월간 순서로 정하고 모르는 값은 버린다', () => {
  assert.equal(resolveView('?view=month', store('week')), 'month');
  assert.equal(resolveView('', store('week')), 'week');
  assert.equal(resolveView('?view=year', store('decade')), 'month');
  assert.equal(resolveView('', null), 'month');
});

test('저장소가 막혀도 월간으로 열리고 바꾸기도 멈추지 않는다', (t) => {
  t.mock.method(console, 'warn', () => {});
  const blocked = { getItem() { throw new Error('SecurityError'); }, setItem() { throw new Error('SecurityError'); } };
  assert.equal(resolveView('', blocked), 'month');
  assert.doesNotThrow(() => rememberView(blocked, 'week'));
});

test('보기를 바꾸면 새로 고침에 남고, 뒤로 가면 앞 보기로 돌아간다', () => {
  const storage = store();
  const { env, stack, back } = browser('?eventId=e1', storage);
  pushView(env, 'month', 'week');
  assert.deepEqual(stack, ['/?eventId=e1&view=month', '/?eventId=e1&view=week']);
  assert.equal(resolveView(env.location.search, storage), 'week');
  assert.equal(resolveView('', storage), 'week', '새로 연 창');
  back();
  assert.equal(resolveView(env.location.search, storage), 'month');
});

test('딥링크 값을 지울 때 보기는 남긴다', () => {
  assert.equal(searchWithout('?eventId=e1&view=week', 'eventId'), '?view=week');
  assert.equal(searchWithout('?joinCode=AB', 'joinCode'), '');
});
