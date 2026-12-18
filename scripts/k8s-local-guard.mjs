#!/usr/bin/env node
/*
 * 로컬 클러스터(kind 등)에 올릴 k8s 매니페스트에 운영 DB 주소나 운영 도메인이 남아 있으면 올리기 전에 실패시킨다.
 * e2e-prod-guard.mjs 가 화면 검증에서 운영 도메인 요청을 0건으로 세는 것과 같은 자리에서 운영 DB 연결도 0건으로 만든다.
 *
 *   node scripts/k8s-local-guard.mjs k8s/                       검사만. 걸리면 파일:줄, 종류/이름, 키를 출력하고 1로 끝난다
 *   kubectl kustomize ... | node scripts/k8s-local-guard.mjs -   표준 입력도 받는다
 *   node scripts/k8s-local-guard.mjs --rewrite k8s/03-gateway.yaml k8s/02-configmaps.yaml
 *        운영 DB 주소를 로컬 DB로, 운영 도메인을 로컬 도메인으로 바꿔 저장소 밖 임시 폴더에 쓰고, 다시 검사해 통과하면 그 폴더를 출력한다
 *   node scripts/k8s-local-guard.mjs --self-test                지어낸 주소(.invalid, 192.0.2.x)로만 동작을 확인한다. 운영에 연결하지 않는다
 *
 * 옵션
 *   --rewrite                 바꿔 쓰기. 결과는 --out 폴더(기본: OS 임시 폴더 아래 myworld-k8s-local-*)에 둔다. 저장소 안은 거절한다
 *   --out <dir>               바꿔 쓴 매니페스트를 둘 폴더
 *   --local-db <host[:port]>  운영 DB 자리에 넣을 로컬 DB (기본 host.docker.internal:55432, dev-stack 의 Postgres)
 *   --local-domain <domain>   운영 도메인 자리에 넣을 도메인 (기본 localhost. api.zemnnni.com → api.localhost)
 *   --prod-db <host[:port]>   운영 DB 목록에 더한다 (여러 번)
 *   --prod-domain <domain>    운영 도메인 목록에 더한다 (여러 번)
 *
 * 보는 범위: 주석을 뺀 모든 값. env 값, ConfigMap data, Secret stringData, 컨테이너 args·command, Ingress host 까지 본다.
 *   Secret data 처럼 base64 로 적힌 값은 풀어서 본다. base64 명령처럼 여러 줄로 감싼 값은 이어 붙여 푼다.
 *   바꿔 쓸 때도 풀어서 바꾸고 다시 base64 로 적는다(감싼 값은 같은 폭으로 다시 감싼다).
 *   주소 철자: jdbc:postgresql://H:P, postgres(ql)://user@H:P, host=H port=P, 그리고 PGHOST·DB_HOST 처럼 호스트만 따로 둔 값.
 *   호스트를 따로 둔 매니페스트에서는 PGPORT·DB_PORT 같은 포트 값도 로컬 포트로 바꾼다.
 * 보지 않는 범위: 이미지 안에 구워진 설정, 클러스터에 이미 있는 Secret, 일부러 숨긴 값(큰따옴표 안 \ 줄 이음, \x2e 이스케이프,
 *   앞자리 0 옥텟, 정수·16진수 IP, *.nip.io 처럼 IP 를 품거나 운영 DB 를 가리키는 다른 DNS 이름). 그런 이름은 --prod-db 로 더한다.
 *   디렉터리를 넘기면 *.local.* 파일(실제 비밀값을 담는 파일, git 이 무시한다)은 건너뛴다. 파일로 직접 넘기면 본다.
 */
import { createRequire } from 'node:module';
import { fileURLToPath } from 'node:url';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';

/* 운영 DB 와 운영 도메인. 이미 k8s/02-configmaps.yaml 에 공개된 값이다 */
export const PROD_DBS = [{ host: '182.224.140.98', ports: [15432] }];
export const PROD_DOMAINS = ['zemnnni.com'];
export const LOCAL_DB = { host: 'host.docker.internal', port: 55432 };
export const LOCAL_DOMAIN = 'localhost';

