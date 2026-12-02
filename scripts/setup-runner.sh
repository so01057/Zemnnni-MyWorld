#!/bin/bash
# ==========================================================================
# GitHub Actions Self-hosted Runner 자동 설치 스크립트
# 사용법: ./scripts/setup-runner.sh <GITHUB_PAT_TOKEN>
# ==========================================================================

set -e

TOKEN=$1
REPO_OWNER="so01057"
REPO_NAME="Zemnnni-MyWorld"
RUNNER_DIR="$HOME/actions-runner"

if [ -z "$TOKEN" ]; then
  echo "사용법: $0 <GITHUB_PAT_TOKEN>"
  echo "PAT 토큰 발급: GitHub > Settings > Developer settings > Personal access tokens"
  echo "필요 권한: repo (전체)"
  exit 1
fi

echo "[1/5] Runner 등록 토큰 발급..."
REG_TOKEN=$(curl -s -X POST \
  -H "Authorization: token $TOKEN" \
  -H "Accept: application/vnd.github.v3+json" \
  https://api.github.com/repos/$REPO_OWNER/$REPO_NAME/actions/runners/registration-token \
  | grep -o '"token":"[^"]*"' | cut -d'"' -f4)

if [ -z "$REG_TOKEN" ]; then
  echo "토큰 발급 실패. PAT 권한(repo)을 확인하세요."
  exit 1
fi

echo "[2/5] Runner 다운로드..."
mkdir -p $RUNNER_DIR && cd $RUNNER_DIR

RUNNER_VERSION="2.317.0"
curl -sL "https://github.com/actions/runner/releases/download/v${RUNNER_VERSION}/actions-runner-linux-x64-${RUNNER_VERSION}.tar.gz" \
  | tar xz

echo "[3/5] Runner 등록..."
./config.sh \
  --url "https://github.com/$REPO_OWNER/$REPO_NAME" \
  --token "$REG_TOKEN" \
  --name "myworld-k3s-runner" \
  --labels "self-hosted,k3s,myworld" \
  --work "_work" \
  --unattended

echo "[4/5] systemd 서비스 등록..."
sudo bash -c "cat > /etc/systemd/system/github-runner.service" <<EOF
[Unit]
Description=GitHub Actions Runner (myworld)
After=network.target

[Service]
Type=simple
User=$USER
WorkingDirectory=$RUNNER_DIR
ExecStart=$RUNNER_DIR/run.sh
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
EOF

sudo systemctl daemon-reload
sudo systemctl enable github-runner
sudo systemctl start github-runner

echo "[5/5] 완료!"
echo ""
sudo systemctl status github-runner --no-pager | head -10
echo ""
echo "GitHub > Settings > Actions > Runners 에서 runner가 'Idle' 상태인지 확인하세요."
