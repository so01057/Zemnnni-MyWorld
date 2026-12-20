import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  BANNER_MAX_BYTES, bannerFileError, bannerMarker, bannerView, canMove, emptySponsorForm, findSponsor, overSizeText, reorderPatches, sizeText, sponsorBody, sponsorErrors,
  sponsorForm, sponsorPatch, sponsorTextHint, validLink,
} from './sponsors.js';

const sponsor = { sponsorId: 's1', name: '지어낸 체험단', linkUrl: 'https://example.test/s', sponsorText: null, sortOrder: 1, activeYn: 'Y' };

test('링크는 서버 ValidLink처럼 http·https 한 줄, 공백·따옴표·꺾쇠 없음, 500자까지', () => {
  assert.equal(validLink('https://example.test/a?b=1'), true);
  assert.equal(validLink('http://example.test'), true);
  assert.equal(validLink('javascript:alert(1)'), false);
  assert.equal(validLink('https://example.test/a b'), false);
  assert.equal(validLink('https://example.test/"x"'), false);
  assert.equal(validLink('https://example.test/<x>'), false);
  assert.equal(validLink('https://example.test/\nx'), false);
  assert.equal(validLink(`https://example.test/${'a'.repeat(480)}`), false);
  assert.equal(validLink('example.test'), false);
});

test('폼 검사: 이름은 필수 50자, 링크는 선택, 문구는 한 줄 300자', () => {
  assert.deepEqual(sponsorErrors({ ...emptySponsorForm(), name: ' 지어낸   체험단 ' }), {});
  assert.ok(sponsorErrors(emptySponsorForm()).name);
  assert.ok(sponsorErrors({ ...emptySponsorForm(), name: 'a'.repeat(51) }).name);
  assert.ok(sponsorErrors({ ...emptySponsorForm(), name: 'a', linkUrl: 'ftp://x' }).linkUrl);
  assert.ok(sponsorErrors({ ...emptySponsorForm(), name: 'a', sponsorText: '줄\n바꿈' }).sponsorText);
  assert.ok(sponsorErrors({ ...emptySponsorForm(), name: 'a', sponsorText: '가'.repeat(301) }).sponsorText);
  assert.deepEqual(sponsorErrors({ ...emptySponsorForm(), name: 'a', sponsorText: '가'.repeat(300) }), {});
});

test('만들기 본문은 이름 공백을 하나로, 고치기는 바뀐 칸만(빈 링크는 빈 글자로 지움)', () => {
  assert.deepEqual(sponsorBody({ name: ' 지어낸   체험단 ', linkUrl: ' https://example.test ', sponsorText: '', activeYn: 'Y' }),
    { name: '지어낸 체험단', linkUrl: 'https://example.test', sponsorText: '', activeYn: 'Y' });
  const form = sponsorForm(sponsor);
  assert.equal(sponsorPatch(sponsor, form), null);
  assert.equal(sponsorPatch(sponsor, { ...form, name: ' 지어낸  체험단' }), null);
  assert.deepEqual(sponsorPatch(sponsor, { ...form, linkUrl: '' }), { linkUrl: '' });
  assert.deepEqual(sponsorPatch(sponsor, { ...form, activeYn: 'N', sponsorText: '지어낸 문구' }), { sponsorText: '지어낸 문구', activeYn: 'N' });
});

test('순서 바꾸기는 위에서부터 다시 매겨 바뀐 협찬처만', () => {
  const list = [{ sponsorId: 'a', sortOrder: 1 }, { sponsorId: 'b', sortOrder: 2 }, { sponsorId: 'c', sortOrder: 3 }];
  assert.deepEqual(reorderPatches(list, 1, -1), [{ sponsorId: 'b', sortOrder: 1 }, { sponsorId: 'a', sortOrder: 2 }]);
  assert.deepEqual(reorderPatches(list, 1, 1), [{ sponsorId: 'c', sortOrder: 2 }, { sponsorId: 'b', sortOrder: 3 }]);
  assert.equal(reorderPatches(list, 0, -1), null);
  assert.equal(reorderPatches(list, 2, 1), null);
  /* 순서가 같은 값이거나 비어 있어도 화면 순서대로 다시 매긴다 */
  assert.deepEqual(reorderPatches([{ sponsorId: 'a', sortOrder: 0 }, { sponsorId: 'b', sortOrder: 0 }], 0, 1), [{ sponsorId: 'b', sortOrder: 1 }, { sponsorId: 'a', sortOrder: 2 }]);
});

test('켜진 협찬처와 꺼진 협찬처는 서로 넘나들며 옮기지 않는다', () => {
  const list = [
    { sponsorId: 'a', sortOrder: 1, activeYn: 'Y' }, { sponsorId: 'b', sortOrder: 2, activeYn: 'Y' },
    { sponsorId: 'c', sortOrder: 3, activeYn: 'N' }, { sponsorId: 'd', sortOrder: 4, activeYn: 'N' },
  ];
  assert.equal(canMove(list, 1, 1), false);
  assert.equal(canMove(list, 2, -1), false);
  assert.equal(reorderPatches(list, 2, -1), null);
  assert.equal(canMove(list, 0, 1), true);
  assert.deepEqual(reorderPatches(list, 3, -1), [{ sponsorId: 'd', sortOrder: 3 }, { sponsorId: 'c', sortOrder: 4 }]);
  assert.equal(canMove(list, 0, -1), false);
  assert.equal(canMove(null, 0, 1), false);
});

