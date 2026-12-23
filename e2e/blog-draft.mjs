#!/usr/bin/env node
/*
 * 에이전트가 쓴 학습 글을 blog /manage 편집기에 "초안"으로 등록한다. 발행·숨김·수정은 하지 않는다.
 *
 *   node e2e/blog-draft.mjs --local <post.md>        로컬 스택(blog 5177, auth 5173, gateway 8080)
 *   node e2e/blog-draft.mjs --local --pr <번호>       PR의 <!-- myworld-blog-draft --> 코멘트를 읽어 등록
 *   node e2e/blog-draft.mjs --prod --pr <번호>        운영. 주인 세션에서 주인이 열린 창에서 로그인할 때만
 *   node e2e/blog-draft.mjs --self-test              네트워크·브라우저 없이 변환과 허용 목록을 확인
 *
 * 운영 도메인 차단 원칙(verify-myworld "Production stays out")의 예외는 이 스크립트의 --prod 하나다.
 * 그래서 지키는 것
 *   - 요청은 기본 거부다. isAllowed 표에 있는 것만 보내고 나머지는 끊어 "막은 요청"으로 보고한다.
 *     gateway 쓰기는 POST /api/v1/blog/admin/posts(초안 만들기)와 로그인 흐름(login, silent, logout)뿐이다.
 *   - 자격을 남기지 않는다. chromium.launch + newContext({ serviceWorkers: 'block' })만 쓰고,
 *     영속 프로필·저장 상태 파일·trace·영상·HAR·스크린샷을 만들지 않으며 쿠키·토큰을 읽지 않는다.
 *   - 주소는 origin+pathname만 찍는다. SSO가 ?accessToken= 으로 돌아오기 때문이다.
 *   - --prod는 아이디·비밀번호를 읽지 않는다. 주인이 창에서 직접 넣는다.
 *   - --local에서 *.zemnnni.com 요청이 1건이라도 나가려 하면 실패한다.
 */
