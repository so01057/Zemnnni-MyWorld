import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  COPIED_TEXT, copiedText, decodeEntities, draftClipboard, escapeHtml, htmlToPlain, photoMarker, photoNumbers, placeMarker, tagsClipboard, zipName,
} from './copyDraft.js';

/* 지어낸 사진 세 장(사진 순서 01·02·03). 초안은 03을 먼저, 02는 쓰지 않는다 */
const photos = [
  { fileName: '01_외관.jpg' },
  { fileName: '02_메뉴판.png' },
  { fileName: '03_지어낸_국수.jpg' },
];
const draft = {
  title: '지어낸 <제목>',
  blocks: [
    { type: 'text', html: '<p style="text-align:center"><b>업체로부터 무료 식사를 제공받아 작성한 후기입니다.</b></p>' },
    { type: 'image', file: '03_지어낸_국수.jpg' },
    { type: 'text', html: '<p>지어낸 문단 &amp; <span style="color:#e8590c" onclick="x()">색 글자</span><br>둘째 줄<script>alert(1)</script></p>' },
    { type: 'heading', text: '지어낸 <b>소제목</b>' },
    { type: 'image', file: '01_외관.jpg' },
    { type: 'quote', text: '지어낸 "인용"' },
    { type: 'divider' },
    { type: 'image', file: '03_지어낸_국수.jpg' },
    { type: 'image', file: '09_없는.png' },
    { type: 'place', name: '가상 국수집', address: '지어낸시 지어낸로 1', roadAddress: '', link: 'https://example.com/p' },
  ],
};

test('zip 이름은 내보내기 이름의 앞 번호만 바꾼다', () => {
  assert.equal(zipName('03_지어낸_국수.jpg', 1), '01_지어낸_국수.jpg');
  assert.equal(zipName('01_외관.jpg', 12), '12_외관.jpg');
});

test('사진 번호는 zip 순서: 초안에 처음 나온 순서, 안 쓴 사진은 뒤에 사진 순서로', () => {
  const numbers = photoNumbers(draft.blocks, photos);
  assert.deepEqual(numbers.get('03_지어낸_국수.jpg'), { n: 1, name: '01_지어낸_국수.jpg' });
  assert.deepEqual(numbers.get('01_외관.jpg'), { n: 2, name: '02_외관.jpg' });
  assert.deepEqual(numbers.get('02_메뉴판.png'), { n: 3, name: '03_메뉴판.png' });
  assert.equal(numbers.has('09_없는.png'), false);
  /* 초안이 없으면 사진 순서 그대로 */
  assert.equal(photoNumbers([], photos).get('02_메뉴판.png').n, 2);
  /* imageGroup·imageStrip도 사진 블록이다(서버 imageTypes) */
  assert.equal(photoNumbers([{ type: 'imageStrip', file: '02_메뉴판.png' }], photos).get('02_메뉴판.png').n, 1);
});

test('사진 번호: 묶음의 files도 블록 순서대로 센다(서버 zip과 같음), 같은 사진은 처음 번호', () => {
  const blocks = [
    { type: 'imageGroup', files: ['02_메뉴판.png', '01_외관.jpg'] },
    { type: 'image', file: '03_지어낸_국수.jpg' },
    { type: 'imageStrip', files: ['02_메뉴판.png'] },
  ];
  const numbers = photoNumbers(blocks, photos);
  assert.equal(numbers.get('02_메뉴판.png').n, 1);
  assert.equal(numbers.get('01_외관.jpg').n, 2);
  assert.equal(numbers.get('03_지어낸_국수.jpg').n, 3);
});

test('사진 자리 표시와 지도 자리 표시', () => {
  const numbers = photoNumbers(draft.blocks, photos);
  assert.equal(photoMarker('01_외관.jpg', numbers), '[사진 2 · 02_외관.jpg]');
  assert.equal(photoMarker('09_없는.png', numbers), '[사진 없음 · 09_없는.png]');
  assert.equal(placeMarker({ name: '가상 국수집', roadAddress: '지어낸로 1', address: '지어낸동 1' }), '[지도: 가상 국수집 · 지어낸로 1]');
  assert.equal(placeMarker({ name: '가상 국수집' }), '[지도: 가상 국수집]');
  assert.equal(placeMarker({ name: '' }), null);
});

