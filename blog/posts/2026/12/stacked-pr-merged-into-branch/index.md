---
title: "병합됐다는 PR이 main에 없었다: 쌓아 올린 PR의 함정"
slug: stacked-pr-merged-into-branch
date: 2026-12-08
category: troubleshooting
tags: [git, github, pull-request, ci]
summary: "PR B를 PR A의 브랜치 위에 쌓아 두었더니, A가 먼저 main에 들어간 뒤 B는 main이 아니라 A의 브랜치로 병합됐다. 상태는 'Merged'인데 변경은 main에 없었다."
---

서비스 정리 작업을 PR 두 개로 나눴다. 화면과 코드 정리(#24)는 자동 병합되고, 배포 설정 정리(#25)는 민감한 경로라 owner가 병합한다. #25는 #24의 코드가 있어야 CI가 통과해서 #24 브랜치를 base로 열었다.

## 무슨 일이 있었나

```mermaid
sequenceDiagram
    participant A as #24 브랜치
    participant B as #25 브랜치
    participant M as main
    B->>A: #25 base = #24 브랜치
    A->>M: #24 병합 (CI 자동)
    B->>A: #25 병합 (base가 그대로라 #24 브랜치로)
    Note over M: #25 변경이 main에 없음
```

GitHub는 base 브랜치가 지워지면 쌓인 PR의 base를 자동으로 main으로 바꿔 준다. 하지만 #24 브랜치는 병합 뒤에도 지워지지 않았다. 그래서 #25의 base는 그대로 #24 브랜치였고, #25를 병합하자 변경이 #24 브랜치로 들어갔다. PR 목록에는 둘 다 "Merged"로 보였다.

다음 작업에서 `k8s/`에 지웠어야 할 파일이 그대로 있는 것을 보고 알았다.

## 확인한 방법

```bash
gh pr view 25 --json baseRefName,mergeCommit
git branch -r --contains <mergeCommit>   # origin/main 이 없으면 main에 안 들어간 것
```

## 고친 방법

같은 커밋을 main 기준 브랜치로 `cherry-pick`해서 다시 PR을 열었다(#32).

:::callout{type=tip}
쌓은 PR은 아래 중 하나를 지킨다.

- 아래 PR이 병합되면 위 PR의 base를 바로 main으로 바꾼다 (`gh pr edit <번호> --base main`).
- 저장소 설정에서 "Automatically delete head branches"를 켠다. base 브랜치가 지워지면 GitHub가 쌓인 PR의 base를 main으로 옮긴다.
- 아예 쌓지 않는다. 위 PR 브랜치를 main에서 만들고 아래 브랜치를 병합해 두면, 어느 쪽이 먼저 병합돼도 결과가 main에 남는다.
:::

이번 블로그 배포 PR(#34)은 세 번째 방법을 썼다. main에서 만든 브랜치에 #32를 합쳐 두고 base는 main으로 열었다.
