/*
 * 로그인 화면의 오류 줄·안내 줄(T-58f): 역할, 색 토큰과 대비, 다시 알리기, 포커스, 누를 곳 높이.
 * 컴포넌트는 esbuild로 묶어 서버 렌더로 그려 본다(yuunnmy draftMetaRender.test.js와 같은 방법).
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { build } from 'esbuild';
import { ANNOUNCE_DELAY_MS, EMPTY_LINE, NOTICE_TONE, announce, lineReducer, noticeTone } from './notice.js';
import { oauthNotice } from './social.js';

const here = dirname(fileURLToPath(import.meta.url));
const reactDomRequire = createRequire(createRequire(import.meta.url).resolve('react-dom/package.json'));
const reactDir = dirname(reactDomRequire.resolve('react/package.json'));
const read = (path) => readFileSync(new URL(path, import.meta.url), 'utf8');
const app = read('./App.jsx').replace(/\/\*[\s\S]*?\*\//g, '');
const css = read('./index.css').replace(/\/\*[\s\S]*?\*\//g, '');
const tokens = read('../../myworld-ui-common/src/themeTokens.css');

let loaded;
const loadComponents = () => (loaded ??= bundle());

async function bundle() {
  const out = await build({
    stdin: {
      contents: `
        import { createElement } from 'react';
        import { renderToStaticMarkup } from 'react-dom/server';
        import { LiveNotice, NoticeLine } from './Notice.jsx';
        export { createElement, renderToStaticMarkup, LiveNotice, NoticeLine };
      `,
      resolveDir: here,
      loader: 'jsx',
    },
    bundle: true, write: false, format: 'esm', platform: 'browser', jsx: 'automatic', logLevel: 'silent',
    define: { 'process.env.NODE_ENV': '"production"' },
    /* 이 앱 폴더에 react가 따로 깔려 있으면 react-dom이 쓰는 react와 두 벌이 되어 훅이 깨진다. react-dom 쪽 것 하나로 묶는다 */
    alias: { react: reactDir },
  });
  const dir = mkdtempSync(join(tmpdir(), 'auth-ui-notice-render-'));
  try {
    const file = join(dir, 'bundle.mjs');
    writeFileSync(file, out.outputFiles[0].text);
    return await import(pathToFileURL(file).href);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

/* ── 역할 ── */

test('경고 톤은 role="alert", 정보 톤은 role="status"다', () => {
  assert.deepEqual(NOTICE_TONE.warning, { role: 'alert', live: 'assertive' });
  assert.deepEqual(NOTICE_TONE.info, { role: 'status', live: 'polite' });
  assert.equal(noticeTone('info'), 'info');
  for (const unknown of [undefined, null, '', 'danger', 'toString']) assert.equal(noticeTone(unknown), 'warning');
});

test('live 영역은 처음 그릴 때 비어 있고 role과 aria-live가 있다', async () => {
  const { createElement: h, renderToStaticMarkup: render, LiveNotice } = await loadComponents();
  const warning = render(h(LiveNotice, { line: { ...EMPTY_LINE, message: '지어낸 오류' } }));
  assert.equal(warning, '<div class="auth-live" role="alert" aria-live="assertive" aria-atomic="true" tabindex="-1"></div>');
  const info = render(h(LiveNotice, { line: { ...EMPTY_LINE, message: '지어낸 안내', tone: 'info' } }));
  assert.equal(info, '<div class="auth-live" role="status" aria-live="polite" aria-atomic="true" tabindex="-1"></div>');
});

test('줄은 톤의 클래스와 숨긴 아이콘, 글로 이뤄지고 이모지가 없다', async () => {
  const { createElement: h, renderToStaticMarkup: render, NoticeLine } = await loadComponents();
  const warning = render(h(NoticeLine, { tone: 'warning' }, '지어낸 오류'));
  assert.match(warning, /^<p class="auth-notice auth-notice--warning"><svg class="auth-notice-icon"[^>]* aria-hidden="true"[^>]*>/);
  assert.match(warning, /<span class="auth-notice-text">지어낸 오류<\/span><\/p>$/);
  const info = render(h(NoticeLine, { tone: 'info' }, '지어낸 안내'));
  assert.match(info, /^<p class="auth-notice auth-notice--info"><svg class="auth-notice-icon"/);
  assert.notEqual(info.replace('지어낸 안내', ''), warning.replace('지어낸 오류', '').replace('--warning', '--info'), '정보 아이콘이 경고 아이콘과 같다');
  for (const html of [warning, info]) assert.doesNotMatch(html, /\p{Extended_Pictographic}/u);
});

test('화면 소스에 이모지와 옛 오류 줄이 없다', () => {
  assert.doesNotMatch(read('./App.jsx'), /\p{Extended_Pictographic}/u);
  assert.doesNotMatch(app, /auth-error|ErrorMsg/);
  assert.doesNotMatch(css, /auth-error|--color-red/);
});

/* ── 색 토큰과 대비 ── */

const luminance = (hex) => {
  const [r, g, b] = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255).map((c) => (c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4));
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
};
const contrast = (a, b) => {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
};
/* 공통 토큰 파일에서 테마 블록 하나의 값을 읽는다 */
const tokenIn = (block, name) => {
  const found = new RegExp(`--mw-color-${name}:\\s*(#[0-9a-fA-F]{6});`).exec(block);
  assert.ok(found, `--mw-color-${name}을 찾지 못했다`);
  return found[1];
};
const lightBlock = tokens.slice(0, tokens.indexOf('[data-theme="dark"]'));
const darkBlock = tokens.slice(tokens.indexOf('[data-theme="dark"]'));

