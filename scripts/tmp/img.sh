set -euo pipefail
case $1 in
  auth|gateway|notify) docker build -q -f myworld-$1/Dockerfile -t vf-$1 . ;;
  home) docker build -q -f apps/myworld-home-web/Dockerfile -t vf-home . ;;
  homemain) git worktree add -q --detach ../wtmain origin/main; docker build -q -f ../wtmain/apps/myworld-home-web/Dockerfile -t vf-homemain ../wtmain ;;
  authui) docker build -q -f apps/myworld-auth-ui-web/Dockerfile -t vf-authui . ;;
esac
docker save vf-$1 | zstd -q -T0 -3 -o img.tzst
