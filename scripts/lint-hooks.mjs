#!/usr/bin/env node
/*
 * apps/ 전체(ui-common 포함)의 훅 순서 검사. bash scripts/verify.sh lint 가 돌린다. 규칙은 루트 eslint.config.mjs 에 있다.
 *
 *   node scripts/lint-hooks.mjs
 *
 * 먼저 apps/ 아래 폴더마다 틀린 코드를 하나씩 넣어 검사가 그 앱에서 살아 있는지 본다. 앱 목록은 폴더에서 읽는다.
 * 그다음 apps/ 를 검사하고, 저장소에 든(추적 안 된 새 파일 포함) 화면 소스 가운데 검사가 보지 않은 것이 있으면 떨어진다.
 * TypeScript(.ts, .tsx, .mts, .cts)는 읽는 파서가 없어 늘 떨어진다. 쓰려면 검사부터 읽게 만든다.
 * eslint-disable 주석과 하위 폴더의 설정은 듣지 않는다.
 */
import { execFileSync } from 'node:child_process';
import { existsSync, readdirSync } from 'node:fs';
import { dirname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';
import eslintPkg from 'eslint';

const RULE = 'react-hooks/rules-of-hooks';
const PROBE = 'export function A({ off }) { if (off) return null; useRef(0); return null; }\n';
const SOURCE = /\.(?:[cm]?js|jsx|[cm]?ts|tsx)$/i;
const TYPESCRIPT = /\.(?:[cm]?ts|tsx)$/i;

const posix = (p) => p.replace(/\\/g, '/');
const on = (config) => [2, 'error'].includes([config?.rules?.[RULE]].flat()[0]);

/* 저장소에 든 apps/ 아래 화면 소스. 지운 파일은 뺀다 */
export function sourceFiles(root) {
  return execFileSync('git', ['ls-files', '-z', '--cached', '--others', '--exclude-standard', '--', 'apps'], { cwd: root, encoding: 'utf8', maxBuffer: 64 * 1024 * 1024 })
    .split('\0').filter((f) => SOURCE.test(f) && existsSync(join(root, f)));
}

/* 문제 줄의 목록. 비어 있으면 통과 */
export async function checkHooks({ root, config = join(root, 'eslint.config.mjs'), files = sourceFiles(root) }) {
  const ESLint = await eslintPkg.loadESLint({ useFlatConfig: true });
  const eslint = new ESLint({ cwd: root, overrideConfigFile: config, allowInlineConfig: false });
  const apps = readdirSync(join(root, 'apps'), { withFileTypes: true }).filter((e) => e.isDirectory()).map((e) => e.name);
  if (!apps.length) return ['apps/ 아래에 앱이 없다'];

  const dead = [];
  for (const app of apps) {
    for (const name of ['src/HookOrderProbe.jsx', 'src/hookOrderProbe.js']) {
      const filePath = join(root, 'apps', app, name);
      const [result] = await eslint.lintText(PROBE, { filePath });
      if (!result?.messages.some((m) => m.ruleId === RULE && m.severity === 2)) dead.push(`apps/${app}/${name}: 틀린 코드를 잡지 못했다 (eslint.config.mjs)`);
    }
  }
  if (dead.length) return dead;

  const results = await eslint.lintFiles(['apps']);
  const problems = results.flatMap((r) => r.messages.filter((m) => m.severity === 2)
    .map((m) => `${posix(relative(root, r.filePath))}:${m.line ?? 0}:${m.column ?? 0} ${m.message} (${m.ruleId ?? '읽지 못함'})`));
  const seen = new Set(results.map((r) => posix(relative(root, r.filePath))));
  for (const file of files) {
    if (TYPESCRIPT.test(file)) problems.push(`${file}: 훅 검사가 TypeScript 를 읽지 못한다. .js 나 .jsx 로 쓴다`);
    else if (!seen.has(file) || !on(await eslint.calculateConfigForFile(join(root, file)))) problems.push(`${file}: 훅 검사가 보지 않는 화면 소스다 (eslint.config.mjs 의 files, ignores)`);
  }
  if (!problems.length) console.log(`  앱 ${apps.length}개에서 틀린 코드를 잡았고, 화면 소스 ${files.length}개를 검사했다`);
  return problems;
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const problems = await checkHooks({ root: join(dirname(fileURLToPath(import.meta.url)), '..') });
  for (const p of problems) console.error(p);
  if (problems.length) {
    console.error(`✗ 훅 순서 검사 ${problems.length}건`);
    process.exitCode = 1;
  }
}
