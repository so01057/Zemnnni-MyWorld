/*
 * 직접 입력 화면이 그리는 모양. 실제 컴포넌트를 esbuild로 묶어 서버 렌더로 그려 본다.
 * 묶음 이름·메모·종목 이름은 사용자가 적은 글자 그대로 저장되어 온다. 스크립트 꼴 글자를 넣어도
 * 태그가 되지 않고 글자로만 보이는지, 그리고 이 앱 어디에도 HTML을 그대로 꽂는 길이 없는지 본다.
 * 값은 모두 지어낸 것이다.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, dirname } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { build } from 'esbuild';

const here = dirname(fileURLToPath(import.meta.url));
const src = join(here, '..');

let loaded;
const loadComponents = () => (loaded ??= bundle());

async function bundle() {
  const out = await build({
    stdin: {
      contents: `
        import { createElement } from 'react';
        import { renderToStaticMarkup } from 'react-dom/server';
        import { HoldingList } from './ManualHoldingsDialog.jsx';
        import BrokerBadge from '../dashboard/BrokerBadge.jsx';
        import DashboardNotices from '../dashboard/DashboardNotices.jsx';
        import StartGuide from '../dashboard/StartGuide.jsx';
        export { createElement, renderToStaticMarkup, HoldingList, BrokerBadge, DashboardNotices, StartGuide };
      `,
      resolveDir: here,
      loader: 'jsx',
    },
    bundle: true, write: false, format: 'esm', platform: 'browser', jsx: 'automatic', logLevel: 'silent',
    loader: { '.js': 'jsx', '.css': 'empty', '.svg': 'empty', '.png': 'empty' },
    define: { 'import.meta.env': '{}', 'process.env.NODE_ENV': '"production"' },
  });
  const dir = mkdtempSync(join(tmpdir(), 'invest-holding-render-'));
  try {
    const file = join(dir, 'bundle.mjs');
    writeFileSync(file, out.outputFiles[0].text);
    return await import(pathToFileURL(file).href);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

const SCRIPT = '<script>alert(1)</script>';
const IMG = '<img src=x onerror=alert(1)>';
const LINK = 'javascript:alert(1)';

test('스크립트 꼴 묶음 이름·종목 이름·메모는 태그가 되지 않고 글자로만 보인다', async () => {
  const { createElement: h, renderToStaticMarkup: render, HoldingList } = await loadComponents();
  const rows = [{
    id: 'ROW1', accountLabel: SCRIPT, stockCode: 'FAKE', stockName: IMG, market: 'NASDAQ', currency: 'USD',
    quantity: 3, avgPrice: 12.5, memo: `${LINK} ${SCRIPT}`,
  }];
  const html = render(h(HoldingList, { rows, onEdit() {}, onDelete() {} }));
  assert.doesNotMatch(html, /<script/i);
  assert.doesNotMatch(html, /<img/i);
  assert.match(html, /&lt;script&gt;alert\(1\)&lt;\/script&gt;/);
  assert.match(html, /&lt;img src=x onerror=alert\(1\)&gt;/);
  /* 사용자 값은 주소나 스타일 속성에 들어가지 않는다 */
  assert.doesNotMatch(html, /href=/);
  assert.doesNotMatch(html, /style=/);
  assert.match(html, /3주/);
  assert.match(html, /평균 \$12\.50/);
});

test('빈 목록에는 다른 증권사 종목을 적어 두라는 안내가 보인다', async () => {
  const { createElement: h, renderToStaticMarkup: render, HoldingList } = await loadComponents();
  const html = render(h(HoldingList, { rows: [], onEdit() {}, onDelete() {} }));
  assert.match(html, /키움 같은 다른 증권사 종목을 직접 적어 두면 함께 보입니다\./);
});

test('목록의 고치기·지우기 버튼은 어느 종목의 것인지 이름이 붙는다', async () => {
  const { createElement: h, renderToStaticMarkup: render, HoldingList } = await loadComponents();
  const rows = [{ id: 'ROW1', accountLabel: '키움 일반', stockCode: '000001', stockName: '지어낸전자', market: 'KOSPI', currency: 'KRW', quantity: 10, avgPrice: 71500, memo: null }];
  const html = render(h(HoldingList, { rows, onEdit() {}, onDelete() {} }));
  assert.match(html, /aria-label="지어낸전자 고치기"/);
  assert.match(html, /aria-label="지어낸전자 지우기"/);
  assert.match(html, /<h3 class="mh-group-title">키움 일반<\/h3>/);
  assert.match(html, /평균 71,500원/);
});

test('직접 입력 배지는 글자로 구분되고 색 값을 속성에 쓰지 않는다', async () => {
  const { createElement: h, renderToStaticMarkup: render, BrokerBadge } = await loadComponents();
  assert.equal(render(h(BrokerBadge, { brokerCode: 'MANUAL', small: true })), '<span class="broker-badge-sm manual-badge">직접 입력</span>');
  assert.match(render(h(BrokerBadge, { brokerCode: 'TOSS' })), /^<span class="broker-badge" style="background:#3172E0">토스증권<\/span>$/);
});

test('합계 안내: 환율 없음과 조금 전 값은 한 줄씩, 평소에는 아무것도 그리지 않는다', async () => {
  const { createElement: h, renderToStaticMarkup: render, DashboardNotices } = await loadComponents();
  assert.equal(render(h(DashboardNotices, { dashboard: { stale: false, manualFxMissing: false }, keys: [] })), '');
  const html = render(h(DashboardNotices, { dashboard: { stale: true, staleAt: null, manualFxMissing: true }, keys: [] }));
  assert.match(html, /토스에서 일부를 받지 못해 조금 전 값을 보여 드려요\./);
  assert.match(html, /환율을 받지 못해 해외 직접 입력 종목은 합계에서 빠졌어요/);
  assert.doesNotMatch(html, /<button/);
  const fallback = render(h(DashboardNotices, { dashboard: { brokerAssets: [{ accountFallback: true }] }, keys: [] }));
  assert.match(fallback, /저장한 계좌를 찾지 못해 첫 계좌를 보여 드려요\. 계좌를 다시 골라 주세요\./);
  assert.match(fallback, /<button[^>]*>API 키 관리<\/button>/);
});

test('안내 화면에는 토스 키 등록과 직접 입력 두 길, 그리고 토스증권 기반 한 줄이 있다', async () => {
  const { createElement: h, renderToStaticMarkup: render, StartGuide } = await loadComponents();
  const html = render(h(StartGuide, { onAddKey() {}, onAddManual() {} }));
  assert.match(html, /invest는 토스증권 Open API 기반입니다\. 다른 증권사 종목은 직접 입력으로 함께 볼 수 있습니다\./);
  assert.match(html, /<button[^>]*>토스 API 키 등록하기<\/button>/);
  assert.match(html, /<button[^>]*>보유 종목 직접 입력하기<\/button>/);
});

function sources(dir) {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) return sources(path);
    return /\.(jsx|js)$/.test(entry.name) && !/\.test\.js$/.test(entry.name) ? [path] : [];
  });
}

test('이 앱의 화면 코드에는 HTML을 그대로 꽂는 길(dangerouslySetInnerHTML, innerHTML)이 없다', () => {
  const files = sources(src);
  assert.ok(files.length > 5);
  for (const file of files) {
    assert.doesNotMatch(readFileSync(file, 'utf8'), /dangerouslySetInnerHTML|\.innerHTML\s*=|insertAdjacentHTML/, file);
  }
});
