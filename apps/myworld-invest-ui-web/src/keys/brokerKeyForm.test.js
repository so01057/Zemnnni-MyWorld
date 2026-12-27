/* 키 관리 창의 판단. 키와 계좌 값은 모두 지어낸 짧은 글자다 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  EMPTY_KEY_FORM, accountOptionText, changesCredentials, isSupportedKey, keyBody, keyCheckNotice, keyCheckWarning, keyFailure,
  needsAccountChoice, nicknameError, nicknameOf, selectedAccountSeq, splitKeys, validateKeyForm,
} from './brokerKeyForm.js';
import { focusAfterRemoval, focusContentIfLost, focusWhenShown, followOpener } from '../common/focusAfter.js';
import { createInvestApi } from '../api/investApi.js';

test('명칭 바로 고치기는 PATCH /broker-keys/{id}/nickname으로 다듬은 명칭만 보낸다', () => {
  assert.equal(nicknameOf('  토스 연금  '), '토스 연금');
  assert.equal(nicknameOf(null), '');
  const calls = [];
  const api = createInvestApi({ patch: (path, body) => { calls.push([path, body]); } });
  api.updateBrokerKeyNickname('k1', nicknameOf(' 새 이름 '));
  assert.deepEqual(calls, [['/api/v1/invest/broker-keys/k1/nickname', { nickname: '새 이름' }]]);
});

test('누른 버튼이 사라진 뒤의 포커스: 나타나면 옮기고, 지운 줄이 없어진 뒤 갈 곳을 잃었을 때만 옮긴다', () => {
  const spot = () => { const el = { focused: 0, isConnected: true, focus(options) { el.focused += 1; el.options = options; } }; return el; };
  /* 아직 없으면 기다리고, 나타나면 옮긴다 */
  let shown = null;
  const whenShown = focusWhenShown(() => shown);
  assert.equal(whenShown(), false);
  shown = spot();
  assert.equal(whenShown(), true);
  assert.equal(shown.focused, 1);

  const body = spot();
  const fallback = spot();
  /* 줄이 아직 있으면 기다린다 */
  let row = spot();
  const afterRemoval = focusAfterRemoval(() => row, () => fallback, { body, activeElement: body });
  assert.equal(afterRemoval(), false);
  assert.equal(fallback.focused, 0);
  /* 줄이 없어지고 포커스가 body로 빠졌으면 옮긴다 */
  row = null;
  assert.equal(afterRemoval(), true);
  assert.equal(fallback.focused, 1);
  /* 사라진 요소가 포커스를 쥐고 있어도 옮긴다 */
  assert.equal(focusAfterRemoval(() => null, () => fallback, { body, activeElement: { isConnected: false } })(), true);
  assert.equal(fallback.focused, 2);
  /* 포커스가 이미 다른 자리에 있으면 건드리지 않는다 */
  assert.equal(focusAfterRemoval(() => null, () => fallback, { body, activeElement: spot() })(), true);
  assert.equal(fallback.focused, 2);
});

test('서버가 준 supported를 따르고, 옛 응답이면 토스만 지원한다', () => {
  assert.equal(isSupportedKey({ brokerCode: 'TOSS', supported: true }), true);
  assert.equal(isSupportedKey({ brokerCode: 'KIWOOM', supported: false }), false);
  assert.equal(isSupportedKey({ brokerCode: 'TOSS' }), true);
  assert.equal(isSupportedKey({ brokerCode: 'KIS' }), false);
  const { supported, unsupported } = splitKeys([
    { id: 'A', brokerCode: 'TOSS', supported: true }, { id: 'B', brokerCode: 'KIWOOM', supported: false }, { id: 'C', brokerCode: 'KIS', supported: false },
  ]);
  assert.deepEqual(supported.map((k) => k.id), ['A']);
  assert.deepEqual(unsupported.map((k) => k.id), ['B', 'C']);
  assert.deepEqual(splitKeys(null), { supported: [], unsupported: [] });
});

test('새 키는 App Key와 App Secret이 있어야 하고, 고칠 때는 비워도 된다', () => {
  assert.deepEqual(validateKeyForm(EMPTY_KEY_FORM, false), { appKey: 'App Key를 적어 주세요.', appSecret: 'App Secret을 적어 주세요.' });
  assert.deepEqual(validateKeyForm({ nickname: '', appKey: ' ', appSecret: 'made-up' }, false), { appKey: 'App Key를 적어 주세요.' });
  assert.deepEqual(validateKeyForm(EMPTY_KEY_FORM, true), {});
  assert.deepEqual(validateKeyForm({ nickname: '', appKey: 'made-up', appSecret: 'made-up' }, false), {});
});