const esc = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
const hostRe = (host) => new RegExp(`(?<![A-Za-z0-9.-])${esc(host)}(?![0-9A-Za-z-]|\\.[0-9A-Za-z])`, 'gi');
const domainRe = (domain) => new RegExp(`(?<![A-Za-z0-9-])((?:[A-Za-z0-9*-]+\\.)*)${esc(domain)}\\.?(?![A-Za-z0-9-]|\\.[A-Za-z0-9])`, 'gi');
const PORT_KEY = /(PG|DB|DATABASE|POSTGRES|DATASOURCE)[A-Z_]*PORT\b/i;
const B64_TOKEN = /(?<![A-Za-z0-9+/=])[A-Za-z0-9+/]{8,}={0,2}(?![A-Za-z0-9+/=])/g;

export function config({ prodDbs = PROD_DBS, prodDomains = PROD_DOMAINS, localDb = LOCAL_DB, localDomain = LOCAL_DOMAIN } = {}) {
  return { prodDbs, prodDomains, localDb, localDomain };
}

/* 한 문자열에서 걸리는 것을 찾는다. [{ what, match }] */
export function findProd(text, cfg = config()) {
  const hits = [];
  for (const db of cfg.prodDbs) for (const m of text.matchAll(hostRe(db.host))) hits.push({ what: '운영 DB', match: m[0] });
  for (const d of cfg.prodDomains) for (const m of text.matchAll(domainRe(d))) hits.push({ what: '운영 도메인', match: m[0] });
  return hits;
}

function rewriteText(text, cfg) {
  let out = text;
  const local = cfg.localDb;
  for (const db of cfg.prodDbs) {
    const h = esc(db.host);
    for (const p of db.ports) {
      out = out.replace(new RegExp(`(?<![A-Za-z0-9.-])${h}:${p}(?![0-9])`, 'gi'), `${local.host}:${local.port}`);
      out = out.replace(new RegExp(`(\\bhost\\s*=\\s*['"]?)${h}(['"]?(?:\\s+[a-z_]+\\s*=\\s*\\S+)*?\\s+port\\s*=\\s*['"]?)${p}(?![0-9])`, 'gi'), `$1${local.host}$2${local.port}`);
    }
    out = out.replace(hostRe(db.host), local.host);
  }
  for (const d of cfg.prodDomains) out = out.replace(domainRe(d), (_, sub) => `${sub}${cfg.localDomain}`);
  return out;
}

/* base64 로 보이는 토큰을 풀어 사람이 읽는 글자면 돌려준다 */
function decodeB64(token) {
  if (token.replace(/=+$/, '').length % 4 === 1) return null;
  const buf = Buffer.from(token, 'base64');
  if (!buf.length || buf.toString('base64').replace(/=+$/, '') !== token.replace(/=+$/, '')) return null;
  const s = buf.toString('utf8');
  if (/[\u0000-\u0008\u000e-\u001f�]/.test(s)) return null;
  return s;
}

/*
 * 여러 줄로 감싼 base64 값(base64 명령의 76자 줄바꿈 모양)을 찾는다. k8s 는 줄바꿈을 무시하고 풀기 때문에 줄을 이어 붙여 본다.
 *   KEY: |            KEY: >-           KEY: QUJD...
 *     QUJD...           QUJD...           QUJD...
 * 키 줄보다 깊게 들여 쓴 줄이 모두 base64 글자일 때만 하나의 값으로 본다. 돌려주는 값: [{ start, end, head, inline, rows, token }]
 *   start 는 키 줄, end 는 마지막 이어진 줄(포함), rows 는 이어진 줄 [{ i, indent, text }]
 */
const B64_ROW = /^(\s*)([A-Za-z0-9+/]+={0,2})\s*$/;
function wrappedB64Blocks(lines) {
  const blocks = [];
  for (let i = 0; i < lines.length; i++) {
    const m = stripComment(lines[i]).match(/^(\s*(?:-\s+)?)([A-Za-z0-9_.\-/]+:[ \t]*(?:[|>][-+]?[ \t]*)?)([A-Za-z0-9+/]*={0,2})\s*$/);
    if (!m) continue;
    const keyIndent = lines[i].match(/^\s*/)[0].length;
    const rows = [];
    let j = i + 1;
    let ok = true;
    for (; j < lines.length; j++) {
      const body = stripComment(lines[j]);
      if (!body.trim()) { if (lines[j].trim()) break; continue; }
      const indent = body.match(/^\s*/)[0].length;
      if (indent <= keyIndent) break;
      const r = body.match(B64_ROW);
      if (!r) { ok = false; break; }
      rows.push({ i: j, indent: r[1], text: r[2] });
    }
    if (!ok || !rows.length) continue;
    blocks.push({ start: i, end: rows[rows.length - 1].i, head: m[1] + m[2], inline: m[3], rows, token: m[3] + rows.map((r) => r.text).join('') });
    i = rows[rows.length - 1].i;
  }
  return blocks;
}

