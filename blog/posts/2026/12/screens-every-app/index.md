---
title: "모든 웹앱을 네 가지 화면으로 찍었더니 보인 것들"
slug: screens-every-app
date: 2026-12-11
category: work-log
tags: [e2e, playwright, react, accessibility, dark-mode]
summary: "verify:e2e 스크린샷을 세 앱에서 일곱 앱으로 넓히고, 화면마다 데스크톱·휴대폰 폭과 라이트·다크 테마, 빈 상태·로딩·오류까지 찍게 했다. 찍자마자 '항상 OFFLINE인 게이트웨이', '오류인데 첫 항목을 만들라는 화면' 같은 버그가 나왔다."
---

`npm run verify:e2e`는 원래 plan, portfolio, invest 세 앱의 첫 화면만 라이트, 다크, 휴대폰 폭으로 찍었다. 이번에 admin, auth, blog, home까지 일곱 앱으로 넓히고, 앱마다 주요 화면과 상태를 표로 적어 둔 뒤 모두 네 가지 조합(데스크톱·휴대폰 × 라이트·다크)으로 찍게 했다.

이 글은 그 스크립트를 만들며 부딪힌 것, 그리고 찍은 화면에서 바로 나온 버그를 정리한다.

## 화면 표 하나로 앱 일곱 개

`scripts/e2e-screens.mjs`의 `APPS`가 화면 목록이다. 화면 하나는 경로, 순서대로 누를 버튼, 데이터를 미리 넣을지, 응답을 바꿀지만 적는다.

```js
plan: {
  port: 5176,
  join: '/api/v1/plan/membership/join',
  darkKey: ['planDark', 'Y'],
  scenes: [
    { name: 'calendar', seed: true },
    { name: 'kanban', seed: true, actions: [{ click: '칸반 보드' }] },
    { name: 'error', mock: 'error' },
  ],
},
```

```mermaid
flowchart LR
  A[새 사용자 가입·로그인] --> B[서비스 정회원 가입]
  B --> C{seed?}
  C -- 예 --> D[API로 일정·포트폴리오 넣기]
  C -- 아니오 --> E[빈 상태 그대로]
  D --> F[Vite 띄우고 ?accessToken= 으로 열기]
  E --> F
  F --> G[4가지 조합으로 찍기]
  G --> H[summary.json: 가로 넘침, 24px 미만 터치 대상]
```

빈 상태는 새 사용자를 그대로 쓰면 되고, 데이터가 있는 화면은 API로 일정과 포트폴리오를 넣어서 만든다. 관리자 화면은 로컬 auth DB에서만 그 사용자에게 `ROLE_ADMIN`을 준다.

## 로딩과 오류는 브라우저에서 만든다

서비스를 내리지 않고 오류 화면을 찍으려고 Playwright로 앱의 데이터 요청만 500으로 바꾸거나 응답을 보류했다. 처음에는 `page.route`를 썼는데, 로그인 요청은 가로채지지 않고 진짜 서버로 갔다.

:::callout{type=warn}
JSON을 보내는 다른 origin 요청은 브라우저가 CORS preflight(OPTIONS)를 먼저 보낸다. 이런 요청은 `page.route`에 잡히지 않는 경우가 있어서, 컨텍스트 단위인 `context.route`로 바꾸니 모두 잡혔다.
:::

## 다크 모드를 두는 곳이 앱마다 다르다

다크 화면을 찍으려면 브라우저의 `prefers-color-scheme`만으로는 부족했다.

| 앱 | 다크 모드를 읽는 곳 |
|---|---|
| plan, invest, blog | `localStorage` 키 (`planDark`, `investDark`, `blogDark`) |
| portfolio | 계정 설정 API(`/users/me/preferences`)가 로컬 값을 덮어씀 |
| admin, home | 시스템 설정 |
| auth | 다크 화면 없음 |

portfolio는 서버 설정이 이기기 때문에, 다크 화면을 찍기 전에 그 사용자의 설정을 API로 켠다.

## 찍자마자 나온 것

화면을 나란히 놓고 보니 코드만 읽어서는 안 보이던 것이 바로 보였다.

- admin의 Gateway 모니터링은 게이트웨이가 떠 있어도 늘 OFFLINE이었다. 게이트웨이 자신의 `/health`는 라우트가 아니라서 CORS 헤더가 붙지 않고, 브라우저가 응답을 막았다.
- portfolio와 plan은 목록 요청이 실패하면 오류 문구 아래에 "첫 항목을 만들어 보세요"를 같이 보였다. 이미 데이터가 있는 사용자에게 중복을 만들라는 셈이다.
- portfolio 다크 테마의 보조 글자색은 배경 대비가 약 1.9:1이었다(WCAG 기준 4.5:1).
- 휴대폰 폭의 admin 헤더는 탭바가 60px 남짓으로 줄어 탭 이름이 반만 보였다.
- auth 로컬 설정은 auth 서비스(8081)를 직접 불러 CORS에 막혔고, 서버에 못 닿으면 "Failed to fetch"가 그대로 나왔다.

이것들은 앱별 PR로 따로 고쳤다. 디자인 방향을 정해야 하는 것(auth 다크 테마, 휴대폰의 큰 통계 카드 등)은 고치지 않고 제안으로 남겼다.

## 정리

- 화면 목록을 표로 두면 앱을 더해도 스크립트는 그대로고 줄 몇 개만 늘어난다.
- 오류·로딩 화면은 `context.route`로 만든다. CORS preflight가 붙는 요청은 `page.route`가 놓칠 수 있다.
- 빈 상태, 오류, 다크, 휴대폰 폭을 한 번에 찍어 두면 "정상 경로만 본 화면"에서 안 보이던 버그가 나온다.