test('HTML: 협찬 문구 맨 위, 서식은 허용 목록만, 사진은 이미지 없이 한 줄', () => {
  const { html, photoCount } = draftClipboard(draft, photos);
  const lines = html.split('\n');
  assert.equal(lines[0], '<p style="text-align:center"><b>업체로부터 무료 식사를 제공받아 작성한 후기입니다.</b></p>');
  assert.equal(lines[1], '<p>[사진 1 · 01_지어낸_국수.jpg]</p>');
  assert.equal(lines[2], '<p>지어낸 문단 &amp; <span style="color:#e8590c">색 글자</span><br>둘째 줄</p>');
  assert.equal(lines[3], '<h3>지어낸 &lt;b&gt;소제목&lt;/b&gt;</h3>');
  assert.equal(lines[4], '<p>[사진 2 · 02_외관.jpg]</p>');
  assert.equal(lines[5], '<blockquote><p>지어낸 &quot;인용&quot;</p></blockquote>');
  assert.equal(lines[6], '<hr>');
  assert.equal(lines[7], '<p>[사진 1 · 01_지어낸_국수.jpg]</p>');
  assert.equal(lines[8], '<p>[사진 없음 · 09_없는.png]</p>');
  assert.equal(lines[9], '<p>[지도: 가상 국수집 · 지어낸시 지어낸로 1]</p>');
  assert.equal(photoCount, 4);
  assert.ok(!/<img|<script|onclick|alert/i.test(html));
  /* 제목은 본문에 넣지 않는다("제목 복사"가 따로) */
  assert.ok(!html.includes('지어낸 &lt;제목'));
});

test('글의 태그·따옴표는 태그로 살아나지 않는다', () => {
  const { html } = draftClipboard({ blocks: [
    { type: 'heading', text: '<img src=x onerror=alert(1)>' },
    { type: 'quote', text: '</blockquote><script>alert(1)</script>' },
    { type: 'place', name: '<b>가게</b>', address: '"주소"' },
  ] }, []);
  assert.ok(!/<img|<script|<b>/.test(html));
  assert.ok(html.includes('&lt;img src=x onerror=alert(1)&gt;'));
  assert.ok(html.includes('[지도: &lt;b&gt;가게&lt;/b&gt; · &quot;주소&quot;]'));
});

test('plain: 문단 사이 빈 줄, <br>은 줄바꿈, 문자 참조는 글자로', () => {
  const { plain } = draftClipboard(draft, photos);
  const parts = plain.split('\n\n');
  assert.equal(parts[0], '업체로부터 무료 식사를 제공받아 작성한 후기입니다.');
  assert.equal(parts[1], '[사진 1 · 01_지어낸_국수.jpg]');
  assert.equal(parts[2], '지어낸 문단 & 색 글자\n둘째 줄');
  assert.equal(parts[3], '지어낸 <b>소제목</b>');
  assert.equal(parts[5], '“지어낸 "인용"”');
  assert.equal(parts.at(-1), '[지도: 가상 국수집 · 지어낸시 지어낸로 1]');
});

test('빈 글 블록·모르는 블록은 빼고, 블록이 없으면 빈 글', () => {
  assert.deepEqual(draftClipboard({ blocks: [{ type: 'text', html: '<p> </p>' }, { type: 'sticker' }, { type: 'heading', text: ' ' }] }, []), { html: '', plain: '', photoCount: 0, hasCode: false });
  assert.deepEqual(draftClipboard(null, null), { html: '', plain: '', photoCount: 0, hasCode: false });
  /* p로 감싸지 않은 글도 문단이 된다 */
  assert.equal(draftClipboard({ blocks: [{ type: 'text', html: '맨 글' }] }, []).html, '<p>맨 글</p>');
});

test('이스케이프·문자 참조·문단 글', () => {
  assert.equal(escapeHtml(`<a href="x">'&'</a>`), '&lt;a href=&quot;x&quot;&gt;&#39;&amp;&#39;&lt;/a&gt;');
  assert.equal(decodeEntities('&lt;&#65;&#x42;&nbsp;&unknown;'), '<AB &unknown;');
  assert.equal(htmlToPlain('<p>하나</p><p>둘<br>셋</p>'), '하나\n둘\n셋');
  assert.ok(COPIED_TEXT.includes('[사진 n]'));
});

test('예전 협찬처 배너(코드 없는 sponsorBanner)는 복사 글에 넣지 않는다(T-40bo)', () => {
  const banner = { type: 'sponsorBanner', sponsorId: 's1', name: '지어낸 <체험단>', linkUrl: 'https://example.test/s', bannerFile: '00_협찬배너.png' };
  const out = draftClipboard({ blocks: [banner, draft.blocks[0]] }, photos);
  assert.equal(out.html, draftClipboard({ blocks: [draft.blocks[0]] }, photos).html);
  assert.equal(out.plain.includes('협찬 배너'), false);
  assert.equal(out.html.includes('example.test'), false);
  assert.equal(out.hasCode, false);
  assert.equal('hasBanner' in out, false);
  assert.equal(copiedText(false), COPIED_TEXT);
});

/* 지어낸 협찬 코드(T-40bb). 주소는 모두 .test 도메인이다 */
const FAKE_CODE = '<a href="https://sponsor.example.test/c/fake" target="_blank" rel="noopener noreferrer"><img src="https://sponsor.example.test/traffic.php?code=FAKE1" alt="지어낸 협찬" width="300"></a>';

