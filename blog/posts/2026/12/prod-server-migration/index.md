---
title: "운영 서버 옮기기: WSL k3s에서 우분투 서버로, 레지스트리 없이"
slug: prod-server-migration
date: 2026-12-08
category: work-log
tags: [k3s, ssh, deploy, docker]
series: myworld-platform
seriesOrder: 3
summary: "개발 PC의 WSL에서 돌던 운영 클러스터를 우분투 서버로 옮기는 계획. 이미지 레지스트리 없이 SSH로 이미지를 넘기고, SSH 설정에서 한 번 막힌 이야기까지."
---

myworld 운영은 개발 PC의 WSL2 안 k3s에서 돌았다. 이제 따로 둔 우분투 서버로 옮긴다.

## 배포 방식: PC에서 빌드, SSH로 넘기기

레지스트리를 두지 않는다. PC에서 이미지를 만들고 SSH 파이프로 서버 k3s에 바로 넣는다.

```mermaid
flowchart LR
    pc["개발 PC<br/>docker build"] -- "docker save | ssh" --> srv["운영 서버<br/>k3s ctr images import"]
    srv --> roll["kubectl set image<br/>rollout status"]
    roll --> check[health 확인, 실패 시 undo]
```

:::callout{type=note}
매니페스트는 `imagePullPolicy: Never`라 레지스트리에서 받지 않는다. 이미지 이름을 정확히 맞춰 넣지 않으면 롤아웃이 "성공"해도 새 이미지가 안 뜬다. 그래서 배포 전에 Deployment의 실제 이미지 이름부터 읽는다.
:::

## 서버를 직접 확인했더니

처음엔 ARM 서버라고 생각했다. SSH로 `uname -m`을 찍어 보니 `x86_64`였다.

| 확인한 것 | 결과 | 의미 |
|---|---|---|
| CPU 아키텍처 | x86_64 | PC와 같아서 멀티 아키텍처 빌드가 필요 없다 |
| 코어, 메모리 | 12코어, 15GB | JVM 서비스 다섯 개를 올려도 여유 |
| k3s | 아직 없음 | 설치부터 |
| sudo | 비밀번호 필요 | 이미지 넣는 명령 하나만 비밀번호 없이 허용 |

:::callout{type=tip}
추측보다 한 줄 확인이 싸다. `uname -m`, `free -h`, `df -h`면 서버 성격이 거의 다 나온다.
:::

## SSH에서 막힌 곳: `Host *`가 먼저 이긴다

키를 서버에 등록했는데도 스크립트에서는 계속 비밀번호를 물었다. 원인은 PC의 `~/.ssh/config` 맨 위에 있던 이 블록이었다.

```text
Host *
    User git
    IdentityFile ~/.ssh/id_rsa
    IdentitiesOnly yes
```

SSH 설정은 **먼저 나온 값이 이긴다.** 그래서 아래에 서버용 블록을 추가해도 사용자는 `git`, 키는 `id_rsa`로 고정됐다.

:::steps
1. `ssh -v`로 실제로 어떤 키를 내미는지 봤다. `id_rsa`만 보내고 있었다.
2. 서버용 `Host` 블록을 파일 **맨 앞**으로 옮겼다.
3. 별칭으로 접속해 비밀번호 없이 들어가는 것을 확인했다.
:::

:::callout{type=warn}
`Host *`는 모든 호스트에 걸리는 기본값이다. 특정 서버 설정은 항상 그보다 위에 둔다.
:::

## 옮기는 순서

| 순서 | 할 일 | 누가 |
|---|---|---|
| 1 | k3s 설치, 이미지 넣기용 sudo 권한 | owner (sudo 비밀번호) |
| 2 | cert-manager 설치 | 에이전트 |
| 3 | 시크릿과 아이콘 볼륨을 옛 클러스터에서 새 클러스터로 (파일로 남기지 않고 파이프로) | 에이전트, 확인 후 |
| 4 | 이미지 빌드·주입·배포, 도메인 바꾸기 전에 직접 요청으로 확인 | 에이전트, 확인 후 |
| 5 | 포트포워딩 또는 DNS 전환, 옛 클러스터는 며칠 유지 | owner |

DB는 클러스터 밖에 있어서 옮기지 않는다. 새 서버에서 접속이 허용되는지만 확인한다.

## 정리

- 레지스트리 없이 `docker save | ssh ... import`로 충분하다.
- 서버 사양은 추측하지 말고 한 줄 명령으로 확인한다.
- SSH 설정은 먼저 나온 값이 이기므로 `Host *`는 맨 아래에 둔다.
