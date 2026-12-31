/*
 * 화면 모양의 약속(T-129): 다른 앱과 같은 글꼴, 모서리 두 단계, 있는 색 토큰만, 누를 곳 44px,
 * 넓은 화면의 두 단은 DOM 순서(읽는 순서와 탭 순서)를 바꾸지 않는다.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

/* Windows 체크아웃은 줄 끝이 CRLF일 수 있다 */
const read = (path) => readFileSync(new URL(path, import.meta.url), 'utf8').replaceAll('\r\n', '\n');
const css = read('./index.css').replace(/\/\*[\s\S]*?\*\//g, '');
const rules = [...css.matchAll(/([^{}]+)\{([^{}]*)\}/g)].map(([, selector, body]) => ({ selector: selector.trim(), body }));

test('본문 글꼴은 다른 앱과 같은 Pretendard, 블로그 미리보기 글꼴은 따로', () => {
  assert.match(css, /@import url\('[^']*pretendard[^']*'\)/);
  assert.match(rules.find((r) => r.selector === 'html, body').body, /font-family: 'Pretendard'/);
  assert.match(rules.find((r) => r.selector === '.blog-preview').body, /var\(--blog-font\)/);
});

test('글자 크기는 px로 박지 않고, html과 body에는 두지 않는다(브라우저의 큰 글자 설정이 모든 글에 먹는다)', () => {
  for (const { selector, body } of rules) {
    const size = body.match(/(?<![-\w])font(?:-size)?:\s*([^;]+)/g)?.join(' ') ?? '';
    assert.doesNotMatch(size, /\d(px|pt)\b/, selector);
    if (/(^|,\s*)(html|body|:root)$/.test(selector)) assert.equal(size, '', selector);
  }
});

test('큰 글자의 좁은 화면에서는 아래 바를 화면에 붙이지 않는다', () => {
  assert.match(rules.find((r) => r.selector === '.action-bar').body, /bottom: min\(0px, \(100vw - 16rem\) \* 999\);/);
});

test('모서리는 토큰만 쓰고, 999px는 상태와 숫자 표시에만 쓴다', () => {
  const round = [];
  for (const { selector, body } of rules) {
    const radius = body.match(/border-radius:\s*([^;]+)/)?.[1].trim();
    if (!radius) continue;
    if (radius === '999px') round.push(selector);
    else assert.ok(['var(--radius-sm)', 'var(--radius-md)', 'var(--radius-chip)', '50%'].includes(radius), `${selector}: ${radius}`);
    if (radius === 'var(--radius-md)') assert.equal(selector, '.card');
    if (radius === 'var(--radius-chip)') assert.equal(selector, '.review-meta .chip');
  }
  assert.deepEqual(round.sort(), ['.chip', '.cover-badge', '.photo-badge, .photo-state']);
});

test('쓰는 색 토큰은 공통 토큰 파일에 있다', () => {
  const tokens = read('../../myworld-ui-common/src/themeTokens.css');
  for (const name of new Set(css.match(/--mw-color-[a-z-]+/g))) assert.ok(tokens.includes(`${name}:`), name);
});

test('작은 단추와 출처 링크도 누를 곳이 44px이다', () => {
  assert.match(css, /--tap: 44px;/);
  assert.match(rules.find((r) => r.selector === '.btn').body, /min-height: var\(--tap\)/);
  assert.doesNotMatch(rules.find((r) => r.selector === '.btn-small').body, /height/);
  assert.match(rules.find((r) => r.selector === '.web-source').body, /min-height: var\(--tap\)/);
});

test('초안은 있으면 맨 위, 없으면 끝이고 두 단 배치에서도 입력과 사진의 순서가 그대로다', () => {
  assert.doesNotMatch(css, /(^|[\s;{])order:/);
  const jsx = read('./components/ReviewPage.jsx');
  const inOrder = (text, parts) => {
    const at = parts.map((part) => text.indexOf(part));
    assert.ok(at.every((n) => n >= 0), parts.join(', '));
    assert.deepEqual(at, [...at].sort((a, b) => a - b));
  };
  const [head, body] = jsx.split('{vlog ? (\n');
  const [vlog, review] = body.split(') : (\n');
  inOrder(head, ['photoCard = (\n    <PhotoManager', 'draftCard = !isNew && (\n    <DraftSection', '<NavSlot />', '{draftsFirst && draftCard}']);
  inOrder(vlog, ['<TopicCard', '<PlaceList', '{photoCard}', '{pointsCard}', '{conceptCard}', '{menusEditor}', '{extraCard}', '<SponsorField', '</form>', '{!draftsFirst && draftCard}']);
  inOrder(review, ['<StoreCard', '{menusEditor}', '{pointsCard}', '{conceptCard}', '{extraCard}', '</form>', 'review-side', '{photoCard}', '{!draftsFirst && draftCard}', 'className="action-bar"']);
});

test('글자를 키워 자리가 모자란 고르기 묶음은 다음 줄로 넘긴다', () => {
  assert.match(rules.find((r) => r.selector.endsWith('.app-main .mw-segmented')).body, /flex-wrap: wrap/);
});

test('안내 글은 낱말 단위로 줄을 바꾼다', () => {
  const keep = rules.filter((r) => /word-break: keep-all/.test(r.body)).flatMap((r) => r.selector.split(/,\s*/));
  for (const name of ['.field-hint', '.place-notice', '.keep-words']) assert.ok(keep.includes(name), name);
  assert.match(read('./components/PlacePicker.jsx'), /keep-words" id=\{`\$\{idBase\}-place-hint`\}/);
  assert.match(read('./components/AdminSponsorTemplates.jsx'), /keep-words">리뷰 사이트마다/);
});
