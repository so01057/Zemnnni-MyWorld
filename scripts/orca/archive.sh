#!/usr/bin/env bash
# Orca 가 워크트리를 지우기 직전에 실행한다 (orca.yaml scripts.archive).
# 이 워크트리가 띄운 로컬 스택만 내린다. 다른 체크아웃의 스택은 건드리지 않는다.
# 실패해도 워크트리 삭제를 막지 않도록 항상 0 으로 끝낸다.
cd "${ORCA_WORKTREE_PATH:-$(pwd)}" || exit 0

if ls .dev/*.pid >/dev/null 2>&1 || [ -f .dev/pg/postmaster.pid ]; then
  bash scripts/dev-stack.sh down || echo "  WARN: 스택 종료 실패. npm run stack:status 로 확인한다." >&2
fi
echo "✓ 정리됨: $(basename "$PWD")"
exit 0