/* 따옴표 안의 # 는 두고 주석만 떼어 낸다 */
function stripComment(line) {
  let q = null;
  for (let i = 0; i < line.length; i++) {
    const c = line[i];
    if (q) { if (c === q) q = null; continue; }
    if (c === '"' || c === "'") q = c;
    else if (c === '#' && (i === 0 || /\s/.test(line[i - 1]))) return line.slice(0, i);
  }
  return line;
}

/*
 * 매니페스트 글 하나를 검사한다. 문서(---)마다 kind 와 metadata.name 을 기억해 걸린 자리를 알려 준다.
 * 돌려주는 값: [{ line, kind, name, key, what, match, encoded }]
 */
export function scanManifest(text, cfg = config()) {
  const findings = [];
  let doc = { kind: '?', name: '?' };
  let envName = null;
  const lines = text.split(/\r?\n/);
  const blockAt = new Map(wrappedB64Blocks(lines).map((b) => [b.start, b]));
  lines.forEach((raw, i) => {
    if (/^---/.test(raw)) { doc = { kind: '?', name: '?' }; envName = null; return; }
    const line = stripComment(raw);
    if (!line.trim()) return;
    const kind = line.match(/^kind:\s*["']?([A-Za-z]+)/);
    if (kind) doc.kind = kind[1];
    const name = line.match(/^ {2}name:\s*["']?([^"'\s]+)/);
    if (name && doc.name === '?') doc.name = name[1];
    const listName = line.match(/^\s*-\s+name:\s*["']?([^"'\s]+)/);
    if (listName) envName = listName[1];
    const kv = line.match(/^\s*(?:-\s+)?([A-Za-z0-9_.\-/]+):\s/);
    const key = kv ? (kv[1] === 'value' && envName ? envName : kv[1]) : (/^\s*-\s/.test(line) ? '(목록)' : envName || '');
    const where = { line: i + 1, kind: doc.kind, name: doc.name, key };
    for (const h of findProd(line, cfg)) findings.push({ ...where, ...h, encoded: false });
    for (const m of line.matchAll(B64_TOKEN)) {
      const plain = decodeB64(m[0]);
      if (plain === null) continue;
      for (const h of findProd(plain, cfg)) findings.push({ ...where, ...h, encoded: true });
    }
    const block = blockAt.get(i);
    const plain = block && decodeB64(block.token);
    if (plain) for (const h of findProd(plain, cfg)) findings.push({ ...where, ...h, encoded: true });
  });
  return findings;
}

/* 운영 값을 로컬 값으로 바꾼 글을 돌려준다. base64 값은 풀어서 바꾸고 다시 적는다 */
export function rewriteManifest(text, cfg = config()) {
  const docs = text.split(/(^---.*$)/m);
  return docs.map((part) => {
    if (/^---/.test(part)) return part;
    const lines = part.split('\n');
    const blocks = wrappedB64Blocks(lines).map((b) => ({ ...b, plain: decodeB64(b.token) })).filter((b) => b.plain !== null);
    const hadDb = cfg.prodDbs.some((db) => {
      if (hostRe(db.host).test(part)) return true;
      if (blocks.some((b) => hostRe(db.host).test(b.plain))) return true;
      return [...part.matchAll(B64_TOKEN)].some((m) => { const s = decodeB64(m[0]); return s !== null && hostRe(db.host).test(s); });
    });
    const prodPorts = new Set(cfg.prodDbs.flatMap((db) => db.ports.map(String)));
    const wrapped = new Map(blocks.filter((b) => findProd(b.plain, cfg).length).map((b) => [b.start, rewrapB64(b, Buffer.from(rewriteText(b.plain, cfg), 'utf8').toString('base64'))]));
    let envName = null;
    return lines.flatMap((raw, i) => {
      if (wrapped.has(i)) return wrapped.get(i);
      if ([...wrapped.keys()].some((s) => s < i && i <= blocks.find((b) => b.start === s).end)) return [];
      const body = stripComment(raw);
      const listName = body.match(/^\s*-\s+name:\s*["']?([^"'\s]+)/);
      if (listName) envName = listName[1];
      let line = body.replace(B64_TOKEN, (tok) => {
        const plain = decodeB64(tok);
        if (plain === null || !findProd(plain, cfg).length) return tok;
        return Buffer.from(rewriteText(plain, cfg), 'utf8').toString('base64');
      });
      line = rewriteText(line, cfg);
      if (hadDb) {
        const kv = line.match(/^(\s*(?:-\s+)?)([A-Za-z0-9_.\-]+)(:\s*["']?)(\d+)(["']?\s*)$/);
        const key = kv && (kv[2] === 'value' ? envName : kv[2]);
        if (kv && key && PORT_KEY.test(key) && prodPorts.has(kv[4])) line = `${kv[1]}${kv[2]}${kv[3]}${cfg.localDb.port}${kv[5]}`;
      }
      return [line + raw.slice(body.length)];
    }).join('\n');
  }).join('');
}

/* 바꿔 쓴 base64 를 원래 값과 같은 모양(키 줄의 글자 수, 이어진 줄의 들여쓰기와 폭)으로 다시 감싼다 */
function rewrapB64(block, token) {
  const out = [];
  let rest = token;
  if (block.inline) { out.push(block.head + rest.slice(0, block.inline.length)); rest = rest.slice(block.inline.length); }
  else out.push(block.head.replace(/\s+$/, ''));
  const width = Math.max(4, block.rows[0].text.length);
  const indent = block.rows[0].indent;
  while (rest) { out.push(indent + rest.slice(0, width)); rest = rest.slice(width); }
  return out;
}

function parseHostPort(v, defPort) {
  const m = v.match(/^(.+?)(?::(\d+))?$/);
  return { host: m[1], port: m[2] ? Number(m[2]) : defPort };
}

function collectFiles(args) {
  const files = [];
  const skipped = [];
  for (const a of args) {
    if (a === '-') { files.push('-'); continue; }
    if (fs.statSync(a).isDirectory()) {
      for (const f of fs.readdirSync(a).sort()) {
        if (!/\.(ya?ml|json)$/i.test(f)) continue;
        if (/\.local\./i.test(f)) { skipped.push(path.join(a, f)); continue; }
        files.push(path.join(a, f));
      }
    } else files.push(a);
  }
  return { files, skipped };
}

const readInput = (f) => (f === '-' ? fs.readFileSync(0, 'utf8') : fs.readFileSync(f, 'utf8'));

function report(file, findings) {
  for (const f of findings) {
    const enc = f.encoded ? ' (base64 값을 풀어서 찾음)' : '';
    console.log(`  ✗ ${file}:${f.line} ${f.kind}/${f.name} ${f.key}: ${f.what} ${f.match}${enc}`);
  }
}

function repoRoot() {
  return path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
}

function insideRepo(dir) {
  const rel = path.relative(repoRoot(), path.resolve(dir));
  return !rel.startsWith('..') && !path.isAbsolute(rel);
}

function main(argv) {
  const opts = { rewrite: false, out: null, prodDbs: [...PROD_DBS], prodDomains: [...PROD_DOMAINS], localDb: { ...LOCAL_DB }, localDomain: LOCAL_DOMAIN };
  const inputs = [];
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === '--rewrite') opts.rewrite = true;
    else if (a === '--out') opts.out = argv[++i];
    else if (a === '--local-db') opts.localDb = parseHostPort(argv[++i], LOCAL_DB.port);
    else if (a === '--local-domain') opts.localDomain = argv[++i];
    else if (a === '--prod-db') { const hp = parseHostPort(argv[++i], null); opts.prodDbs.push({ host: hp.host, ports: hp.port ? [hp.port] : [] }); }
    else if (a === '--prod-domain') opts.prodDomains.push(argv[++i]);
    else if (a.startsWith('--')) { console.error(`모르는 옵션: ${a}`); return 2; }
    else inputs.push(a);
  }
  if (!inputs.length) { console.error('사용법: node scripts/k8s-local-guard.mjs [--rewrite] [--out dir] <매니페스트 파일·폴더 | ->'); return 2; }
  const cfg = config(opts);
  const { files, skipped } = collectFiles(inputs);
  for (const s of skipped) console.log(`  - 건너뜀(로컬 비밀값 파일): ${s}`);

  if (!opts.rewrite) {
    let total = 0;
    for (const f of files) {
      const found = scanManifest(readInput(f), cfg);
      report(f === '-' ? '<stdin>' : f, found);
      total += found.length;
    }
    if (total) {
      console.log(`✗ 운영 값 ${total}곳. 이대로 로컬 클러스터에 올리면 운영 DB·운영 도메인으로 연결할 수 있다. --rewrite 로 바꿔 쓴 매니페스트를 올린다`);
      return 1;
    }
    console.log(`✓ k8s-local-guard: 매니페스트 ${files.length}개에 운영 DB·운영 도메인 없음`);
    return 0;
  }

  const out = opts.out || fs.mkdtempSync(path.join(os.tmpdir(), 'myworld-k8s-local-'));
  if (insideRepo(out)) { console.error(`✗ --out 이 저장소 안이다: ${out}. 바꿔 쓴 매니페스트는 저장소 밖에 둔다`); return 2; }
  fs.mkdirSync(out, { recursive: true });
  let left = 0;
  const used = new Set();
  files.forEach((f, i) => {
    const before = readInput(f);
    const after = rewriteManifest(before, cfg);
    const base = f === '-' ? 'stdin.yaml' : path.basename(f);
    const name = used.has(base) ? `${i}-${base}` : base;
    used.add(name);
    const target = path.join(out, name);
    fs.writeFileSync(target, after);
    const changed = before === after ? '' : ' (바꿈)';
    const found = scanManifest(after, cfg);
    report(target, found);
    left += found.length;
    console.log(`  ${found.length ? '✗' : '✓'} ${f === '-' ? '<stdin>' : f} → ${target}${changed}`);
  });
  if (left) { console.log(`✗ 바꿔 쓴 뒤에도 운영 값 ${left}곳이 남았다`); return 1; }
  console.log(`✓ k8s-local-guard: 바꿔 쓴 매니페스트가 가드를 통과했다 (로컬 DB ${cfg.localDb.host}:${cfg.localDb.port}, 도메인 *.${cfg.localDomain})`);
  console.log(out);
  return 0;
}

function selfTest() {
  const require = createRequire(import.meta.url);
  const assert = require('node:assert/strict');
  /* 운영 값 대신 지어낸 값만 쓴다: 문서용 IP 192.0.2.10, .invalid 도메인 */
  const cfg = config({
    prodDbs: [{ host: '192.0.2.10', ports: [25432] }],
    prodDomains: ['prod-guard.invalid'],
    localDb: { host: 'host.docker.internal', port: 55432 },
    localDomain: 'localhost',
  });
  const b64 = (s) => Buffer.from(s).toString('base64');

  const has = (text) => findProd(text, cfg).length > 0;
  for (const s of [
    'jdbc:postgresql://192.0.2.10:25432/myworld_auth',
    'postgres://192.0.2.10:25432/myworld_blog',
    'postgresql://user@192.0.2.10:25432/db?sslmode=disable',
    'host=192.0.2.10 port=25432 dbname=x',
    '192.0.2.10',
    'https://api.prod-guard.invalid',
    'https://*.prod-guard.invalid',
    'PROD-GUARD.INVALID.',
  ]) assert.ok(has(s), `놓쳤다: ${s}`);
  for (const s of ['192.0.2.100', '10.192.0.2.10', '192.0.2.10.5', 'notprod-guard.invalid', 'prod-guard.invalid.example.org', 'host.docker.internal:55432'])
    assert.ok(!has(s), `잘못 걸었다: ${s}`);
  console.log('  ✓ 주소 판별 (jdbc, postgres://, host=, 호스트만, 도메인, 비슷한 주소는 통과)');

  const manifest = [
    'apiVersion: v1',
    'kind: ConfigMap',
    'metadata:',
    '  name: demo-config',
    '  # 주석의 api.prod-guard.invalid 는 세지 않는다',
    'data:',
    '  SPRING_DATASOURCE_URL: "jdbc:postgresql://192.0.2.10:25432/myworld_auth"',
    '  DB_URL: "postgres://192.0.2.10:25432/myworld_plan"',
    '  PG_DSN: "host=192.0.2.10 port=25432 dbname=myworld_blog"',
    '  CORS_ALLOWED_ORIGIN_PATTERNS: "https://*.prod-guard.invalid"',
    '---',
    'apiVersion: v1',
    'kind: Secret',
    'metadata:',
    '  name: demo-secret',
    'data:',
    `  DB_URL: ${b64('postgres://192.0.2.10:25432/myworld_yuunnmy')}`,
    `  DB_PASSWORD: ${b64('not-a-real-password')}`,
    'stringData:',
    '  PUBLIC_URL: https://api.prod-guard.invalid/files',
    '---',
    'apiVersion: apps/v1',
    'kind: Deployment',
    'metadata:',
    '  name: demo-backend',
    'spec:',
    '  template:',
    '    spec:',
    '      containers:',
    '        - name: app',
    '          args: ["--db", "192.0.2.10:25432"]',
    '          env:',
    '            - name: PGHOST',
    '              value: "192.0.2.10"',
    '            - name: PGPORT',
    '              value: "25432"',
    '            - name: DB_HOST',
    '              value: 192.0.2.10',
    '            - name: FRONTEND_URL',
    '              value: "https://portfolio.prod-guard.invalid/login"',
    '            - name: REDIS_HOST',
    '              value: "myworld-redis-service"',
    '',
  ].join('\n');

  const found = scanManifest(manifest, cfg);
  const at = (kind, key) => found.some((f) => f.kind === kind && f.key === key);
  for (const [kind, key] of [
    ['ConfigMap', 'SPRING_DATASOURCE_URL'], ['ConfigMap', 'DB_URL'], ['ConfigMap', 'PG_DSN'], ['ConfigMap', 'CORS_ALLOWED_ORIGIN_PATTERNS'],
    ['Secret', 'DB_URL'], ['Secret', 'PUBLIC_URL'],
    ['Deployment', 'args'], ['Deployment', 'PGHOST'], ['Deployment', 'DB_HOST'], ['Deployment', 'FRONTEND_URL'],
  ]) assert.ok(at(kind, key), `${kind} ${key} 를 놓쳤다`);
  assert.ok(found.some((f) => f.kind === 'Secret' && f.key === 'DB_URL' && f.encoded), 'base64 Secret 값을 풀어 보지 않았다');
  assert.ok(!found.some((f) => f.line === 5), '주석까지 셌다');
  assert.ok(!found.some((f) => f.key === 'REDIS_HOST' || f.key === 'DB_PASSWORD'), '관계없는 값을 걸었다');
  assert.equal(found.find((f) => f.key === 'PGHOST').name, 'demo-backend');
  console.log(`  ✓ 매니페스트 검사 (${found.length}곳, ConfigMap·Secret base64·stringData·env·args, 주석 제외)`);

  const out = rewriteManifest(manifest, cfg);
  assert.deepEqual(scanManifest(out, cfg), [], '바꿔 쓴 뒤에도 운영 값이 남았다');
  for (const s of [
    'jdbc:postgresql://host.docker.internal:55432/myworld_auth',
    'postgres://host.docker.internal:55432/myworld_plan',
    'host=host.docker.internal port=55432 dbname=myworld_blog',
    'https://*.localhost',
    'https://portfolio.localhost/login',
    `DB_URL: ${b64('postgres://host.docker.internal:55432/myworld_yuunnmy')}`,
    `DB_PASSWORD: ${b64('not-a-real-password')}`,
    '"--db", "host.docker.internal:55432"',
    '# 주석의 api.prod-guard.invalid',
  ]) assert.ok(out.includes(s), `바꿔 쓰기 결과에 없다: ${s}`);
  assert.match(out, /name: PGPORT\n\s+value: "55432"/, '따로 둔 DB 포트를 바꾸지 않았다');
  assert.match(out, /name: DB_HOST\n\s+value: host\.docker\.internal/, '따로 둔 DB 호스트를 바꾸지 않았다');
  assert.ok(out.includes('value: "myworld-redis-service"'), '관계없는 값을 바꿨다');
  assert.equal(rewriteManifest(out, cfg), out, '두 번 바꿔 쓰면 달라진다');
  assert.equal(rewriteManifest('kind: ConfigMap\ndata:\n  REDIS_PORT: "25432"\n', cfg), 'kind: ConfigMap\ndata:\n  REDIS_PORT: "25432"\n', 'DB 와 관계없는 포트를 바꿨다');
  console.log('  ✓ 바꿔 쓰기 (DB 주소·따로 둔 호스트와 포트·base64 Secret·도메인, 다시 검사하면 0곳)');

  /* 여러 줄로 감싼 base64: base64 명령 기본 출력(76자)과, 호스트가 줄 경계에 걸리도록 자른 폭 */
  const longUrl = 'postgresql://192.0.2.10:25432/myworld_yuunnmy?sslmode=disable&applicationName=guard-self-test';
  const wrap = (str, w) => str.match(new RegExp(`.{1,${w}}`, 'g'));
  for (const width of [76, 10, 18, 22, 26, 30]) {
    const chunks = wrap(b64(longUrl), width);
    for (const [label, head, body] of [
      ['|', '  DB_URL: |', chunks],
      ['>-', '  DB_URL: >-', chunks],
      ['키 줄에서 시작', `  DB_URL: ${chunks[0]}`, chunks.slice(1)],
    ]) {
      const secret = ['apiVersion: v1', 'kind: Secret', 'metadata:', '  name: wrapped-secret', 'data:', head, ...body.map((c) => `    ${c}`), `  DB_PASSWORD: ${b64('not-a-real-password')}`, ''].join('\n');
      const hits = scanManifest(secret, cfg);
      assert.ok(hits.some((h) => h.key === 'DB_URL' && h.encoded && h.line === 6), `감싼 base64 를 놓쳤다 (폭 ${width}, ${label})`);
      const fixed = rewriteManifest(secret, cfg);
      assert.deepEqual(scanManifest(fixed, cfg), [], `감싼 base64 를 바꿔 쓴 뒤에도 남았다 (폭 ${width}, ${label})`);
      const lines = fixed.split('\n');
      const start = lines.findIndex((l) => l.startsWith('  DB_URL:'));
      const end = lines.findIndex((l) => l.startsWith('  DB_PASSWORD:'));
      const token = (lines[start].replace(/^ {2}DB_URL:\s*(?:[|>]-?)?\s*/, '') + lines.slice(start + 1, end).map((l) => l.trim()).join(''));
      assert.equal(Buffer.from(token, 'base64').toString('utf8'), longUrl.replace('192.0.2.10:25432', 'host.docker.internal:55432'), `감싼 base64 를 잘못 바꿔 썼다 (폭 ${width}, ${label})`);
      assert.ok(lines.slice(start + 1, end).every((l) => /^ {4}[A-Za-z0-9+/=]+$/.test(l) && l.length - 4 <= Math.max(width, 4)), `감싼 모양을 지키지 않았다 (폭 ${width}, ${label})`);
      assert.equal(rewriteManifest(fixed, cfg), fixed, '감싼 base64 를 두 번 바꿔 쓰면 달라진다');
    }
  }
  const plainBlock = 'kind: ConfigMap\ndata:\n  note: |\n    hello\n    world\n';
  assert.deepEqual(scanManifest(plainBlock, cfg), [], '평범한 글 블록을 잘못 걸었다');
  assert.equal(rewriteManifest(plainBlock, cfg), plainBlock, '평범한 글 블록을 바꿨다');
  console.log('  ✓ 여러 줄로 감싼 base64 Secret (폭 76·10·18·22·26·30, |·>-·키 줄에서 시작, 이어 붙여 풀고 같은 모양으로 다시 감쌈)');

  assert.ok(insideRepo(path.join(repoRoot(), '.dev', 'k8s')), '저장소 안 폴더를 막지 않는다');
  assert.ok(!insideRepo(os.tmpdir()), '임시 폴더를 저장소 안으로 봤다');
  console.log('  ✓ 바꿔 쓴 결과는 저장소 밖에만 쓴다');

  /* 기본 목록이 저장소의 운영 ConfigMap 을 실제로 잡는지 본다. 파일만 읽고 어디에도 연결하지 않는다 */
  assert.ok(PROD_DBS.length > 0 && PROD_DOMAINS.length > 0, '운영 DB·운영 도메인 기본 목록이 비었다');
  const prodHits = scanManifest(fs.readFileSync(path.join(repoRoot(), 'k8s', '02-configmaps.yaml'), 'utf8'));
  assert.ok(prodHits.some((h) => h.what === '운영 DB'), '기본 목록이 k8s/02-configmaps.yaml 의 운영 DB 를 잡지 못한다');
  assert.ok(prodHits.some((h) => h.what === '운영 도메인'), '기본 목록이 k8s/02-configmaps.yaml 의 운영 도메인을 잡지 못한다');
  console.log('  ✓ 기본 목록이 k8s/02-configmaps.yaml 의 운영 DB·도메인을 잡는다');
  console.log('✓ k8s-local-guard 자체 검사 통과');
  return 0;
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const args = process.argv.slice(2);
  process.exitCode = args[0] === '--self-test' ? selfTest() : main(args);
}
