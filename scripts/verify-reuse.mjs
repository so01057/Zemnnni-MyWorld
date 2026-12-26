#!/usr/bin/env node
/*
 * 라벨 이벤트로 다시 뜬 실행이 같은 커밋을 처음부터 다시 검증할지 정한다 (.github/workflows/verify.yml 의 verify-plan job).
 * 나뉜 job(verify-units, verify-screens)이 이 판정을 함께 따른다. verify 는 그 결과를 모으는 필수 check 다.
 *
 *   node scripts/verify-reuse.mjs    GITHUB_OUTPUT 에 reuse=true|false 를 쓰고 이유를 찍는다. 늘 0 으로 끝난다
 *
 * "지금 main" 은 워크플로가 방금 fetch 한 origin/<base 브랜치> 의 커밋이다. checkout 한 merge 커밋의 첫 부모가 아니다.
 * GitHub 는 main 이 움직여도 refs/pull/N/merge 를 다시 만들지 않을 때가 있어, 그 첫 부모는 옛 main 일 수 있다.
 * 그래서 워크플로는 이 판정 앞에서 origin/main 에 PR head 를 새로 합친 커밋을 checkout 하고(Merge PR head into current main 단계),
 * 이 스크립트는 HEAD 가 정말 그 커밋인지(첫 부모 = origin/main, 둘째 부모 = PR head)를 다시 확인한다.
 *
 * reuse=true 는 아래가 모두 맞을 때뿐이다. 하나라도 아니거나 확인하지 못하면 false(처음부터 다시 검증)다.
 *   1. 이벤트가 pull_request 의 labeled 다.
 *   2. 이 워크플로의 다른 실행 가운데, 같은 head SHA 로 verify job 이 success 로 끝났고
 *      'verified-base-<main SHA 40자>' 아티팩트를 남긴 실행이 있다. 그 아티팩트는 나뉜 job 이 처음부터 다 돌아 모두 통과한 실행만 남긴다.
 *      취소됨·실패·진행 중인 실행, 검증을 건너뛴(재사용한) 실행은 근거가 되지 못한다.
 *   3. origin/main 을 읽을 수 있고, HEAD 가 origin/main 에 이 PR head 를 합친 커밋이다.
 *   4. 그때 검증한 main 이 지금 main(origin/main)의 조상이다(다른 base 브랜치로 검증한 실행은 근거가 아니다).
 *   5. 그때 검증한 main 부터 지금 main 까지 들어온 변경이 이 PR이 고른 단위나 공통에 닿지 않는다(scripts/verify-scope.mjs 규칙).
 *      옮기거나 지운 파일은 옛 경로의 단위도 바뀐 것으로 본다. 두 커밋의 트리가 다른데 바뀐 파일이 0개로 읽히면 믿지 않는다.
 * reuse=true 면 verify-units 는 lint 만 돌고 verify-screens 는 뜨지 않는다. 필수 check 인 verify 는 그때도 돈다. GitHub 는 건너뛴 필수 check 를 통과로 치기 때문이다.
 * lint 는 지금 merge 결과로 다시 돈다.
 *
 * 읽는 것: GITHUB_EVENT_NAME, GITHUB_EVENT_PATH, GITHUB_REPOSITORY, GITHUB_RUN_ID, GITHUB_API_URL, GH_TOKEN(actions: read), WORKFLOW_FILE,
 *   BASE_REF(기본 main).
 */
import { appendFileSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { changedSince, gitIn, repoLayout, selectScope } from './verify-scope.mjs';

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
  if (main.desktop && (pr.all || pr.desktop)) return 'main 에서 이 PR이 고른 알림 Windows 앱(또는 그 시험이 읽는 알림 화면)이 바뀌었다';
  if (main.python && (pr.all || pr.python)) return 'main 에서 이 PR이 고른 오토 포스팅 앱이 바뀌었다';
  return null;
}

