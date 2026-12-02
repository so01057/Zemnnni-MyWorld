#!/usr/bin/env node
/*
 * zstack lint engine. Language-neutral: file listing, baseline handling, output,
 * and the core rules every project gets: translated docs in sync with their source,
 * and no secrets in the tree.
 * Language rules live in language packs (lint/packs/<language>.mjs in the zstack plugin).
 *
 * Projects keep a vendored copy at scripts/lint/engine.mjs. Do not edit the copy.
 * Update it with /zstack:sync, which compares VERSION below with the installed plugin.
 *
 *   node engine.mjs --stamp <translated.md>...   refresh the source hash in a translation header
 */
import { readFileSync, writeFileSync, existsSync, statSync } from 'node:fs';
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { join, relative, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

export const VERSION = '1.2.0';

const TRANSLATION_HEADER = /^<!-- source: (\S+) sha256:([0-9a-f]{12}) -->/;

export function sourceHash(text) {
  return createHash('sha256').update(text).digest('hex').slice(0, 12);
}

export function createContext(root) {
  const files = execFileSync('git', ['ls-files', '-co', '--exclude-standard'], { cwd: root, encoding: 'utf8' })
    .split('\n')
    .filter(Boolean)
    .filter((f) => !f.includes('node_modules/') && !/(^|\/)dist\//.test(f) && existsSync(join(root, f)));
  const cache = new Map();
  const read = (f) => {
    if (!cache.has(f)) cache.set(f, readFileSync(join(root, f), 'utf8'));
    return cache.get(f);
  };
  return {
    root,
    files,
    read,
    exists: (f) => existsSync(join(root, f)),
    lineOf: (text, index) => text.slice(0, index).split('\n').length,
  };
}

/*
 * A translated doc starts with `<!-- source: <path from repo root> sha256:<12 hex> -->`.
 * The rule fails when the source is gone or changed since the translation was stamped.
 */
export function coreRules(ctx) {
  return [
    ...secretRules(ctx),
    {
      id: 'doc-translation-in-sync',
      message: 'A translated doc is out of date with its source. Update the translation, then run `node <engine> --stamp <file>`.',
      check(push) {
        for (const f of ctx.files.filter((p) => p.endsWith('.md'))) {
          const m = ctx.read(f).match(TRANSLATION_HEADER);
          if (!m) continue;
          if (!ctx.exists(m[1])) push(f, 1, `source ${m[1]} not found`);
          else if (sourceHash(ctx.read(m[1])) !== m[2]) push(f, 1, `source ${m[1]} changed`);
        }
      },
    },
  ];
}

/*
 * Secrets. Findings name the key and never print the value.
 * gitleaks in CI covers commit history; these rules keep secrets out of the tree on every
 * commit, Stop hook, and verify, including the shapes gitleaks misses: defaults such as
 * `${DB_PASSWORD:<value>}` or `process.env.X || 'real'`, and filled-in Kubernetes Secrets.
 */
const BINARY = /\.(png|jpe?g|gif|webp|ico|svg|woff2?|ttf|eot|otf|pdf|zip|gz|tgz|jar|war|class|so|dylib|dll|exe|mp[34]|mov|webm|wasm|keystore)$/i;
const LOCKFILE = /(^|\/)(package-lock\.json|yarn\.lock|pnpm-lock\.yaml|.*\.lock|gradle\.lockfile|go\.sum)$/;
const CONFIG = /(\.ya?ml|\.properties|\.toml|\.ini|\.conf|(^|\/)\.env(\.[\w.-]+)?)$/;
const CODE = /\.(m?[jt]sx?|cjs|java|kt|kts|groovy|gradle|py|rb|go|rs|cs|php|swift|scala|sh|bash|zsh)$/;
const TEST_PATH = /(^|\/)(src\/test|tests?|__tests__)\/|\.(test|spec)\.[^/]+$/;
const PUBLIC_ENV = /^(VITE_|NEXT_PUBLIC_|REACT_APP_|EXPO_PUBLIC_|PUBLIC_)/;
/* Names that hold a secret on their own, after snake_casing: password, client_secret, api_key, ... */
const SECRET_NAME = /(^|_)(pass(word|wd)?|pwd|secret|token|credentials?|(api|app|access|secret|private|master|encryption|service|signing|client|license)_?key)$/;
/* Environment variables also count when they end in _KEY (MEILISEARCH_KEY), unless public. */
const SECRET_ENV = /(^|_)(pass(word|wd)?|pwd|secret|token|credentials?|key)$/;
/* Values that are clearly not real: local-stack defaults, placeholders, references. */
const SAFE_VALUE = /^\s*$|^[<{(].*[>})]$|^\$|^\*+$|^x+$|^(true|false|null|none|nil|undefined|bearer|basic|include|same-origin|omit)$|^[a-z]{1,12}$|local|dev[-_]?only|test|example|sample|placeholder|change[-_]?me|dummy|not[-_]for[-_]prod/i;
const TOKENS = [
  ['private key', /-----BEGIN (?:[A-Z]+ )*PRIVATE KEY-----/],
  ['AWS access key', /\b(?:AKIA|ASIA)[0-9A-Z]{16}\b/],
  ['GitHub token', /\b(?:gh[pousr]_[A-Za-z0-9]{36,}|github_pat_[A-Za-z0-9_]{50,})\b/],
  ['Slack token', /\bxox[abposr]-[A-Za-z0-9-]{10,}/],
  ['Google API key', /\bAIza[0-9A-Za-z_-]{35}\b/],
  ['Anthropic key', /\bsk-ant-[A-Za-z0-9_-]{20,}/],
  ['OpenAI key', /\bsk-(?:proj-)?[A-Za-z0-9_-]{40,}/],
  ['JWT', /\beyJ[\w-]{10,}\.eyJ[\w-]{10,}\.[\w-]{10,}/],
];

function snake(name) {
  return name.replace(/([a-z0-9])([A-Z])/g, '$1_$2').replace(/[-.\s]+/g, '_').toLowerCase();
}

function secretRules(ctx) {
  const textFiles = ctx.files.filter((f) => {
    if (BINARY.test(f) || LOCKFILE.test(f)) return false;
    try {
      return statSync(join(ctx.root, f)).size < 512 * 1024;
    } catch {
      return false;
    }
  });
  const lines = (f) => ctx.read(f).split('\n');
  const isExampleFile = (f) => /(^|[./_-])(example|sample|template)([./_-]|$)/i.test(f);

  return [
    {
      id: 'secret-no-literal',
      message: 'No secret in code, config, or a default value (`${VAR:value}`, `${VAR:-value}`, `|| \'value\'`). Read it from the environment or a secret store and leave the default empty or pointing at the local stack. If it was ever committed, rotate it: deleting it from the file does not remove it from git history.',
      check(push) {
        const nameOk = (name) => (/^[A-Z0-9_]+$/.test(name) ? SECRET_ENV : SECRET_NAME).test(snake(name)) && !PUBLIC_ENV.test(name) && !/public/i.test(name);
        for (const f of textFiles) {
          const test = TEST_PATH.test(f);
          const k8sSecret = /\.ya?ml$/.test(f) && /^kind:\s*Secret\s*$/m.test(ctx.read(f));
          let envName = null;
          lines(f).forEach((text, i) => {
            const hit = (what) => push(f, i + 1, what);
            for (const [label, re] of TOKENS) {
              if (label === 'JWT' && test) continue;
              if (re.test(text)) hit(label);
            }
            const url = text.match(/\b[a-z][a-z0-9+.-]*:\/\/[^\s:@/'"]+:([^\s@/'"]+)@/i);
            if (url && !SAFE_VALUE.test(url[1])) hit('password in URL');
            if (f.endsWith('.md')) return;
            for (const m of text.matchAll(/\$\{([A-Za-z0-9_.]+):-?([^}]*)\}/g)) {
              if (SECRET_ENV.test(snake(m[1])) && !/public/i.test(m[1]) && !SAFE_VALUE.test(m[2])) hit(`default for ${m[1]}`);
            }
            for (const m of text.matchAll(/process\.env\.([A-Za-z0-9_]+)\s*(?:\|\||\?\?)\s*(['"`])([^'"`]*)\2/g)) {
              if (SECRET_ENV.test(snake(m[1])) && !/public/i.test(m[1]) && !SAFE_VALUE.test(m[3])) hit(`default for ${m[1]}`);
            }
            if (CONFIG.test(f) && !isExampleFile(f) && !k8sSecret) {
              /* Kubernetes and compose env lists: `- name: DB_PASSWORD` then `value: "..."`. */
              const value = envName && text.match(/^\s*value:\s*["']?([^"'#\s][^"'#]*?)["']?\s*$/);
              if (value && !SAFE_VALUE.test(value[1])) hit(envName);
              const named = text.match(/^\s*-\s*name:\s*["']?([A-Za-z0-9_]+)["']?\s*$/);
              envName = named && nameOk(named[1]) ? named[1] : null;
              const m = text.match(/^\s*(?:export\s+)?["']?([A-Za-z0-9_.-]+)["']?\s*[:=]\s*["']?([^"'#\s][^"'#]*?)["']?\s*(?:#.*)?$/);
              if (m && m[1] !== 'name' && m[1] !== 'value' && nameOk(m[1]) && !SAFE_VALUE.test(m[2])) hit(m[1]);
            } else if (CODE.test(f) && !test) {
              const m = text.match(/\b([A-Za-z_][A-Za-z0-9_]*)\s*[:=]\s*(['"])([^'"]{4,})\2/);
              if (m && SECRET_NAME.test(snake(m[1])) && !SAFE_VALUE.test(m[3])) hit(m[1]);
            }
          });
        }
      },
    },
    {
      id: 'secret-no-k8s-data',
      message: 'A committed Kubernetes Secret holds values (base64 is not encryption). Commit an empty template such as `secrets.example.yaml` and keep real values out of git: a git-ignored `*.local.yaml` or `kubectl create secret`.',
      check(push) {
        for (const f of textFiles.filter((p) => /\.ya?ml$/.test(p))) {
          let line = 0;
          for (const doc of ctx.read(f).split(/^---\s*$/m)) {
            const docLines = doc.split('\n');
            if (/^kind:\s*Secret\s*$/m.test(doc)) {
              let inData = false;
              docLines.forEach((text, i) => {
                if (/^(data|stringData):\s*$/.test(text)) inData = true;
                else if (/^\S/.test(text)) inData = false;
                const m = inData && text.match(/^\s+([A-Za-z0-9_.-]+):\s*["']?([^"'#\s]*)/);
                if (m && m[2] && !SAFE_VALUE.test(m[2])) push(f, line + i + 1, m[1]);
              });
            }
            line += docLines.length - 1;
          }
        }
      },
    },
    {
      id: 'secret-no-key-files',
      message: 'Keep key files and filled-in .env files out of git: add them to .gitignore and commit an `.example` copy with empty values. An .env file may be committed only if every key is public (VITE_, NEXT_PUBLIC_, REACT_APP_, EXPO_PUBLIC_).',
      check(push) {
        for (const f of ctx.files) {
          const name = f.split('/').pop();
          if (/\.(pem|key|p12|pfx|jks|keystore)$|^id_(rsa|dsa|ecdsa|ed25519)$|^\.?credentials(\.json)?$/i.test(name) && !isExampleFile(f)) {
            push(f, 1, name);
          } else if (/^\.env(\.[\w.-]+)?$/.test(name) && !isExampleFile(f)) {
            const secretKeys = lines(f)
              .map((t) => t.match(/^\s*(?:export\s+)?([A-Za-z0-9_]+)\s*=\s*(.*)$/))
              .filter((m) => m && !PUBLIC_ENV.test(m[1]) && m[2].trim() !== '' && !SAFE_VALUE.test(m[2].replace(/^["']|["']$/g, '')));
            if (secretKeys.length) push(f, 1, secretKeys.map((m) => m[1]).join(', '));
          }
        }
      },
    },
  ];
}

export function run({ root, packs = [], baselinePath = join(root, 'scripts', 'lint-baseline.json'), argv = process.argv }) {
  const ctx = createContext(root);
  const rules = [...coreRules(ctx), ...packs.flatMap((pack) => pack(ctx))];
  const ids = new Set();
  for (const r of rules) {
    if (ids.has(r.id)) throw new Error(`duplicate lint rule id: ${r.id}`);
    ids.add(r.id);
  }

  if (argv.includes('--list')) {
    for (const r of rules) console.log(`${r.id}\n  ${r.message}`);
    return 0;
  }

  const baseline = existsSync(baselinePath) ? JSON.parse(readFileSync(baselinePath, 'utf8')) : {};
  const failures = [];
  let suppressed = 0;
  for (const rule of rules) {
    const hits = [];
    rule.check((file, line, detail) => hits.push({ file, line, detail }));
    const allowed = new Set(baseline[rule.id]?.files ?? []);
    const fresh = hits.filter((h) => !allowed.has(h.file));
    suppressed += hits.length - fresh.length;
    const still = new Set(hits.map((h) => h.file));
    const resolved = [...allowed].filter((f) => !still.has(f));
    if (fresh.length || resolved.length) failures.push({ rule, fresh, resolved });
  }

  if (failures.length === 0) {
    console.log(`✓ lint: ${rules.length} rules passed` + (suppressed ? ` (${suppressed} existing violations allowed by baseline)` : ''));
    return 0;
  }
  const baselineName = relative(root, baselinePath);
  for (const { rule, fresh, resolved } of failures) {
    console.error(`\n✗ [${rule.id}] ${rule.message}`);
    for (const h of fresh) console.error(`  ${h.file}:${h.line}${h.detail ? `  ${h.detail}` : ''}`);
    for (const f of resolved) console.error(`  ${f}  ← fixed. Remove it from "${rule.id}" in ${baselineName}.`);
  }
  console.error('\nRule descriptions: rerun with --list');
  return 1;
}

function stamp(paths) {
  const root = execFileSync('git', ['rev-parse', '--show-toplevel'], { encoding: 'utf8' }).trim();
  for (const p of paths) {
    const file = resolve(p);
    const text = readFileSync(file, 'utf8');
    const m = text.match(TRANSLATION_HEADER);
    if (!m) {
      console.error(`no translation header: ${relative(root, file)}`);
      process.exitCode = 1;
      continue;
    }
    const hash = sourceHash(readFileSync(join(root, m[1]), 'utf8'));
    writeFileSync(file, text.replace(TRANSLATION_HEADER, `<!-- source: ${m[1]} sha256:${hash} -->`));
    console.log(`stamped ${relative(root, file)} ← ${m[1]} ${hash}`);
  }
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const i = process.argv.indexOf('--stamp');
  if (i !== -1) stamp(process.argv.slice(i + 1));
  else console.error('usage: node engine.mjs --stamp <translated.md>...   (run rules through a project runner)');
}
