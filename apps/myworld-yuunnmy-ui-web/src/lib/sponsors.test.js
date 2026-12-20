import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  SPONSOR_CODE_HINT, SPONSOR_CODE_LABEL, SPONSOR_CODE_LIMIT, hasSponsorCode, sponsorCodeError, sponsorCodeLabel, sponsorCodeSummary, sponsorCodeSummaryText,
} from './sponsors.js';

test('협찬 코드(T-40bb): 요약·자리 표시·한도', () => {
  const code = '<a href="https://Sponsor.example.test/c/fake" target="_blank"><img src="https://img.example.test/t.php?code=FAKE1"></a><img src="https://img.example.test/2.gif">';
  assert.deepEqual(sponsorCodeSummary(code), { linkHost: 'sponsor.example.test', links: 1, images: 2 });
  assert.equal(sponsorCodeSummaryText(code), '코드 있음(링크 sponsor.example.test, 이미지 2개)');
  assert.deepEqual(sponsorCodeSummary('<img src="https://img.example.test/t.gif">'), { linkHost: 'img.example.test', links: 0, images: 1 });
  assert.equal(sponsorCodeSummaryText('<p>글만</p>'), '코드 있음(이미지 0개)');
  const block = { type: 'sponsorBanner', code, codeSummary: { linkHost: 'sponsor.example.test', links: 1, images: 2 } };
  assert.equal(hasSponsorCode(block), true);
  assert.equal(hasSponsorCode({ type: 'sponsorBanner', bannerFile: '00_협찬배너.png' }), false);
  assert.equal(hasSponsorCode({ type: 'text', code }), false);
  assert.equal(sponsorCodeLabel(block), '협찬 코드 · sponsor.example.test · 글 복사·오토 포스팅 때 그대로 들어가요');
  assert.equal(sponsorCodeLabel({ type: 'sponsorBanner', code }), '협찬 코드 · sponsor.example.test · 글 복사·오토 포스팅 때 그대로 들어가요');
  assert.equal(sponsorCodeError('가'.repeat(SPONSOR_CODE_LIMIT)), null);
  assert.match(sponsorCodeError('가'.repeat(SPONSOR_CODE_LIMIT + 1)), /8000자/);
});

test('협찬 코드 칸 이름과 안내(T-40bo)', () => {
  assert.equal(SPONSOR_CODE_LABEL, '협찬 코드(있으면 붙여 넣기)');
  assert.match(SPONSOR_CODE_HINT, /'HTML코드로 삽입' 코드를 그대로 붙여 넣어 주세요/);
  assert.match(SPONSOR_CODE_HINT, /확정 전에 넣어 주세요/);
});