test('본문의 증권사는 늘 토스이고 계좌번호 입력은 없다', () => {
  assert.deepEqual(keyBody({ nickname: ' 토스 일반 ', appKey: ' made-up-key ', appSecret: 'made-up-secret' }, ''),
    { brokerCode: 'TOSS', nickname: '토스 일반', appKey: 'made-up-key', appSecret: 'made-up-secret' });
  assert.equal('accountNo' in keyBody(EMPTY_KEY_FORM, ''), false);
  assert.equal('accountNo' in keyBody(EMPTY_KEY_FORM, undefined), false);
});

test('계좌를 골랐을 때만 그 accountSeq를 싣는다', () => {
  assert.equal(keyBody(EMPTY_KEY_FORM, '2').accountNo, '2');
});

test('계좌 고르기는 둘 이상일 때만 보인다', () => {
  assert.equal(needsAccountChoice([]), false);
  assert.equal(needsAccountChoice([{ accountSeq: '1' }]), false);
  assert.equal(needsAccountChoice([{ accountSeq: '1' }, { accountSeq: '2' }]), true);
  assert.equal(needsAccountChoice(null), false);
});

test('저장된 값과 같은 계좌를 고르고, 없으면 첫 계좌', () => {
  const accounts = [{ accountSeq: '1', name: '종합매매', tail: '0001' }, { accountSeq: '2', name: '연금저축', tail: '0002' }];
  assert.equal(selectedAccountSeq(accounts, '2'), '2');
  assert.equal(selectedAccountSeq(accounts, null), '1');
  assert.equal(selectedAccountSeq(accounts, '옛값'), '1');
  assert.equal(selectedAccountSeq([], '2'), '');
});

test('고르기 목록에는 계좌 종류 이름과 끝 네 자리만 보인다', () => {
  assert.equal(accountOptionText({ accountSeq: '1', name: '종합매매', tail: '0001' }), '종합매매 (끝자리 0001)');
  assert.equal(accountOptionText({ accountSeq: '1', name: '', tail: '' }), '계좌');
});

test('명칭은 100자까지다(다듬은 뒤 글자 수). 새 키와 고치기 모두 본다', () => {
  const message = '명칭은 100자까지 적을 수 있습니다.';
  assert.equal(nicknameError('가'.repeat(100)), '');
  assert.equal(nicknameError(`  ${'😀'.repeat(100)}  `), '');
  assert.equal(nicknameError('가'.repeat(101)), message);
  assert.deepEqual(validateKeyForm({ ...EMPTY_KEY_FORM, nickname: '가'.repeat(101) }, true), { nickname: message });
  assert.equal(validateKeyForm({ nickname: '가'.repeat(101), appKey: 'made-up', appSecret: 'made-up' }, false).nickname, message);
});

test('서버의 칸별 오류는 화면에 있는 칸 아래로, 그 밖은 한 줄로', () => {
  const shown = ['nickname', 'appKey', 'appSecret'];
  assert.deepEqual(keyFailure({ nickname: '긴 명칭' }, '요청 값이 올바르지 않습니다.', shown), { fields: { nickname: '긴 명칭' }, message: '' });
  assert.deepEqual(keyFailure({ accountNo: '긴 값' }, '요청 값이 올바르지 않습니다.', shown), { fields: {}, message: '요청 값이 올바르지 않습니다.' });
  assert.deepEqual(keyFailure({}, '저장하지 못했습니다.', shown), { fields: {}, message: '저장하지 못했습니다.' });
  assert.deepEqual(keyFailure(undefined, '저장하지 못했습니다.', shown), { fields: {}, message: '저장하지 못했습니다.' });
});

test('키 확인 결과: 거절일 때만 키를 다시 보라고 하고, 나머지 실패는 키 탓으로 말하지 않는다', () => {
  assert.equal(keyCheckWarning({ ok: true, list: [] }), '');
  assert.equal(keyCheckWarning({ ok: false, rejected: true }), '키를 저장했지만 토스증권이 받아 주지 않았어요. App Key와 App Secret을 다시 확인해 주세요.');
  assert.equal(keyCheckWarning({ ok: false, rejected: false }), '키를 저장했어요. 지금은 토스증권에서 확인하지 못했으니 잠시 뒤 대시보드에서 확인해 주세요.');
});

