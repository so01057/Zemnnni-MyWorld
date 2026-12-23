#!/usr/bin/env node
/*
 * 라벨 이벤트로 다시 뜬 verify job 이 같은 커밋을 처음부터 다시 검증할지 정한다 (.github/workflows/verify.yml).
 *
 *   node scripts/verify-reuse.mjs    GITHUB_OUTPUT 에 reuse=true|false 를 쓰고 이유를 찍는다. 늘 0 으로 끝난다
 *
 * reuse=true 는 아래가 모두 맞을 때뿐이다. 하나라도 아니거나 확인하지 못하면 false(처음부터 다시 검증)다.
 *   1. 이벤트가 pull_request 의 labeled 다.
 *   2. 이 워크플로의 다른 실행 가운데, 같은 head SHA 로 verify job 이 success 로 끝났고
 *      'verified-base-<main SHA 40자>' 아티팩트를 남긴 실행이 있다. 그 아티팩트는 verify:full 이 통과한 실행만 남긴다.
 *      취소됨·실패·진행 중인 실행, 검증을 건너뛴(재사용한) 실행은 근거가 되지 못한다.
 *   3. 그때 검증한 main 이 지금 main 의 조상이다(다른 base 브랜치로 검증한 실행은 근거가 아니다).
 *   4. 그때 검증한 main 부터 지금 main 까지 들어온 변경이 이 PR이 고른 단위나 공통에 닿지 않는다(scripts/verify-scope.mjs 규칙).
 *      옮기거나 지운 파일은 옛 경로의 단위도 바뀐 것으로 본다.
 * job 을 건너뛰지 않고 이 판정으로 뒤 단계만 줄인다. GitHub 는 건너뛴 필수 check 를 통과로 치기 때문이다.
 * reuse=true 여도 lint 는 지금 merge 결과로 다시 돈다.
 *
 * 읽는 것: GITHUB_EVENT_NAME, GITHUB_EVENT_PATH, GITHUB_REPOSITORY, GITHUB_RUN_ID, GITHUB_API_URL, GH_TOKEN(actions: read), WORKFLOW_FILE.
 */
import { appendFileSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { changedSince, git, repoLayout, selectScope } from './verify-scope.mjs';

const MARKER = /^verified-base-([0-9a-f]{40})$/;
export const markerName = (baseSha) => `verified-base-${baseSha}`;

/*
 * 실행 목록 → 근거로 쓸 실행 { runId, base } 또는 null.
 * runs: [{ id, event, headSha, verify: 'success'|'failure'|'cancelled'|null, artifacts: [이름] }] (최신 먼저)
 */
export function findVerified(runs, { headSha, currentRunId }) {
  for (const run of runs) {
    if (String(run.id) === String(currentRunId)) continue;
    if (run.event !== 'pull_request' || run.headSha !== headSha) continue;
    if (run.verify !== 'success') continue;
    const base = run.artifacts.map((name) => name.match(MARKER)?.[1]).find(Boolean);
    if (base) return { runId: run.id, base };
  }
  return null;
}

/* main 에 들어온 변경(main)이 PR이 고른 단위(pr)나 공통에 닿으면 그 이유, 아니면 null. 둘 다 selectScope 결과 */
export function overlap(pr, main) {
  if (main.all) return `main 에 전부 도는 변경이 들어왔다 (${main.reasons[0]})`;
  for (const key of ['java', 'go', 'web']) {
    if (main[key].all) return `main 에서 ${key} 공통이 바뀌었다`;
    const shared = main[key].names.filter((n) => pr.all || pr[key].all || pr[key].names.includes(n));
    if (shared.length) return `main 에서 이 PR이 고른 ${key} 단위가 바뀌었다 (${shared.join(', ')})`;
  }
  if (main.smoke || main.screens) return 'main 에서 스모크·화면 e2e 스크립트가 바뀌었다';
  if (main.python && (pr.all || pr.python)) return 'main 에서 이 PR이 고른 오토 포스팅 앱이 바뀌었다';
  return null;
}

/*
 * 판정 → { reuse, reason }.
 * input: { eventName, action, headSha, currentRunId, runs, mergeHead, currentBase, isAncestor, scopes }
 *   runs 가 null 이면 조회 실패. mergeHead·currentBase 는 지금 checkout 한 merge 커밋의 둘째·첫째 부모.
 *   isAncestor(verifiedBase) → 그 커밋이 currentBase 의 조상(또는 같은 커밋)이면 true
 *   scopes(verifiedBase) → { pr, main } 또는 null(계산 실패)
 */
export function decide(input) {
  const no = (reason) => ({ reuse: false, reason });
  if (input.eventName !== 'pull_request' || input.action !== 'labeled') return no('라벨 이벤트가 아니다');
  if (!input.headSha) return no('head SHA 를 읽지 못했다');
  if (!input.runs) return no('앞선 실행을 조회하지 못했다');
  const found = findVerified(input.runs, input);
  if (!found) return no('같은 head SHA 로 verify 가 통과한 앞선 실행이 없다(없음·취소됨·실패·진행 중)');
  if (!input.currentBase || input.mergeHead !== input.headSha) return no('checkout 한 커밋이 이 PR head 의 merge 커밋이 아니다');
  if (!input.isAncestor?.(found.base)) return no(`앞선 실행 ${found.runId} 이 검증한 ${found.base.slice(0, 9)} 가 지금 main 의 조상이 아니다`);
  const scopes = input.scopes(found.base);
  if (!scopes) return no('그 뒤 main 에 들어온 변경을 읽지 못했다');
  const why = overlap(scopes.pr, scopes.main);
  if (why) return no(`${why}. 앞선 실행 ${found.runId} 은 main ${found.base.slice(0, 9)} 로 검증했다`);
  return { reuse: true, reason: `실행 ${found.runId} 이 같은 head SHA 를 main ${found.base.slice(0, 9)} 로 검증해 통과했고, 그 뒤 main 변경은 이 PR이 고른 단위나 공통에 닿지 않는다` };
}

async function api(path) {
  const base = process.env.GITHUB_API_URL || 'https://api.github.com';
  const res = await fetch(`${base}/repos/${process.env.GITHUB_REPOSITORY}/${path}`, {
    headers: { authorization: `Bearer ${process.env.GH_TOKEN}`, accept: 'application/vnd.github+json', 'x-github-api-version': '2022-11-28' },
    signal: AbortSignal.timeout(20000),
  });
  if (!res.ok) throw new Error(`GET ${path} → ${res.status}`);
  return res.json();
}

/* 같은 head SHA 의 이 워크플로 실행과 verify job 결과, 아티팩트 이름 */
async function fetchRuns(headSha) {
  const workflow = process.env.WORKFLOW_FILE || 'verify.yml';
  const { workflow_runs: list } = await api(`actions/workflows/${workflow}/runs?head_sha=${headSha}&per_page=100`);
  const runs = [];
  for (const run of list) {
    if (String(run.id) === String(process.env.GITHUB_RUN_ID) || run.status !== 'completed') continue;
    const { jobs } = await api(`actions/runs/${run.id}/jobs?per_page=100`);
    const verify = jobs.find((j) => j.name === 'verify')?.conclusion ?? null;
    let artifacts = [];
    if (verify === 'success') {
      const got = await api(`actions/runs/${run.id}/artifacts?per_page=100`);
      artifacts = got.artifacts.filter((a) => !a.expired).map((a) => a.name);
    }
    runs.push({ id: run.id, event: run.event, headSha: run.head_sha, verify, artifacts });
  }
  return runs;
}

async function main() {
  const eventName = process.env.GITHUB_EVENT_NAME;
  let event = {};
  try { event = JSON.parse(readFileSync(process.env.GITHUB_EVENT_PATH, 'utf8')); } catch { /* 이벤트 내용 없음 */ }
  const headSha = event.pull_request?.head?.sha;
  const input = { eventName, action: event.action, headSha, currentRunId: process.env.GITHUB_RUN_ID, runs: null, isAncestor: () => false, scopes: () => null };
  if (eventName === 'pull_request' && event.action === 'labeled' && headSha) {
    try { input.runs = await fetchRuns(headSha); } catch (e) { console.log(`  조회 오류: ${e.message}`); }
    try {
      input.currentBase = git('rev-parse', 'HEAD^1');
      input.mergeHead = git('rev-parse', 'HEAD^2');
    } catch { /* merge 커밋이 아니다 */ }
    input.isAncestor = (verifiedBase) => {
      try { git('merge-base', '--is-ancestor', verifiedBase, input.currentBase); return true; } catch { return false; }
    };
    input.scopes = (verifiedBase) => {
      const layout = repoLayout();
      const pr = changedSince({ base: input.currentBase, head: 'HEAD' }, {});
      const main = changedSince({ base: verifiedBase, head: input.currentBase }, {});
      return pr && main ? { pr: selectScope(pr.files, layout), main: selectScope(main.files, layout) } : null;
    };
  }
  return decide(input);
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  let result;
  try { result = await main(); } catch (e) { result = { reuse: false, reason: `판정 중 오류: ${e.message}` }; }
  console.log(result.reuse ? `✓ 앞선 검증을 다시 쓴다: ${result.reason}` : `▶ 처음부터 검증한다: ${result.reason}`);
  if (process.env.GITHUB_OUTPUT) appendFileSync(process.env.GITHUB_OUTPUT, `reuse=${result.reuse}\n`);
}
