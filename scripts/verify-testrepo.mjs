/* 시험용 임시 git 저장소. verify-scope.test.mjs 와 verify-reuse.test.mjs 가 실제 git 을 거쳐 바뀐 파일을 읽을 때 쓴다 */
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';

/* 이름 바꾸기로 잡힐 만큼 긴 지어낸 내용 */
const body = (name) => Array.from({ length: 30 }, (_, i) => `// ${name} 지어낸 줄 ${i}`).join('\n') + '\n';

export const SEED = {
  'go.work': 'go 1.26.0\n\nuse (\n\t./go-common\n\t./myworld-blog\n\t./myworld-yuunnmy\n)\n',
  'settings.gradle': "rootProject.name = 'x'\ninclude 'myworld-common'\ninclude 'myworld-gateway'\n",
  'go-common/ids/ids.go': body('ids'),
  'myworld-blog/internal/draft.go': body('draft'),
  'myworld-blog/internal/post.go': body('post'),
  'myworld-yuunnmy/internal/review.go': body('review'),
  'myworld-common/src/main/java/Dates.java': body('dates'),
  'myworld-gateway/src/main/java/JwtFilter.java': body('filter'),
  'apps/myworld-plan-ui-web/package.json': '{ "devDependencies": { "vite": "1" } }\n',
  'apps/myworld-plan-ui-web/src/date.js': body('date'),
  'apps/myworld-home-web/package.json': '{ "devDependencies": { "vite": "1" } }\n',
  'apps/myworld-home-web/src/App.jsx': body('app'),
  'docs/README.md': '# 지어낸 문서\n',
};

/* SEED 를 main 에 한 커밋으로 넣은 저장소 → { dir, git, write, commit, cleanup }. 작업 브랜치는 pr */
export function makeRepo() {
  const dir = mkdtempSync(join(tmpdir(), 'verify-scope-test-'));
  const git = (...args) => execFileSync('git', ['-c', 'user.name=test', '-c', 'user.email=test@example.invalid', '-c', 'commit.gpgsign=false',
    '-c', 'core.autocrlf=false', '-c', 'core.hooksPath=', ...args], { cwd: dir, encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] }).trim();
  const write = (file, text) => {
    mkdirSync(dirname(join(dir, file)), { recursive: true });
    writeFileSync(join(dir, file), text);
  };
  const commit = (message) => { git('add', '-A'); git('commit', '-q', '--allow-empty', '-m', message); return git('rev-parse', 'HEAD'); };
  git('init', '-q', '-b', 'main');
  for (const [file, text] of Object.entries(SEED)) write(file, text);
  commit('seed');
  git('checkout', '-q', '-b', 'pr');
  return { dir, git, write, commit, cleanup: () => rmSync(dir, { recursive: true, force: true }) };
}