test('배너 파일은 보내기 전에 형식(아는 type만)과 2MB를 본다', () => {
  assert.equal(bannerFileError({ type: 'image/png', size: 1000 }), null);
  assert.equal(bannerFileError({ type: '', size: 1000 }), null);
  assert.match(bannerFileError({ type: 'image/heic', size: 1000 }), /JPEG·PNG·GIF·WebP/);
  assert.match(bannerFileError({ type: 'image/png', size: BANNER_MAX_BYTES + 1 }), /2MB까지/);
  assert.equal(bannerFileError({ type: 'image/png', size: BANNER_MAX_BYTES }), null);
  assert.ok(bannerFileError({ type: 'image/png', size: 0 }));
  assert.ok(bannerFileError(null));
  assert.equal(sizeText(1500), '1KB');
  assert.equal(sizeText(2.5 * 1024 * 1024), '2.5MB');
});

test('한도를 넘은 배너 크기는 반올림으로 한도 이하 숫자가 되지 않는다(서버 MaxBannerBytes = 2 << 20과 같은 기준)', () => {
  assert.equal(BANNER_MAX_BYTES, 2 << 20);
  /* 한도 정확히: 받는다 */
  assert.equal(bannerFileError({ type: 'image/png', size: BANNER_MAX_BYTES }), null);
  /* 한도+1바이트: "2.0MB"가 아니라 "2.01MB" */
  assert.equal(overSizeText(BANNER_MAX_BYTES + 1, BANNER_MAX_BYTES), '2.01MB');
  assert.equal(bannerFileError({ type: 'image/png', size: BANNER_MAX_BYTES + 1 }), '배너는 2MB까지예요. 고른 파일은 2.01MB예요.');
  /* 한도 근처(2.04MB): 소수 한 자리면 "2.0MB"라 둘째 자리에서 올린다 */
  assert.equal(overSizeText(Math.round(2.04 * 1024 * 1024), BANNER_MAX_BYTES), '2.04MB');
  /* 한참 큼: 소수 한 자리 그대로 */
  assert.equal(overSizeText(2.5 * 1024 * 1024, BANNER_MAX_BYTES), '2.5MB');
  assert.equal(overSizeText(12 * 1024 * 1024 + 7, BANNER_MAX_BYTES), '12.0MB');
  /* 한도 이하는 sizeText 그대로, KB 한도도 올림으로 넘긴다 */
  assert.equal(overSizeText(BANNER_MAX_BYTES, BANNER_MAX_BYTES), '2.0MB');
  assert.equal(overSizeText(500 * 1024 + 1, 500 * 1024), '501KB');
  for (const size of [BANNER_MAX_BYTES + 1, BANNER_MAX_BYTES + 5000, BANNER_MAX_BYTES + 52000, 3 * 1024 * 1024 - 1]) {
    const text = overSizeText(size, BANNER_MAX_BYTES);
    assert.ok(Number.parseFloat(text) > 2, `${size} → ${text}`);
  }
});

test('리뷰 입력: 고른 협찬처 문구를 자리표시로, 없으면 기본 문구 안내', () => {
  const list = [sponsor, { ...sponsor, sponsorId: 's2', name: '지어낸 맛집단', sponsorText: '지어낸 협찬 문구' }];
  assert.equal(findSponsor(list, 's2').name, '지어낸 맛집단');
  assert.equal(findSponsor(list, 'zz'), null);
  assert.equal(findSponsor(null, 's1'), null);
  assert.equal(sponsorTextHint(list[1]).placeholder, '지어낸 협찬 문구');
  assert.equal(sponsorTextHint(list[0]).placeholder, '');
  assert.match(sponsorTextHint(list[0]).hint, /기본 문구/);
  assert.match(sponsorTextHint(null).hint, /기본 문구/);
});

test('초안 배너 블록: 링크는 http·https만, 복사 자리 한 줄', () => {
  const block = { type: 'sponsorBanner', sponsorId: 's1', name: '지어낸 체험단', linkUrl: 'https://example.test/s', bannerFile: '00_협찬배너.png' };
  assert.deepEqual(bannerView(block), { name: '지어낸 체험단', href: 'https://example.test/s', file: '00_협찬배너.png' });
  assert.equal(bannerView({ ...block, linkUrl: 'javascript:alert(1)' }).href, null);
  assert.equal(bannerView({ ...block, linkUrl: undefined }).href, null);
  assert.equal(bannerMarker(block), '[협찬 배너 · 00_협찬배너.png]');
});

test('협찬 코드(T-40bb): 요약·자리 표시·한도', async () => {
  const { SPONSOR_CODE_LIMIT, hasSponsorCode, sponsorCodeError, sponsorCodeLabel, sponsorCodeSummary, sponsorCodeSummaryText } = await import('./sponsors.js');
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
