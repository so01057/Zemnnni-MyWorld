import { test } from 'node:test';
import assert from 'node:assert/strict';
import { avatarClassOf, avatarInitialOf, hasProviderLogo } from './provider.js';

test('GOOGLE은 구글 바탕 아바타와 로고', () => {
  assert.equal(avatarClassOf('GOOGLE'), 'auth-avatar auth-avatar--google');
  assert.equal(hasProviderLogo('GOOGLE'), true);
});

test('KAKAO는 카카오 노랑 아바타와 로고', () => {
  assert.equal(avatarClassOf('KAKAO'), 'auth-avatar auth-avatar--kakao');
  assert.equal(hasProviderLogo('KAKAO'), true);
});

test('모르는 제공자는 기본 파랑 아바타에 첫 글자', () => {
  assert.equal(avatarClassOf('NAVER'), 'auth-avatar');
  assert.equal(hasProviderLogo('NAVER'), false);
  assert.equal(avatarInitialOf('naver'), 'N');
});

test('제공자 값이 없으면 기본 아바타에 물음표', () => {
  assert.equal(avatarClassOf(undefined), 'auth-avatar');
  assert.equal(avatarClassOf(null), 'auth-avatar');
  assert.equal(hasProviderLogo(undefined), false);
  assert.equal(avatarInitialOf(undefined), '?');
  assert.equal(avatarInitialOf('  '), '?');
});

test('Object 기본 속성 이름은 제공자로 보지 않는다', () => {
  assert.equal(avatarClassOf('toString'), 'auth-avatar');
  assert.equal(hasProviderLogo('toString'), false);
});