test('협찬 코드가 있으면 HTML 맨 위에 거른 코드를 그대로, 일반 글에는 자리 한 줄', () => {
  const block = { type: 'sponsorBanner', name: '지어낸 체험단', code: FAKE_CODE, codeSummary: { linkHost: 'sponsor.example.test', links: 1, images: 1 } };
  const out = draftClipboard({ blocks: [block, draft.blocks[0], draft.blocks[1]] }, photos);
  const lines = out.html.split('\n');
  assert.equal(lines[0], FAKE_CODE);
  assert.equal(lines[1], '<p style="text-align:center"><b>업체로부터 무료 식사를 제공받아 작성한 후기입니다.</b></p>');
  assert.equal(out.plain.split('\n\n')[0], '[협찬 코드: HTML 복사로 들어가요]');
  assert.equal(out.plain.includes('sponsor.example.test'), false);
  assert.equal(out.hasCode, true);
  assert.equal(draftClipboard(draft, photos).hasCode, false);
  /* 빈 코드면 코드 블록이 아니다 */
  assert.equal(draftClipboard({ blocks: [{ ...block, code: ' ', bannerFile: '00_협찬배너.png' }] }, photos).hasCode, false);
  assert.match(copiedText(true), /협찬 코드도 HTML로/);
  assert.equal(copiedText(), COPIED_TEXT);
});

test('콜라주·슬라이드는 안내 줄 뒤에 files 순서대로 사진 자리를 넣는다(T-40bz)', () => {
  const draft = { blocks: [
    { type: 'imageGroup', files: ['03_지어낸_국수.jpg', '01_외관.jpg', '02_메뉴판.png'] },
    { type: 'imageStrip', files: ['01_외관.jpg', '', '02_메뉴판.png'] },
  ] };
  const out = draftClipboard(draft, photos);
  /* 번호는 사진 zip과 같다: 서버 zip처럼 묶음의 files도 블록 순서대로 센다 */
  assert.equal(out.plain, [
    '[여기 사진 3장은 콜라주로 묶어 주세요]\n[사진 1 · 01_지어낸_국수.jpg]\n[사진 2 · 02_외관.jpg]\n[사진 3 · 03_메뉴판.png]',
    '[여기 사진 2장은 슬라이드로 묶어 주세요]\n[사진 2 · 02_외관.jpg]\n[사진 3 · 03_메뉴판.png]',
  ].join('\n\n'));
  assert.match(out.html, /<p>\[여기 사진 3장은 콜라주로 묶어 주세요\]<\/p>/);
  assert.match(out.html, /<p>\[여기 사진 2장은 슬라이드로 묶어 주세요\]<\/p>/);
  assert.equal(out.photoCount, 5);
  assert.equal(draftClipboard({ blocks: [{ type: 'imageGroup', files: [] }] }, photos).plain, '');
});

test('태그가 있으면 글 끝에 가운데 정렬 해시태그 한 줄, 없으면 붙이지 않는다(T-40db)', () => {
  const tagged = { blocks: [{ type: 'text', html: '<p>지어낸 글</p>' }], tags: ['지어낸국수', '가상구맛집'] };
  const out = draftClipboard(tagged, []);
  assert.equal(out.html, '<p>지어낸 글</p>\n<p style="text-align:center">#지어낸국수 #가상구맛집</p>');
  assert.equal(out.plain, '지어낸 글\n\n#지어낸국수 #가상구맛집');
  assert.deepEqual(tagsClipboard(tagged), { html: '<p style="text-align:center">#지어낸국수 #가상구맛집</p>', plain: '#지어낸국수 #가상구맛집' });
  /* 옛 초안(태그 없음)은 그대로 */
  assert.equal(draftClipboard({ blocks: tagged.blocks }, []).html, '<p>지어낸 글</p>');
  assert.equal(tagsClipboard({ tags: [] }), null);
});

test('vlog: 장소가 여러 개면 글 복사에 저마다의 자리로 들어간다', () => {
  const vlog = {
    title: '지어낸 산책',
    blocks: [
      { type: 'text', html: '<p>첫 곳 이야기</p>' },
      { type: 'place', name: '가상 책방', address: '지어낸로 1', link: '' },
      { type: 'text', html: '<p>둘째 곳 이야기</p>' },
      { type: 'place', name: '가상 카페', address: '지어낸로 2', link: '' },
    ],
  };
  const { html, plain } = draftClipboard(vlog, photos);
  for (const out of [html, plain]) {
    const at = ['첫 곳 이야기', '가상 책방', '둘째 곳 이야기', '가상 카페'].map((part) => out.indexOf(part));
    assert.ok(at.every((n) => n >= 0), out);
    assert.deepEqual(at, [...at].sort((a, b) => a - b));
  }
});