test('오류 줄은 앰버 토큰(--mw-color-warning), 정보 줄은 보통 글자 토큰을 쓰고 빨강을 쓰지 않는다', () => {
  assert.match(css, /--color-notice-warning:\s*var\(--mw-color-warning\);/);
  assert.match(css, /--color-notice-info:\s*var\(--mw-color-text-secondary\);/);
  assert.match(css, /\.auth-notice--warning \{ color: var\(--color-notice-warning\); \}/);
  assert.match(css, /\.auth-notice--info \{ color: var\(--color-notice-info\); \}/);
  assert.doesNotMatch(css, /danger/);
  /* 테마마다 따로 정하지 않는다. 공통 토큰이 테마에 맞춰 바꾼다 */
  assert.equal([...css.matchAll(/--color-notice-(warning|info):/g)].length, 2);
  /* 줄에는 색 글자 값을 직접 쓰지 않는다 */
  const noticeRules = [...css.matchAll(/\.auth-(?:notice|live)[^{]*\{[^}]*\}/g)].map((m) => m[0]).join('\n');
  assert.doesNotMatch(noticeRules, /#[0-9a-fA-F]{3,8}\b|rgba?\(/);
});

test('오류·안내 글자는 라이트·다크 카드 바탕 위에서 대비 4.5:1 이상이다', () => {
  /* 라이트의 카드 바탕은 공통 토큰이고, 다크는 앱 토큰이 모두 공통 토큰에 이어져 있다 */
  assert.match(css, /--color-bg-surface:\s*var\(--mw-color-bg-surface\);/);
  for (const [theme, block] of [['라이트', lightBlock], ['다크', darkBlock]]) {
    const surface = tokenIn(block, 'bg-surface');
    for (const name of ['warning', 'text-secondary']) {
      const ratio = contrast(tokenIn(block, name), surface);
      assert.ok(ratio >= 4.5, `${theme} ${name} ${tokenIn(block, name)} / ${surface} = ${ratio.toFixed(2)}:1`);
    }
  }
});

/* ── 다시 알리기와 포커스 ── */

/* 가짜 타이머: 넣기로 한 일을 모아 두었다가 run()에서 돌린다 */
function fakeTimer() {
  const pending = new Map();
  let next = 1;
  return {
    schedule: (fn, delay) => { pending.set(next, { fn, delay }); return next++; },
    cancel: (id) => pending.delete(id),
    run: () => { for (const [id, { fn }] of [...pending]) { pending.delete(id); fn(); } },
    pending,
  };
}

test('글은 줄을 비운 뒤 조금 있다가 들어간다(같은 글도 다시 읽힌다)', () => {
  const timer = fakeTimer();
  const seen = [];
  announce('지어낸 안내', { set: (text) => seen.push(text), schedule: timer.schedule, cancel: timer.cancel });
  assert.deepEqual(seen, ['']);
  assert.equal([...timer.pending.values()][0].delay, ANNOUNCE_DELAY_MS);
  timer.run();
  assert.deepEqual(seen, ['', '지어낸 안내']);
  /* 같은 글을 다시 알리면 다시 비웠다가 넣는다 */
  announce('지어낸 안내', { set: (text) => seen.push(text), schedule: timer.schedule, cancel: timer.cancel });
  timer.run();
  assert.deepEqual(seen, ['', '지어낸 안내', '', '지어낸 안내']);
});

test('글이 없으면 줄을 비우기만 하고, 취소하면 아직 넣지 않은 글은 들어가지 않는다', () => {
  const timer = fakeTimer();
  const seen = [];
  announce('', { set: (text) => seen.push(text), schedule: timer.schedule, cancel: timer.cancel });
  assert.deepEqual(seen, ['']);
  assert.equal(timer.pending.size, 0);
  const stop = announce('지어낸 안내', { set: (text) => seen.push(text), schedule: timer.schedule, cancel: timer.cancel });
  stop();
  timer.run();
  assert.deepEqual(seen, ['', '']);
});

test('오류를 놓을 때마다 다시 알린다. 지울 때는 알리지 않는다', () => {
  let line = lineReducer(EMPTY_LINE, { type: 'set', message: '지어낸 오류' });
  assert.deepEqual(line, { message: '지어낸 오류', tone: 'warning', seq: 1, focusSeq: 0 });
  /* 빈 칸으로 다시 눌렀을 때: 지우고 같은 글을 놓는다 */
  line = lineReducer(line, { type: 'set', message: '' });
  assert.deepEqual(line, { message: '', tone: 'warning', seq: 1, focusSeq: 0 });
  line = lineReducer(line, { type: 'set', message: '지어낸 오류' });
  assert.equal(line.seq, 2);
  assert.equal(line.focusSeq, 0);
});

test('요청을 보내지 않고 멈출 때(쿠키 막힘): 이미 보이는 같은 글을 다시 알리고 포커스를 줄로 옮긴다', () => {
  const shown = lineReducer(EMPTY_LINE, { type: 'set', message: '지어낸 쿠키 안내' });
  const again = lineReducer(shown, { type: 'announce', message: '지어낸 쿠키 안내' });
  assert.equal(again.message, '지어낸 쿠키 안내');
  assert.equal(again.seq, shown.seq + 1, '같은 글이어도 다시 알려야 한다');
  assert.equal(again.focusSeq, shown.focusSeq + 1, '포커스를 줄로 옮겨야 한다');
  /* 글을 주지 않으면 보이던 글 그대로 다시 알린다 */
  const same = lineReducer(again, { type: 'announce' });
  assert.equal(same.message, '지어낸 쿠키 안내');
  assert.equal(same.focusSeq, again.focusSeq + 1);
  assert.equal(lineReducer(same, { type: 'unknown' }), same);
});

test('live 영역은 seq가 오르면 다시 알리고 focusSeq가 오르면 포커스를 받는다', () => {
  const notice = read('./Notice.jsx');
  assert.match(notice, /useEffect\(\(\) => announce\(message, \{ set: setShown \}\), \[message, seq\]\);/);
  assert.match(notice, /if \(focusSeq === focusedSeq\.current\) return;\s*focusedSeq\.current = focusSeq;\s*region\.current\?\.focus\(\);\s*\}, \[focusSeq\]\);/);
  /* 화면을 옮겨 줄이 새로 생길 때는 지난 포커스를 되풀이하지 않는다(입력 칸의 autoFocus를 빼앗지 않는다) */
  assert.match(notice, /const focusedSeq = useRef\(focusSeq\);/);
  assert.match(css, /\.auth-live:focus-visible \{ outline: 2px solid var\(--color-primary-text\); outline-offset: 2px; \}/);
});