import { execFileSync } from 'node:child_process';
import { existsSync, mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { isProdUrl } from '../scripts/e2e-prod-guard.mjs';
import { validate } from '../apps/myworld-blog-ui-web/src/admin/postEditor.js';

export const PLAYWRIGHT_HINT = '@playwright/test 패키지가 없다. 먼저 cd e2e && npm ci 를 실행하고, 브라우저가 없으면 cd e2e && npx playwright install chromium 도 실행한다.';

/* @playwright/test는 e2e/package.json에만 있다. 루트 npm ci만 한 체크아웃이면 준비 단계를 안내하고 끝낸다. */
async function loadPlaywright() {
  try {
    return await import('@playwright/test');
  } catch (e) {
    if (e?.code === 'ERR_MODULE_NOT_FOUND' && String(e.message).includes('@playwright/test')) throw new Stop(PLAYWRIGHT_HINT);
    throw e;
  }
}

export const DRAFT_MARKER = '<!-- myworld-blog-draft -->';

/* blog 서비스가 머지된 PR의 초안을 자동 저장할 때 쓰는 Go 변환과 함께 쓰는 예문. --self-test가 읽는다 */
const SHARED_DRAFTS = '../myworld-blog/internal/draftimport/testdata/drafts.json';

export const TARGETS = {
  local: {
    name: 'local',
    blog: 'http://localhost:5177',
    auth: 'http://localhost:5173',
    gateway: 'http://localhost:8080',
  },
  prod: {
    name: 'prod',
    blog: 'https://blog.zemnnni.com',
    auth: 'https://auth.zemnnni.com',
    gateway: 'https://api.zemnnni.com',
  },
};

const LOGIN_WAIT_MS = 3 * 60 * 1000;
const SAVE_WAIT_MS = 30 * 1000;

const POST_ID = '[0-9A-Za-z]{26}';
const EDITOR_DOC = new RegExp(`^/manage/posts/(new|${POST_ID})/?$`);
const BUILT_STATIC = [/^\/assets\/[^/]+$/, /^\/manifest\.json$/, /^\/icon-[\w-]+\.svg$/, /^\/index\.html$/];
/* 로컬 앱은 Vite 개발 서버라 빌드 파일 대신 모듈 경로로 나온다. 같은 origin의 GET만 허용한다 */
const VITE_DEV = [/^\/src\//, /^\/@vite\//, /^\/@react-refresh$/, /^\/@id\//, /^\/@fs\//, /^\/node_modules\//];

const GATEWAY_ROUTES = [
  { method: 'GET', path: /^\/api\/v1\/blog\/admin\/categories$/ },
  { method: 'GET', path: /^\/api\/v1\/blog\/admin\/series$/ },
  { method: 'GET', path: /^\/api\/v1\/blog\/admin\/post-statuses$/ },
  { method: 'GET', path: new RegExp(`^/api/v1/blog/admin/posts/${POST_ID}$`) },
  { method: 'POST', path: /^\/api\/v1\/blog\/admin\/posts$/ },
  { method: 'POST', path: /^\/api\/v1\/auth\/login$/ },
  { method: 'POST', path: /^\/api\/v1\/auth\/silent$/ },
  { method: 'POST', path: /^\/api\/v1\/auth\/logout$/ },
  { method: 'GET', path: /^\/api\/v1\/users\/me\/preferences$/ },
];

const isStatic = (target, path) =>
  BUILT_STATIC.some((p) => p.test(path)) || (target.name === 'local' && VITE_DEV.some((p) => p.test(path)));

/* 이 요청을 보내도 되는가. 표에 없으면 거부한다 */
export function isAllowed(target, method, url) {
  let u;
  try {
    u = new URL(url);
  } catch {
    return false;
  }
  if (target.name === 'local' && isProdUrl(url)) return false;
  const m = String(method).toUpperCase();
  const path = u.pathname;
  if (u.origin === target.blog) return m === 'GET' && (EDITOR_DOC.test(path) || isStatic(target, path));
  if (u.origin === target.auth) return m === 'GET' && (path === '/' || isStatic(target, path));
  if (u.origin === target.gateway) {
    if (m === 'OPTIONS') return GATEWAY_ROUTES.some((r) => r.path.test(path));
    return GATEWAY_ROUTES.some((r) => r.method === m && r.path.test(path));
  }
  return false;
}

/* 로그에 남길 주소. 쿼리와 해시(?accessToken= 등)는 버린다 */
export function redactUrl(url) {
  try {
    const u = new URL(url);
    if (u.protocol === 'data:' || u.protocol === 'blob:') return `${u.protocol}…`;
    return `${u.origin}${u.pathname}`;
  } catch {
    return '(주소 아님)';
  }
}

const unquote = (v) => {
  const s = v.trim();
  if (s.length >= 2 && ((s[0] === '"' && s.at(-1) === '"') || (s[0] === "'" && s.at(-1) === "'"))) {
    return s[0] === '"' ? JSON.parse(s) : s.slice(1, -1).replace(/''/g, "'");
  }
  return s;
};

/* 따옴표 밖의 # 주석을 지운다 */
const stripComment = (line) => {
  let quote = '';
  for (let i = 0; i < line.length; i += 1) {
    const c = line[i];
    if (quote) {
      if (c === '\\' && quote === '"') i += 1;
      else if (c === quote) quote = '';
    } else if (c === '"' || c === "'") quote = c;
    else if (c === '#' && (i === 0 || /\s/.test(line[i - 1]))) return line.slice(0, i);
  }
  return line;
};

const splitList = (inner) => {
  const items = [];
  let cur = '';
  let quote = '';
  for (const c of inner) {
    if (quote) {
      cur += c;
      if (c === quote) quote = '';
    } else if (c === '"' || c === "'") {
      quote = c;
      cur += c;
    } else if (c === ',') {
      items.push(cur);
      cur = '';
    } else cur += c;
  }
  items.push(cur);
  return items.map(unquote).filter((t) => t !== '');
};

/* 글 파일을 frontmatter와 본문으로 나눈다. 글에 쓰는 만큼의 YAML(문자열, 숫자, [a, b] 와 - a 목록)만 읽는다 */
export function parsePost(text) {
  const src = text.replace(/^﻿/, '').replace(/\r\n/g, '\n');
  const m = /^---\n([\s\S]*?)\n---\n?([\s\S]*)$/.exec(src);
  if (!m) throw new Error('글 맨 위에 --- 로 감싼 frontmatter가 없다.');
  const meta = {};
  let listKey = '';
  for (const raw of m[1].split('\n')) {
    const line = stripComment(raw).trimEnd();
    if (!line.trim()) continue;
    const item = /^\s+-\s*(.*)$/.exec(line) || (listKey && /^-\s*(.*)$/.exec(line));
    if (item && listKey) {
      meta[listKey].push(unquote(item[1]));
      continue;
    }
    const kv = /^([A-Za-z][\w-]*):\s*(.*)$/.exec(line);
    if (!kv) throw new Error(`frontmatter 줄을 읽지 못했다: ${line.trim()}`);
    const [, key, value] = kv;
    listKey = '';
    if (value === '') {
      meta[key] = [];
      listKey = key;
    } else if (/^\[.*\]$/.test(value.trim())) meta[key] = splitList(value.trim().slice(1, -1));
    else meta[key] = unquote(value);
  }
  return { meta, body: m[2].replace(/^\n+/, '') };
}

const KNOWN = ['title', 'slug', 'summary', 'category', 'series', 'seriesOrder', 'tags', 'pr'];
const IGNORED = { date: '발행일은 주인이 발행할 때 정한다' };

/* frontmatter를 편집기 입력칸 값(모두 문자열)으로 바꾼다. 경고는 warnings로, 막히는 문제는 errors로 돌려준다 */
export function toForm({ meta, body }) {
  const warnings = [];
  for (const key of Object.keys(meta)) {
    if (IGNORED[key]) warnings.push(`${key}는 쓰지 않는다(${IGNORED[key]}).`);
    else if (!KNOWN.includes(key)) warnings.push(`${key}는 모르는 칸이라 버린다.`);
  }
  const text = (v) => (Array.isArray(v) ? v.join(', ') : String(v ?? '')).trim();
  const tags = Array.isArray(meta.tags) ? meta.tags : text(meta.tags).split(',');
  const form = {
    title: text(meta.title),
    slug: text(meta.slug),
    summary: text(meta.summary),
    categoryCode: text(meta.category),
    seriesCode: text(meta.series),
    seriesOrder: meta.series ? text(meta.seriesOrder) : '',
    prNumber: text(meta.pr).replace(/^#/, ''),
    tags: tags.map((t) => String(t).trim()).filter(Boolean).join(', '),
    body,
  };
  return { form, errors: validate(form), warnings };
}

/* PR 코멘트 본문에서 표시 아래 markdown 코드 블록을 꺼낸다. 본문 안의 ``` 를 넘기려고 마지막 닫는 줄까지 읽는다 */
export function extractDraft(comment) {
  const src = comment.replace(/\r\n/g, '\n');
  if (!src.trimStart().startsWith(DRAFT_MARKER)) return null;
  const open = /^(`{3,}|~{3,})markdown[ \t]*$/m.exec(src);
  if (!open) return null;
  const fence = open[1];
  const start = open.index + open[0].length + 1;
  const lines = src.slice(start).split('\n');
  let end = -1;
  lines.forEach((l, i) => { if (l.trim() === fence) end = i; });
  if (end < 0) return null;
  return `${lines.slice(0, end).join('\n')}\n`;
}

function readPrDraft(pr) {
  if (!/^\d+$/.test(pr)) throw new Error(`PR 번호가 숫자가 아니다: ${pr}`);
  let last = null;
  for (let page = 1; page < 50; page += 1) {
    const out = execFileSync('gh', ['api', `repos/{owner}/{repo}/issues/${pr}/comments?per_page=100&page=${page}`], { encoding: 'utf8' });
    const comments = JSON.parse(out);
    for (const c of comments) if (String(c.body ?? '').trimStart().startsWith(DRAFT_MARKER)) last = c;
    if (comments.length < 100) break;
  }
  if (!last) throw new Error(`PR #${pr}에 ${DRAFT_MARKER} 코멘트가 없다.`);
  const draft = extractDraft(last.body);
  if (!draft) throw new Error(`PR #${pr}의 마지막 초안 코멘트에 \`\`\`markdown 블록이 없다.`);
  console.log(`  초안: PR #${pr} 코멘트 ${last.id} (${last.user?.login ?? '?'}, ${last.updated_at ?? ''})`);
  return draft;
}

export function parseArgs(argv) {
  const opts = { target: null, file: null, pr: null, selfTest: false, headed: false };
  const flags = [];
  for (let i = 0; i < argv.length; i += 1) {
    const a = argv[i];
    if (a === '--self-test') opts.selfTest = true;
    else if (a === '--local' || a === '--prod') flags.push(a.slice(2));
    else if (a === '--headed') opts.headed = true;
    else if (a === '--pr') opts.pr = argv[(i += 1)] ?? '';
    else if (a.startsWith('--')) throw new Error(`모르는 옵션: ${a}`);
    else if (opts.file) throw new Error('글 파일은 하나만 준다.');
    else opts.file = a;
  }
  if (opts.selfTest) return opts;
  if (flags.length !== 1) throw new Error('--local 과 --prod 중 하나만 준다.');
  opts.target = TARGETS[flags[0]];
  if (!opts.file === !opts.pr) throw new Error('<post.md> 와 --pr <번호> 중 하나만 준다.');
  return opts;
}

const USAGE = '사용법: node e2e/blog-draft.mjs (--local | --prod) (<post.md> | --pr <번호>)\n       node e2e/blog-draft.mjs --self-test';

class Stop extends Error {}

async function register(opts) {
  const { target } = opts;
  const prod = target.name === 'prod';
  console.log(`▶ 블로그 초안 등록 (${target.name}: ${target.blog})`);

  const source = opts.pr ? readPrDraft(opts.pr) : readFileSync(opts.file, 'utf8');
  const { form, errors, warnings } = toForm(parsePost(source));
  for (const w of warnings) console.log(`  ! ${w}`);
  if (Object.keys(errors).length) {
    for (const [k, v] of Object.entries(errors)) console.error(`  ✗ ${k}: ${v}`);
    throw new Stop('글 형식이 편집기 검사를 통과하지 못했다. 고친 뒤 다시 돌린다.');
  }
  console.log(`  글: ${form.slug} (${form.categoryCode}${form.seriesCode ? `, ${form.seriesCode} #${form.seriesOrder}` : ''})`);

  const envId = process.env.BLOG_DRAFT_LOGIN_ID;
  const envPw = process.env.BLOG_DRAFT_LOGIN_PASSWORD;
  let login = null;
  if (prod) {
    if (envId || envPw) console.log('  ! --prod는 BLOG_DRAFT_LOGIN_* 환경 변수를 무시한다. 열린 창에서 직접 로그인한다.');
  } else if (envId && envPw) login = { id: envId, pw: envPw };
  const headless = !prod && !!login && !opts.headed;

  const { chromium } = await loadPlaywright();
  const blocked = new Map();
  const prodHits = [];
  let wsBlocked = 0;
  const block = (method, url) => {
    const key = `${method} ${redactUrl(url)}`;
    blocked.set(key, (blocked.get(key) ?? 0) + 1);
  };

  /* Playwright는 os.tmpdir()에 브라우저 프로필(쿠키가 들어간다)을 만들고, Windows에서는 닫힌 뒤에도 남기곤 한다.
     전용 임시 폴더를 만들어 그 안에서만 쓰게 하고 끝에 통째로 지운다 */
  const tmp = mkdtempSync(join(tmpdir(), 'blog-draft-'));
  const savedEnv = { TEMP: process.env.TEMP, TMP: process.env.TMP, TMPDIR: process.env.TMPDIR };
  Object.assign(process.env, { TEMP: tmp, TMP: tmp, TMPDIR: tmp });
  let browser = null;
  let context = null;
  try {
    browser = await chromium.launch({ headless, env: { ...process.env } });
    context = await browser.newContext({ serviceWorkers: 'block', viewport: { width: 1280, height: 900 } });
    await context.route('**/*', (route) => {
      const req = route.request();
      if (!prod && isProdUrl(req.url())) prodHits.push(redactUrl(req.url()));
      if (isAllowed(target, req.method(), req.url())) return route.continue();
      block(req.method(), req.url());
      return route.abort('blockedbyclient');
    });
    await context.routeWebSocket(/.*/, (ws) => {
      wsBlocked += 1;
      if (!prod && isProdUrl(ws.url())) prodHits.push(redactUrl(ws.url()));
      block('WS', ws.url());
      return ws.close({ code: 1000, reason: 'blog-draft' });
    });
    if (!prod) {
      context.on('request', (req) => {
        if (isProdUrl(req.url())) prodHits.push(redactUrl(req.url()));
      });
    }

    const page = await context.newPage();
    const editorUrl = `${target.blog}/manage/posts/new`;
    await page.goto(editorUrl);

    console.log(login
      ? '  로그인: 로컬 계정(BLOG_DRAFT_LOGIN_ID)으로 넣는다.'
      : `  로그인: 열린 창에서 관리자 아이디·비밀번호로 로그인한다. ${LOGIN_WAIT_MS / 60000}분 기다린다.`);
    const deadline = Date.now() + LOGIN_WAIT_MS;
    let typed = false;
    for (;;) {
      if (Date.now() > deadline) throw new Stop('로그인을 3분 안에 마치지 못했다.');
      const origin = new URL(page.url()).origin;
      if (origin === target.blog) {
        if (await page.locator('#title').isVisible().catch(() => false)) break;
        if (await page.getByText('관리자만 볼 수 있어요').isVisible().catch(() => false)) {
          throw new Stop('로그인한 계정이 ADMIN이 아니다.');
        }
      } else if (origin === target.auth && login && !typed) {
        const idBox = page.getByPlaceholder('아이디', { exact: true });
        if (await idBox.isVisible().catch(() => false)) {
          await idBox.fill(login.id);
          await page.getByPlaceholder('비밀번호', { exact: true }).fill(login.pw);
          await page.getByRole('button', { name: '로그인', exact: true }).first().click();
          typed = true;
        }
      }
      await page.waitForTimeout(500);
    }
    console.log(`  편집기: ${redactUrl(page.url())}`);

    await fillForm(page, form);

    const isCreate = (r) => r.request().method() === 'POST' && redactUrl(r.url()) === `${target.gateway}/api/v1/blog/admin/posts`;
    const waiting = page.waitForResponse(isCreate, { timeout: SAVE_WAIT_MS }).catch(() => null);
    await page.getByRole('button', { name: '초안 저장', exact: true }).click();
    const res = await waiting;
    if (!res) {
      const fieldErrors = await page.locator('.field-error').allInnerTexts().catch(() => []);
      for (const e of fieldErrors) console.error(`  ✗ ${e.replace(/\s+/g, ' ').trim()}`);
      throw new Stop('저장 요청(POST /api/v1/blog/admin/posts)이 나가지 않았다. 편집기 검사나 막은 요청 때문일 수 있다.');
    }
    const json = await res.json().catch(() => ({}));
    if (res.status() === 201 || res.status() === 200) {
      const { postId, slug, status } = json.data ?? {};
      console.log(`  ✓ 초안 등록: postId=${postId} slug=${slug} status=${status}`);
      console.log(`  편집 주소: ${target.blog}/manage/posts/${postId}`);
    } else if (res.status() === 409 && json.code === 'BLOG006') {
      throw new Stop(`slug "${form.slug}"는 이미 있다(409 BLOG006). 아무것도 고치지 않았다.`);
    } else {
      console.error(`  ✗ 응답 ${res.status()} ${json.code ?? ''} ${json.detail ?? ''}`.trimEnd());
      for (const [k, v] of Object.entries(json.errors ?? {})) console.error(`    ${k}: ${v}`);
      throw new Stop('서버가 초안을 받지 않았다. 아무것도 고치지 않았다.');
    }

    const out = await page.evaluate(async (gateway) => {
      try {
        const r = await fetch(`${gateway}/api/v1/auth/logout`, { method: 'POST', credentials: 'include' });
        return r.status;
      } catch {
        return 0;
      }
    }, target.gateway);
    console.log(out ? `  로그아웃: ${out}` : '  ! 로그아웃 요청이 실패했다. 창을 닫으면 브라우저 세션은 사라진다.');
  } finally {
    await context?.close().catch(() => {});
    await browser?.close().catch(() => {});
    for (const [k, v] of Object.entries(savedEnv)) {
      if (v === undefined) delete process.env[k];
      else process.env[k] = v;
    }
    await removeTemp(tmp);
    report(blocked, wsBlocked);
    if (!prod) console.log(`  운영 도메인 요청: ${prodHits.length}건`);
  }
  if (!prod && prodHits.length) {
    for (const u of new Set(prodHits)) console.error(`    ${u}`);
    throw new Stop('--local 실행에서 운영 도메인으로 요청하려 했다.');
  }
}

async function fillForm(page, form) {
  const field = async (id) => {
    const el = page.locator(`#${id}`);
    await el.waitFor({ state: 'visible', timeout: 15000 }).catch(() => { throw new Stop(`편집기에서 #${id} 칸을 찾지 못했다.`); });
    return el;
  };
  const choose = async (id, value, what) => {
    const el = await field(id);
    const option = page.locator(`#${id} option[value="${value.replace(/"/g, '\\"')}"]`);
    if (!(await option.waitFor({ state: 'attached', timeout: 15000 }).then(() => true, () => false))) {
      const have = (await page.locator(`#${id} option`).evaluateAll((os) => os.map((o) => o.value))).filter(Boolean);
      throw new Stop(`${what} "${value}"가 /manage 목록에 없다(있는 것: ${have.join(', ') || '없음'}). 새로 필요하면 주인에게 묻는다.`);
    }
    await el.selectOption(value);
  };
  await (await field('title')).fill(form.title);
  await (await field('slug')).fill(form.slug);
  await (await field('summary')).fill(form.summary);
  await choose('categoryCode', form.categoryCode, '카테고리');
  if (form.seriesCode) {
    await choose('seriesCode', form.seriesCode, '시리즈');
    await (await field('seriesOrder')).fill(form.seriesOrder);
  }
  await (await field('prNumber')).fill(form.prNumber);
  await (await field('tags')).fill(form.tags);
  await (await field('body')).fill(form.body);
}

/* 브라우저 프로세스가 파일을 놓을 때까지 잠깐 기다리며 지운다. 끝내 못 지우면 경로를 알려 실패로 끝낸다 */
async function removeTemp(dir) {
  for (let i = 0; i < 40; i += 1) {
    try {
      rmSync(dir, { recursive: true, force: true });
      if (!existsSync(dir)) {
        console.log('  임시 브라우저 프로필: 지움');
        return;
      }
    } catch {
      /* 아직 브라우저가 파일을 잡고 있다. 다시 시도한다 */
    }
    await new Promise((r) => { setTimeout(r, 500); });
  }
  process.exitCode = 1;
  console.error(`  ✗ 임시 브라우저 프로필을 지우지 못했다. 쿠키가 남아 있을 수 있으니 직접 지운다: ${dir}`);
}

function report(blocked, wsBlocked) {
  const total = [...blocked.values()].reduce((a, b) => a + b, 0);
  console.log(`  막은 요청: ${total}건${wsBlocked ? ` (WebSocket ${wsBlocked}건 포함)` : ''}`);
  for (const [key, n] of blocked) console.log(`    ${n > 1 ? `${n}× ` : ''}${key}`);
}

async function selfTest() {
  const { default: assert } = await import('node:assert/strict');
  const local = TARGETS.local;
  const prod = TARGETS.prod;
  const ulid = '01JF0000000000000000000000';

  const post = [
    '---',
    'title: "제목: 콜론이 있는 제목"',
    'slug: go-http-basics',
    'date: 2026-12-08',
    'category: go-study            # 주석은 버린다',
    'tags: [go, "http, 기초", 서버]',
    'series: go-intro',
    'seriesOrder: 2',
    "summary: '한두 문장 # 따옴표 안 샵은 남긴다'",
    'pr: 31',
    '---',
    '',
    '# 본문',
    '',
    '```go',
    'fmt.Println("hi")',
    '```',
    '',
  ].join('\n');
  const { form, errors, warnings } = toForm(parsePost(post));
  assert.deepEqual(form, {
    title: '제목: 콜론이 있는 제목',
    slug: 'go-http-basics',
    summary: '한두 문장 # 따옴표 안 샵은 남긴다',
    categoryCode: 'go-study',
    seriesCode: 'go-intro',
    seriesOrder: '2',
    prNumber: '31',
    tags: 'go, http, 기초, 서버',
    body: '# 본문\n\n```go\nfmt.Println("hi")\n```\n',
  });
  assert.deepEqual(errors, {});
  assert.ok(warnings.some((w) => w.startsWith('date')), 'date 경고가 없다');

  const listed = toForm(parsePost('---\ntitle: t\nslug: a-b\ncategory: work-log\ntags:\n  - one\n  - two\n---\nbody\n'));
  assert.equal(listed.form.tags, 'one, two');
  assert.equal(listed.form.seriesOrder, '');
  assert.deepEqual(Object.keys(toForm(parsePost('---\ntitle: t\nslug: Bad Slug\ncategory: work-log\nseries: s\n---\nbody\n')).errors).sort(), ['seriesOrder', 'slug']);
  assert.throws(() => parsePost('frontmatter 없음'));
  console.log('  ✓ frontmatter → 입력칸 값');

  const comment = `${DRAFT_MARKER}\n블로그 초안\n\n\`\`\`markdown\n${post}\`\`\`\n`;
  assert.equal(extractDraft(comment), post);
  assert.equal(extractDraft(comment.replace('```markdown', '````markdown').replace(/```\n$/, '````\n')), post);
  assert.equal(extractDraft('그냥 코멘트\n```markdown\nx\n```'), null);
  console.log('  ✓ PR 코멘트에서 초안 꺼내기');

  /* blog 서비스의 자동 저장(myworld-blog/internal/draftimport)이 같은 예문으로 같은 결과를 내는지 Go 시험에서도 본다 */
  const shared = JSON.parse(readFileSync(new URL(SHARED_DRAFTS, import.meta.url), 'utf8'));
  for (const c of shared) {
    assert.equal(extractDraft(c.comment), c.draft, `${c.name}: 꺼낸 초안`);
    if (c.draft === null) continue;
    if (c.parseError) {
      assert.throws(() => parsePost(c.draft), undefined, `${c.name}: 읽기 실패여야 한다`);
      continue;
    }
    assert.deepEqual(toForm(parsePost(c.draft)), { form: c.form, errors: c.errors, warnings: c.warnings }, c.name);
  }
  console.log(`  ✓ 서비스와 함께 쓰는 예문 ${shared.length}건`);

  const table = [
    [prod, 'GET', 'https://blog.zemnnni.com/manage/posts/new', true],
    [prod, 'GET', `https://blog.zemnnni.com/manage/posts/${ulid}?accessToken=x`, true],
    [prod, 'GET', 'https://blog.zemnnni.com/assets/index-abc123.js', true],
    [prod, 'GET', 'https://blog.zemnnni.com/manifest.json', true],
    [prod, 'GET', 'https://blog.zemnnni.com/icon-192.svg', true],
    [prod, 'GET', 'https://blog.zemnnni.com/', false],
    [prod, 'GET', 'https://blog.zemnnni.com/manage', false],
    [prod, 'GET', 'https://blog.zemnnni.com/sw.js', false],
    [prod, 'GET', 'https://blog.zemnnni.com/src/main.jsx', false],
    [prod, 'POST', 'https://blog.zemnnni.com/manage/posts/new', false],
    [prod, 'GET', 'https://auth.zemnnni.com/?redirect_uri=https%3A%2F%2Fblog.zemnnni.com', true],
    [prod, 'GET', 'https://auth.zemnnni.com/assets/index-1.css', true],
    [prod, 'GET', 'https://auth.zemnnni.com/oauth/callback', false],
    [prod, 'POST', 'https://api.zemnnni.com/api/v1/blog/admin/posts', true],
    [prod, 'OPTIONS', 'https://api.zemnnni.com/api/v1/blog/admin/posts', true],
    [prod, 'GET', 'https://api.zemnnni.com/api/v1/blog/admin/categories', true],
    [prod, 'GET', 'https://api.zemnnni.com/api/v1/blog/admin/series', true],
    [prod, 'GET', 'https://api.zemnnni.com/api/v1/blog/admin/post-statuses', true],
    [prod, 'GET', `https://api.zemnnni.com/api/v1/blog/admin/posts/${ulid}`, true],
    [prod, 'GET', 'https://api.zemnnni.com/api/v1/blog/admin/posts', false],
    [prod, 'PUT', `https://api.zemnnni.com/api/v1/blog/admin/posts/${ulid}`, false],
    [prod, 'PUT', `https://api.zemnnni.com/api/v1/blog/admin/posts/${ulid}/status`, false],
    [prod, 'OPTIONS', `https://api.zemnnni.com/api/v1/blog/admin/posts/${ulid}/status`, false],
    [prod, 'POST', 'https://api.zemnnni.com/api/v1/blog/admin/categories', false],
    [prod, 'PUT', 'https://api.zemnnni.com/api/v1/blog/admin/series/go-intro', false],
    [prod, 'DELETE', `https://api.zemnnni.com/api/v1/blog/admin/posts/${ulid}`, false],
    [prod, 'POST', 'https://api.zemnnni.com/api/v1/auth/login', true],
    [prod, 'POST', 'https://api.zemnnni.com/api/v1/auth/silent', true],
    [prod, 'POST', 'https://api.zemnnni.com/api/v1/auth/logout', true],
    [prod, 'OPTIONS', 'https://api.zemnnni.com/api/v1/auth/login', true],
    [prod, 'GET', 'https://api.zemnnni.com/api/v1/auth/silent', false],
    [prod, 'POST', 'https://api.zemnnni.com/api/v1/users', false],
    [prod, 'GET', 'https://api.zemnnni.com/api/v1/users/me/preferences', true],
    [prod, 'OPTIONS', 'https://api.zemnnni.com/api/v1/users/me/preferences', true],
    [prod, 'PUT', 'https://api.zemnnni.com/api/v1/users/me/preferences', false],
    [prod, 'PATCH', 'https://api.zemnnni.com/api/v1/users/me/preferences', false],
    [prod, 'POST', 'https://api.zemnnni.com/api/v1/users/me/preferences', false],
    [prod, 'DELETE', 'https://api.zemnnni.com/api/v1/users/me/preferences', false],
    [prod, 'GET', 'https://api.zemnnni.com/api/v1/users/me', false],
    [prod, 'GET', 'https://api.zemnnni.com/api/v1/users/me/preferences/theme', false],
    [prod, 'GET', 'https://api.zemnnni.com/oauth2/authorization/google', false],
    [prod, 'GET', 'https://admin.zemnnni.com/', false],
    [prod, 'GET', 'https://plan.zemnnni.com/assets/index.js', false],
    [prod, 'GET', 'https://accounts.google.com/o/oauth2/auth', false],
    [prod, 'GET', 'https://cdn.jsdelivr.net/gh/orioncactus/pretendard/x.css', false],
    [prod, 'GET', 'http://blog.zemnnni.com/manage/posts/new', false],
    [prod, 'POST', 'http://localhost:8080/api/v1/blog/admin/posts', false],
    [local, 'GET', 'http://localhost:5177/manage/posts/new', true],
    [local, 'GET', 'http://localhost:5177/src/main.jsx', true],
    [local, 'GET', 'http://localhost:5177/@vite/client', true],
    [local, 'GET', 'http://localhost:5173/?redirect_uri=x', true],
    [local, 'POST', 'http://localhost:8080/api/v1/blog/admin/posts', true],
    [local, 'POST', 'http://localhost:8080/api/v1/auth/login', true],
    [local, 'GET', 'http://localhost:8080/api/v1/users/me/preferences', true],
    [local, 'PUT', 'http://localhost:8080/api/v1/users/me/preferences', false],
    [local, 'PUT', `http://localhost:8080/api/v1/blog/admin/posts/${ulid}/status`, false],
    [local, 'GET', 'http://localhost:5175/', false],
    [local, 'POST', 'https://api.zemnnni.com/api/v1/blog/admin/posts', false],
    [local, 'GET', 'https://blog.zemnnni.com/manage/posts/new', false],
    [local, 'GET', 'https://admin.zemnnni.com/', false],
    [local, 'GET', 'not a url', false],
  ];
  for (const [target, method, url, want] of table) {
    assert.equal(isAllowed(target, method, url), want, `${target.name} ${method} ${url} → ${want ? '허용' : '거부'}이어야 한다`);
  }
  console.log(`  ✓ 허용 목록 ${table.length}건`);

  const logged = redactUrl('http://localhost:5177/manage/posts/new?accessToken=eyJ.secret.sig#frag');
  assert.equal(logged, 'http://localhost:5177/manage/posts/new');
  assert.ok(!logged.includes('accessToken'));
  assert.ok(!redactUrl('https://blog.zemnnni.com/manage/posts/new?redirect=1&accessToken=t').includes('accessToken'));
  console.log('  ✓ 로그 주소에서 쿼리(accessToken) 지우기');

  assert.throws(() => parseArgs(['post.md']), /--local 과 --prod/);
  assert.throws(() => parseArgs(['--local', '--prod', 'post.md']), /--local 과 --prod/);
  assert.throws(() => parseArgs(['--local']), /하나만/);
  assert.throws(() => parseArgs(['--local', 'a.md', '--pr', '3']), /하나만/);
  assert.equal(parseArgs(['--prod', '--pr', '12']).target, prod);
  assert.equal(parseArgs(['--local', 'a.md']).target, local);
  console.log('  ✓ 인자: --local 과 --prod 중 하나만');

  const self = readFileSync(fileURLToPath(import.meta.url), 'utf8');
  const code = self.slice(0, self.indexOf('async function selfTest'));
  const banned = ['launchPersistent' + 'Context', 'storage' + 'State', '.tracing', 'record' + 'Video', 'record' + 'Har',
    '.screen' + 'shot(', '.cook' + 'ies(', 'local' + 'Storage', 'session' + 'Storage', 'author' + 'ization', 'all' + 'Headers', '.head' + 'ers()'];
  for (const word of banned) assert.ok(!code.toLowerCase().includes(word.toLowerCase()), `코드에 ${word} 가 있다`);
  console.log('  ✓ 자격 저장·읽기 코드 없음');

  console.log('✓ blog-draft 자체 검사 통과');
}

if (process.argv[1] && fileURLToPath(import.meta.url) === resolve(process.argv[1])) {
  let opts;
  try {
    opts = parseArgs(process.argv.slice(2));
  } catch (e) {
    console.error(`✗ ${e.message}\n${USAGE}`);
    process.exit(1);
  }
  try {
    if (opts.selfTest) await selfTest();
    else await register(opts);
  } catch (e) {
    /* Playwright 오류 문구에는 주소가 들어갈 수 있어 accessToken 값을 지우고 찍는다 */
    const text = String(e instanceof Stop ? e.message : e?.message ?? e);
    console.error(`✗ ${text.replace(/accessToken=[^&\s"'#]*/gi, 'accessToken=…')}`);
    process.exit(1);
  }
}
