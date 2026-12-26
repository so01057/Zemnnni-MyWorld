/*
 * 새 아이디 규칙과 가입 화면의 연결(T-95b). 값은 모두 지어낸 것이다.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { MSG } from './authFlow.js';
import { carriedLoginId, loginIdProblem, lowerAscii, lowerInput } from './loginId.js';

const app = readFileSync(new URL('./App.jsx', import.meta.url), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
const between = (from, to) => app.slice(app.indexOf(from), app.indexOf(to, app.indexOf(from)));

test('새 아이디는 영문 소문자, 숫자, _ . - 로 4~30자다', () => {
  for (const ok of ['abcd', 'a'.repeat(30), 'made_up.id-1', '0000', '._-.']) assert.equal(loginIdProblem(ok), '', ok);
  assert.equal(loginIdProblem('abc'), MSG.loginIdTooShort);
  assert.equal(loginIdProblem('a'.repeat(31)), MSG.loginIdTooLong);
  for (const bad of ['', 'Abcd', '지어낸아이디', 'made up', 'abcd@', 'abcd\n', 'abｃd']) assert.equal(loginIdProblem(bad), MSG.loginIdCharacters, JSON.stringify(bad));
});

test('대문자는 영문만 소문자로 바꾸고 길이는 그대로다', () => {
  assert.equal(lowerAscii('MadeUp_ID.9'), 'madeup_id.9');
  const others = `한글${String.fromCharCode(0x212a, 0x0130, 0xff21)}`;
  assert.equal(lowerAscii(others), others);
});

const inputWith = (value, caret) => {
  const input = { value, selectionStart: caret, selectionEnd: caret, moved: null };
  input.setSelectionRange = (start, end) => { input.moved = [start, end]; };
  return input;
};

test('입력 칸: 대문자를 그 자리에서 바꾸고 커서 자리를 지킨다', () => {
  const input = inputWith('abXcd', 3);
  assert.equal(lowerInput(input), 'abxcd');
  assert.equal(input.value, 'abxcd');
  assert.deepEqual(input.moved, [3, 3]);
});

test('입력 칸: 조합 중이거나 바꿀 것이 없으면 건드리지 않는다', () => {
  for (const [input, composing] of [[inputWith('Abㅎ', 3), true], [inputWith('abcd', 2), false]]) {
    const before = input.value;
    assert.equal(lowerInput(input, composing), before);
    assert.equal(input.value, before);
    assert.equal(input.moved, null);
  }
});

test('로그인 화면으로 돌아갈 때: 가입 칸을 고치지 않았으면 적었던 예전 아이디 그대로다', () => {
  assert.equal(carriedLoginId('OldUser', 'olduser'), 'OldUser');
  assert.equal(carriedLoginId('OldUser', 'newuser'), 'newuser');
  assert.equal(carriedLoginId('', ''), '');
});

test('화면: 가입은 규칙을 본 뒤에 보내고, 로그인은 검사하지도 바꾸지도 않는다', () => {
  const register = between('const handleRegister = ', '\n  };');
  assert.ok(register.indexOf('loginIdProblem(loginId)') >= 0);
  assert.ok(register.indexOf('loginIdProblem(loginId)') < register.indexOf('signUpThenLogin('));
  const loginFields = between("{view === 'login' && (", '{errorMsg}');
  assert.match(loginFields, /value=\{inputLoginId\} onChange=\{e => setInputLoginId\(e\.target\.value\)\}/);
  for (const loginPart of [between('const handleLogin = ', '\n  };'), loginFields]) {
    assert.doesNotMatch(loginPart, /loginIdProblem|lowerAscii|lowerInput|auth-login-id-hint/);
  }
});

test('화면: 가입의 아이디 칸은 안내 줄을, 오류가 있으면 오류 줄까지 가리킨다', () => {
  const form = between("{view === 'register' && (", "{view === 'oauth-confirm'");
  assert.match(form, /id="auth-login-id-hint"[^>]*>\{LOGIN_ID_HINT\}/);
  assert.match(form, /aria-describedby=\{loginIdLine\.line\.message \? 'auth-login-id-hint auth-login-id-error' : 'auth-login-id-hint'\}/);
  assert.match(form, /onCompositionEnd=/);
});