test('확인이 끝난 뒤의 한 줄: 다시 본 것이면 그 결과를, 명칭을 바꿨으면 저장된 것도 알린다', () => {
  assert.equal(keyCheckNotice('created', true), '키를 등록했습니다.');
  assert.equal(keyCheckNotice('edited', true), '키를 고쳤습니다.');
  assert.equal(keyCheckNotice('recheck', true), '키를 확인했어요.');
  assert.equal(keyCheckNotice('recheck', true, true), '키를 확인했어요. 명칭도 저장했어요.');
  assert.equal(keyCheckNotice('created', false), '');
  assert.equal(keyCheckNotice('recheck', false), '이번에도 확인하지 못했어요.');
  assert.equal(keyCheckNotice('recheck', false, true), '명칭은 저장했어요. 키는 아직 확인하지 못했어요.');
});

test('App Key나 App Secret을 보낼 때만 다시 확인한다', () => {
  assert.equal(changesCredentials(keyBody({ ...EMPTY_KEY_FORM, nickname: '새 명칭' }, '2')), false);
  assert.equal(changesCredentials(keyBody({ ...EMPTY_KEY_FORM, appKey: 'made-up' }, '')), true);
  assert.equal(changesCredentials(keyBody({ ...EMPTY_KEY_FORM, appSecret: 'made-up' }, '')), true);
});

test('창을 닫고 포커스를 잃었으면 본문 제목, 없으면 본문에 둔다. 살아 있는 자리는 건드리지 않는다', () => {
  const spot = () => {
    const el = { focused: 0, attrs: {}, isConnected: true, focus(options) { el.focused += 1; el.options = options; }, setAttribute(k, v) { el.attrs[k] = v; } };
    return el;
  };
  const body = spot();
  const heading = spot();
  const withHeading = { ...spot(), querySelector: () => heading };
  focusContentIfLost(withHeading, { body, activeElement: body });
  assert.equal(heading.focused, 1);
  assert.equal(heading.attrs.tabindex, '-1');

  const main = spot();
  main.querySelector = () => null;
  focusContentIfLost(main, { body, activeElement: null });
  assert.equal(main.focused, 1);
  assert.deepEqual(main.options, { preventScroll: true });
  focusContentIfLost(main, { body, activeElement: { isConnected: false } });
  assert.equal(main.focused, 2);
  focusContentIfLost(main, { body, activeElement: spot() });
  assert.equal(main.focused, 2);
});

test('창을 닫은 뒤에 연 버튼이 사라져도 본문 제목으로 가고, 사용자가 옮긴 포커스는 건드리지 않는다', () => {
  const doc = { body: { isConnected: true }, activeElement: null };
  const spot = () => { const el = { isConnected: true, setAttribute() {}, focus() { doc.activeElement = el; } }; return el; };
  const remove = (el) => { el.isConnected = false; if (doc.activeElement === el) doc.activeElement = doc.body; };
  let heading = spot();
  const main = { ...spot(), querySelector: () => heading };

  /* 닫을 때는 버튼이 있다가, 키 목록이 늦게 와 안내 화면이 바뀌며 사라진다 */
  const opener = spot();
  opener.focus();
  const follow = followOpener(() => main, doc);
  assert.equal(follow(), false);
  assert.equal(doc.activeElement, opener);
  remove(opener);
  assert.equal(follow(), false);
  assert.equal(doc.activeElement, heading);
  /* 포커스를 받은 제목까지 바뀌면 새 제목으로 따라간다 */
  const old = heading;
  heading = spot();
  remove(old);
  follow();
  assert.equal(doc.activeElement, heading);

  /* 닫는 순간 이미 없으면 바로 옮긴다 */
  doc.activeElement = doc.body;
  followOpener(() => main, doc);
  assert.equal(doc.activeElement, heading);

  /* 버튼이 남아 있는데 사용자가 빈 곳을 누르거나 다른 곳으로 옮겼으면 끝낸다 */
  const kept = spot();
  kept.focus();
  const done = followOpener(() => main, doc);
  doc.activeElement = doc.body;
  assert.equal(done(), true);
  assert.equal(doc.activeElement, doc.body);
});
