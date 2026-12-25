/* 키 관리 창의 판단. 키·시크릿·계좌 값은 모두 지어낸 짧은 글자다 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  EMPTY_KEY_FORM, accountOptionText, isSupportedKey, keyBody, needsAccountChoice, selectedAccountSeq, splitKeys, validateKeyForm,
} from './brokerKeyForm.js';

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
