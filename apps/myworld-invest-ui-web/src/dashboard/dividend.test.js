/*
 * 배당 계산기의 계산과 그려진 모양. 환율을 모를 때 지어낸 환율로 바꾸지 않는지 본다. 값은 모두 지어낸 것이다.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join, dirname } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { build } from 'esbuild';
import { annualDividend, dividendTotals } from './dividend.js';

const here = dirname(fileURLToPath(import.meta.url));
/* 앱과 공통 UI가 저마다 다른 react를 찾지 않게 한 벌로 묶는다(vite의 dedupe와 같다) */
const reactDir = dirname(createRequire(import.meta.url).resolve('react/package.json'));

const KR = { stockCode: '000001', keyId: 'K1', stockName: '지어낸전자', currency: 'KRW', quantity: 10 };
const US = { stockCode: 'FAKE', keyId: 'K1', stockName: 'Fake Corp', currency: 'USD', quantity: 4 };
/* 국내 10주 × 300원 × 4 = 12,000원, 해외 4주 × $1 × 4 = $16 */
const DATA = { '000001_K1': { dps: '300', frequency: 'QUARTERLY' }, FAKE_K1: { dps: '1', frequency: 'QUARTERLY' } };
const NO_RATE = [null, undefined, '', 0, '0', -1, 'abc'];

test('환율이 있으면 해외 배당도 원화로 바꿔 더한다', () => {
  assert.deepEqual(annualDividend(US, DATA.FAKE_K1, '1400'), { native: 16, krw: 22400 });
  assert.deepEqual(dividendTotals([KR, US], DATA, 1400), { annual: 34400, monthly: 34400 / 12, count: 2, fxMissing: false });
});

test('환율이 null·빈 값·0 이하면 해외 배당은 달러만 알고 합계는 국내분만이다', () => {
  for (const rate of NO_RATE) {
    assert.deepEqual(annualDividend(US, DATA.FAKE_K1, rate), { native: 16, krw: null }, String(rate));
    assert.deepEqual(dividendTotals([KR, US], DATA, rate), { annual: 12000, monthly: 1000, count: 2, fxMissing: true }, String(rate));
  }
});

test('환율이 없고 해외에만 배당을 넣었으면 합계는 0이 아니라 값 없음이다', () => {
  for (const rate of NO_RATE) {
    assert.deepEqual(dividendTotals([KR, US], { FAKE_K1: DATA.FAKE_K1 }, rate), { annual: null, monthly: null, count: 1, fxMissing: true });
  }
});

test('해외 종목에 배당을 넣지 않았으면 환율이 없어도 안내할 것이 없다', () => {
  assert.deepEqual(dividendTotals([KR, US], { '000001_K1': DATA['000001_K1'] }, null), { annual: 12000, monthly: 1000, count: 1, fxMissing: false });
  assert.equal(dividendTotals([US], { FAKE_K1: { dps: '', frequency: 'MONTHLY' } }, null).count, 0);
});

test('지급 주기만큼 곱하고, 주기가 없으면 분기로 본다', () => {
  assert.equal(annualDividend(KR, { dps: '300', frequency: 'MONTHLY' }, null).krw, 36000);
  assert.equal(annualDividend(KR, { dps: '300' }, null).krw, 12000);
});

let loaded;
const load = () => (loaded ??= bundle());

async function bundle() {
  const out = await build({
    stdin: {
      contents: `
        import { createElement } from 'react';
        import { renderToStaticMarkup } from 'react-dom/server';
        import DividendCalculator from './DividendCalculator.jsx';
        export const draw = (props) => renderToStaticMarkup(createElement(DividendCalculator, props));
      `,
      resolveDir: here,
      loader: 'jsx',
    },
    bundle: true, write: false, format: 'esm', platform: 'browser', jsx: 'automatic', logLevel: 'silent',
    alias: { react: reactDir },
    loader: { '.js': 'jsx', '.css': 'empty', '.svg': 'empty', '.png': 'empty' },
    define: { 'import.meta.env': '{}', 'process.env.NODE_ENV': '"production"' },
  });
  const dir = mkdtempSync(join(tmpdir(), 'invest-dividend-'));
  try {
    const file = join(dir, 'bundle.mjs');
    writeFileSync(file, out.outputFiles[0].text);
    return await import(pathToFileURL(file).href);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

const NOTICE = /환율을 받지 못해 해외 종목은 합계에서 빠졌어요/g;

test('화면: 환율이 없으면 안내 한 줄과 "≈ -", 환율이 돌아오면 안내가 사라지고 합계에 다시 든다', async () => {
  const { draw } = await load();
  const props = { positions: [KR, US], dividendData: DATA, onDividendChange() {} };
  for (const usdKrwRate of [null, 0]) {
    const html = draw({ ...props, usdKrwRate });
    assert.equal(html.match(NOTICE)?.length, 1);
    assert.match(html, />12,000원<.*>1,000원 \/ 월<.*>2개</);
    assert.match(html, />\$16\.00<\/div><div[^>]*>≈ -</);
    assert.doesNotMatch(html, /20,800/);
  }
  const back = draw({ ...props, usdKrwRate: 1400 });
  assert.doesNotMatch(back, NOTICE);
  assert.match(back, />34,400원</);
  assert.match(back, />≈ 22,400원</);
  /* 알림 칸은 늘 있고 글만 들고 난다 */
  assert.match(back, /<div [^>]*role="status"><\/div>/);
});

test('화면: 입력칸과 주기 고르기에 종목 이름이 든 이름이 있다', async () => {
  const { draw } = await load();
  const html = draw({ positions: [{ ...KR, stockName: '지어낸전자' }], dividendData: {}, onDividendChange() {}, usdKrwRate: null });
  assert.match(html, /<input[^>]*aria-label="지어낸전자 주당 배당금"/);
  assert.match(html, /<select[^>]*aria-label="지어낸전자 지급 주기"/);
});

test('화면: 해외에만 배당을 넣고 환율이 없으면 합계와 월평균이 "-"이고 개수는 센다', async () => {
  const { draw } = await load();
  const html = draw({ positions: [KR, US], dividendData: { FAKE_K1: DATA.FAKE_K1 }, onDividendChange() {}, usdKrwRate: null });
  assert.equal(html.match(/dividend-summary-value">-</g)?.length, 2);
  assert.match(html, />1개</);
  assert.doesNotMatch(html, />0원/);
});