/* ── 화면의 줄 배치 ── */

test('소셜 안내: 취소는 정보 톤, 나머지 둘은 경고 톤이고 모르는 코드는 줄이 없다', () => {
  assert.deepEqual(oauthNotice('?error=oauth_cancelled'), { message: '로그인을 취소했어요.', tone: 'info' });
  assert.deepEqual(oauthNotice('?error=oauth_failed'), { message: '소셜 로그인에 실패했어요. 다시 시도해 주세요.', tone: 'warning' });
  assert.deepEqual(oauthNotice('?error=oauth_provider_unavailable'), { message: '지금은 이 방법으로 로그인할 수 없어요.', tone: 'warning' });
  for (const search of ['', '?error=', '?error=access_denied', '?error=toString', '?error=%3Cimg%20src%3Dx%3E']) assert.equal(oauthNotice(search), undefined, search);
});

test('소셜 안내 줄은 소셜 버튼 바로 위에, 버튼이 없으면 카드 위쪽에 한 번만 그린다', () => {
  assert.match(app, /const socialNotice = providers && <LiveNotice line=\{noticeForProviders\(socialLine\.line, providers\)\} \/>;/);
  const area = app.slice(app.indexOf('const social = '), app.indexOf('const Brand'));
  assert.ok(area.indexOf('auth-divider"') < area.indexOf('{socialNotice}'), '안내 줄이 구분선보다 위에 있다');
  assert.ok(area.indexOf('{socialNotice}') < area.indexOf('socialNames.map('), '안내 줄이 버튼보다 아래에 있다');
  const login = app.slice(app.indexOf("{view === 'login' && ("), app.indexOf("{view === 'register' && ("));
  const top = login.indexOf('{socialNames.length === 0 && socialNotice}');
  assert.ok(top >= 0 && top < login.indexOf('placeholder="아이디"'), '버튼이 없을 때의 안내 줄이 입력 칸 위에 없다');
  assert.equal([...app.matchAll(/socialNotice\}/g)].length, 2);
  /* 비밀번호 칸 아래 오류 줄에는 소셜 안내를 놓지 않는다 */
  assert.doesNotMatch(app, /setError\([^)]*oauth(Notice|ErrorMessage)/);
});

