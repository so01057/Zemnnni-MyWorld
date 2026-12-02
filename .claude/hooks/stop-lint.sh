#!/usr/bin/env bash
# Claude Code Stop 훅: 에이전트가 턴을 끝내기 전에 컨벤션 검사를 돌린다.
# 위반이 있으면 exit 2 로 종료를 막고, 위반 내용을 에이전트에게 돌려줘 고치게 한다.
# 이미 한 번 막은 뒤 다시 멈추려는 경우(stop_hook_active)는 무한 반복을 피하려고 통과시킨다.
input="$(cat)"
if printf '%s' "$input" | grep -q '"stop_hook_active"[[:space:]]*:[[:space:]]*true'; then
  exit 0
fi
cd "${CLAUDE_PROJECT_DIR:-$(git rev-parse --show-toplevel)}" || exit 0
if ! out="$(node scripts/lint-conventions.mjs 2>&1)"; then
  printf '컨벤션 검사 실패. 아래 위반을 고친 뒤 끝내세요.\n%s\n' "$out" >&2
  exit 2
fi
exit 0