/*
 * 판정 → { reuse, reason }.
 * input: { eventName, action, headSha, currentRunId, runs, currentBase, mergeBase, mergeHead, isAncestor, scopes }
 *   runs 가 null 이면 조회 실패. currentBase 는 지금 main(origin/main 의 커밋, 못 읽으면 null).
 *   mergeBase·mergeHead 는 지금 checkout 한 merge 커밋의 첫째·둘째 부모.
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
  if (!input.currentBase) return no('지금 main(origin/main)을 읽지 못했다');
  if (input.mergeHead !== input.headSha) return no('checkout 한 커밋이 이 PR head 의 merge 커밋이 아니다');
  if (input.mergeBase !== input.currentBase) {
    return no(`checkout 한 merge 커밋의 첫 부모(${String(input.mergeBase).slice(0, 9)})가 지금 main(${input.currentBase.slice(0, 9)})이 아니다. 옛 main 에 합친 트리다`);
  }
  if (!input.isAncestor?.(found.base)) return no(`앞선 실행 ${found.runId} 이 검증한 ${found.base.slice(0, 9)} 가 지금 main 의 조상이 아니다`);
  const scopes = input.scopes(found.base);
  if (!scopes) return no('그 뒤 main 에 들어온 변경을 읽지 못했다');
  const why = overlap(scopes.pr, scopes.main);
  if (why) return no(`${why}. 앞선 실행 ${found.runId} 은 main ${found.base.slice(0, 9)} 로 검증했다`);
  return { reuse: true, reason: `실행 ${found.runId} 이 같은 head SHA 를 main ${found.base.slice(0, 9)} 로 검증해 통과했고, 그 뒤 지금 main(${input.currentBase.slice(0, 9)})까지의 변경은 이 PR이 고른 단위나 공통에 닿지 않는다` };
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

/*
 * dir 저장소에서 판정에 쓸 값을 읽는다 → { currentBase, mergeBase, mergeHead, isAncestor, scopes }.
 * baseRef 는 지금 main 을 가리키는 ref 의 다 쓴 이름(워크플로가 fetch 한 origin/main). 읽지 못한 값은 null 이고, 그러면 decide 가 다시 돌게 한다
 */
export function readRepo(dir, baseRef = 'refs/remotes/origin/main') {
  const parse = (spec) => {
    try { return gitIn(dir, 'rev-parse', '--verify', '--quiet', spec) || null; } catch { return null; }
  };
  const rev = (ref) => parse(`${ref}^{commit}`);
  const tree = (ref) => parse(`${ref}^{tree}`);
  const currentBase = rev(baseRef);
  return {
    currentBase,
    mergeBase: rev('HEAD^1'),
    mergeHead: rev('HEAD^2'),
    isAncestor: (verifiedBase) => {
      if (!currentBase) return false;
      try { gitIn(dir, 'merge-base', '--is-ancestor', verifiedBase, currentBase); return true; } catch { return false; }
    },
    scopes: (verifiedBase) => {
      if (!currentBase) return null;
      const layout = repoLayout(dir);
      const pr = changedSince({ base: currentBase, head: 'HEAD', cwd: dir }, {});
      const main = changedSince({ base: verifiedBase, head: currentBase, cwd: dir }, {});
      if (!pr || !main) return null;
      /* 다른 커밋인데 바뀐 파일이 0개면, 트리가 정말 같은 때만 믿는다 */
      if (!main.files.length && verifiedBase !== currentBase && tree(verifiedBase) !== tree(currentBase)) return null;
      return { pr: selectScope(pr.files, layout), main: selectScope(main.files, layout) };
    },
  };
}

async function main() {
  const eventName = process.env.GITHUB_EVENT_NAME;
  let event = {};
  try { event = JSON.parse(readFileSync(process.env.GITHUB_EVENT_PATH, 'utf8')); } catch { /* 이벤트 내용 없음 */ }
  const headSha = event.pull_request?.head?.sha;
  const input = { eventName, action: event.action, headSha, currentRunId: process.env.GITHUB_RUN_ID, runs: null, isAncestor: () => false, scopes: () => null };
  if (eventName === 'pull_request' && event.action === 'labeled' && headSha) {
    try { input.runs = await fetchRuns(headSha); } catch (e) { console.log(`  조회 오류: ${e.message}`); }
    const baseRef = `refs/remotes/origin/${process.env.BASE_REF || 'main'}`;
    Object.assign(input, readRepo(process.cwd(), baseRef));
    console.log(`  지금 main(${baseRef}): ${input.currentBase ?? '읽지 못함'}, checkout 한 커밋의 부모: ${input.mergeBase ?? '없음'} ${input.mergeHead ?? '없음'}`);
  }
  return decide(input);
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  let result;
  try { result = await main(); } catch (e) { result = { reuse: false, reason: `판정 중 오류: ${e.message}` }; }
  console.log(result.reuse ? `✓ 앞선 검증을 다시 쓴다: ${result.reason}` : `▶ 처음부터 검증한다: ${result.reason}`);
  if (process.env.GITHUB_OUTPUT) appendFileSync(process.env.GITHUB_OUTPUT, `reuse=${result.reuse}\n`);
}