test('오류 줄은 화면마다 하나씩 있고 모두 같은 live 영역이다', () => {
  assert.match(app, /const errorMsg = <LiveNotice line=\{\{ \.\.\.errorLine\.line, message: shownError \}\} \/>;/);
  assert.equal([...app.matchAll(/\{errorMsg\}/g)].length, 6);
  for (const view of ['login', 'register', 'oauth-retry', 'oauth-confirm', 'oauth-link', 'oauth-register']) {
    const start = app.indexOf(`{view === '${view}' && `);
    assert.ok(start >= 0, `${view} 화면을 찾지 못했다`);
    const end = app.indexOf("{view === '", start + 1);
    assert.match(app.slice(start, end < 0 ? undefined : end), /\{errorMsg\}/, `${view} 화면에 오류 줄이 없다`);
  }
});

test('카드 위쪽 안내 줄과 아래 칸 사이 간격은 칸 사이 간격과 같은 토큰이다', () => {
  assert.match(css, /\.auth-field \{ margin-bottom: var\(--space-field\); \}/);
  assert.match(css, /\.auth-top \.auth-notice \{ margin-bottom: var\(--space-field\); \}/);
  const top = /<div className="auth-top">([\s\S]*?)<\/div>/.exec(app)[1];
  assert.match(top, /topLine\.line/);
  assert.match(top, /socialNotice/);
});

test('칸 아래 오류 줄: 칸에 오류가 있을 때만 그 칸이 줄을 가리킨다', async () => {
  const { createElement: h, renderToStaticMarkup: render, LiveNotice } = await loadComponents();
  assert.match(render(h(LiveNotice, { id: 'made-up-id', className: 'auth-live--field', line: EMPTY_LINE })), /^<div id="made-up-id" class="auth-live auth-live--field" role="alert"/);
  assert.match(app, /line\.message \? \{ 'aria-invalid': true, 'aria-describedby': id \} : \{\}/);
  assert.equal([...app.matchAll(/invalidProps\(loginIdLine, 'auth-login-id-error'\)/g)].length, 1);
  assert.equal([...app.matchAll(/invalidProps\(nicknameLine, 'auth-nickname-error'\)/g)].length, 2);
});

test('입력 칸은 모두 저마다의 id로 label과 이어져 있고, 이름과 자동 완성 속성은 더하지 않는다', () => {
  const inputs = [...app.matchAll(/<input ([^>]*?)className="auth-input"/g)].map((m) => /id="([^"]+)"/.exec(m[1])?.[1]);
  const labels = [...app.matchAll(/<label className="auth-label"(?: htmlFor="([^"]+)")?>/g)].map((m) => m[1]);
  assert.equal(inputs.length, 6);
  assert.equal(new Set(inputs).size, 6);
  assert.deepEqual(labels, inputs);
  const ids = [...app.matchAll(/\sid="([^"]+)"/g)].map((m) => m[1]);
  for (const id of inputs) assert.equal(ids.filter((other) => other === id).length, 1, id);
  assert.doesNotMatch(app, /autoComplete=|<input[^>]* name=/);
});

test('오류 줄의 한글은 낱말에서 줄을 바꾸고, 긴 낱말은 칸 안에서 끊는다', () => {
  assert.match(css, /\.auth-notice-text \{ min-width: 0; word-break: keep-all; overflow-wrap: anywhere; \}/);
});

/* ── 누를 곳 크기 ── */

test('글자 버튼과 소셜 버튼의 누를 곳은 44px 이상이고 카카오와 구글 버튼의 높이가 같다', () => {
  const ghost = /\.auth-ghost \{([^}]*)\}/.exec(css)[1];
  assert.ok(Number(/min-height: (\d+)px;/.exec(ghost)[1]) >= 44);
  assert.ok(Number(/min-width: (\d+)px;/.exec(ghost)[1]) >= 44);
  const social = /\.auth-social \{([^}]*)\}/.exec(css)[1];
  assert.ok(Number(/min-height: (\d+)px;/.exec(social)[1]) >= 44);
  assert.match(social, /border: 1\.5px solid transparent;/);
  /* 버튼마다 테두리 두께나 높이를 따로 정하지 않는다 */
  for (const name of ['google', 'kakao']) {
    const own = new RegExp(`\\.auth-social--${name} \\{([^}]*)\\}`).exec(css)[1];
    assert.doesNotMatch(own, /border:|min-height|padding/, name);
  }
});
