/* 키 관리 창의 판단. 키·시크릿·계좌 값은 모두 지어낸 짧은 글자다 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  EMPTY_KEY_FORM, accountOptionText, isSupportedKey, keyBody, needsAccountChoice, nicknameOf, selectedAccountSeq, splitKeys, validateKeyForm,
} from './brokerKeyForm.js';
import { focusAfterRemoval, focusWhenShown } from '../common/focusAfter.js';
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
  const spot = () => { const el = { focused: 0, isConnected: true, focus() { el.focused += 1; } }; return el; };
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
