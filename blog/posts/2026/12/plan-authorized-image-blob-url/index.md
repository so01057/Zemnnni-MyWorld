---
title: "헤더가 필요한 사진을 월 캘린더에 깔기: fetch → blob URL → revoke"
slug: plan-authorized-image-blob-url
date: 2026-12-15
category: troubleshooting
tags: [react, fetch, blob, css]
summary: "plan 날짜 사진은 Authorization 헤더가 있어야 내려온다. <img src>로는 헤더를 못 붙여서 fetch로 받아 blob URL로 보이고, 화면에서 사라질 때 revoke한다. 사진 위 날짜를 읽히게 한 스크림 이야기도 함께."
---

plan 월 캘린더의 날짜 칸에 그날 대표사진을 깔았다. 사진 API는 이미 있었지만, 이미지도 다른 API처럼 `Authorization: Bearer ...`가 있어야 내려온다. 이 글은 그런 이미지를 화면에 보이는 방법과, 사진 위에서 날짜 숫자를 읽히게 만든 방법을 정리한다.

## 왜 `<img src>`로 안 되나

`<img src="...">`는 브라우저가 직접 요청을 보낸다. 쿠키는 붙지만 우리가 정한 헤더는 못 붙인다. myworld는 토큰을 메모리에만 두고 헤더로 보내므로 그대로 두면 사진 요청은 모두 401이다.

공용 API 클라이언트(`createApiClient`)도 쓸 수 없었다. JSON이 아닌 응답이면 `null`을 돌려주게 만들어져 있어서 이미지 바이트를 받을 길이 없다.

:::callout{type=note}
그래서 이미지는 앱에서 `fetch`에 헤더를 붙여 받고, 받은 `Blob`을 `URL.createObjectURL`로 `blob:` 주소로 바꿔 `<img src>`에 넣는다.
:::

## 흐름

```mermaid
sequenceDiagram
  participant C as 월 칸 / 사진 시트
  participant H as useAuthorizedImage
  participant G as 게이트웨이 → plan
  C->>H: url, accessToken
  H->>G: fetch(url, Authorization)
  G-->>H: 200 image/jpeg (?v= 이면 immutable 캐시)
  H->>H: blob → URL.createObjectURL
  H-->>C: src = blob:...
  Note over C,H: 달 이동·시트 닫기·언마운트
  H->>H: URL.revokeObjectURL(src)
```

`blob:` 주소는 문서가 살아 있는 동안 메모리를 붙잡는다. 그래서 훅의 정리 함수에서 `revokeObjectURL`을 부른다. 응답이 정리 뒤에 도착하는 경우도 있으므로, `active` 플래그로 늦게 온 응답은 버리고 `AbortController`로 요청 자체도 끊는다.

다시 받아도 비싸지 않다. 서버는 URL에 현재 버전(`?v=3`)이 붙어 있으면 `private, max-age=31536000, immutable`로 답하므로, 같은 달로 돌아오면 브라우저 HTTP 캐시가 바로 답한다. blob URL은 "보이는 동안만" 들고 있으면 된다.

목 API로 달을 넘기며 `createObjectURL`과 `revokeObjectURL` 호출 수를 세어 보니, 사진 없는 다음 달로 가면 두 숫자가 같아지고(9 = 9) 화면에 남은 `blob:` 이미지는 0개였다.

## 실패해도 화면은 멀쩡하게

사진은 일정에 곁들이는 정보다. 그래서 대표사진 목록(`photo-covers`)이 실패한 캘린더는 건너뛰고, 이미지 하나가 실패하면 같은 크기의 회색 자리만 둔다. 예외를 던지지 않고 화면 오류도 띄우지 않는다.

:::callout{type=tip}
401이어도 이미지 훅에서 토큰을 재발급하지 않는다. 같은 화면의 JSON 호출이 먼저 토큰을 갱신하고, 토큰이 바뀌면 훅의 의존성(`accessToken`)이 바뀌어 다시 받는다. 재발급 로직을 한 곳에만 둔다.
:::

## 사진 위에서 날짜 읽히게 하기

사진은 밝기가 제각각이라 라이트·다크 테마와 상관이 없다. 그래서 두 테마 모두 위쪽이 진한 반투명 그라데이션(스크림)을 깔고 날짜를 흰색으로 바꿨다. 일요일·공휴일·토요일 색은 어두운 배경에서도 읽히게 옅은 빨강·파랑으로 바꿨다.

![데스크톱 라이트: 칸 배경 사진 + 위쪽 스크림, 시간 일정 줄은 반투명 표면색](./month-desktop.png)

칸 안 요소를 사진 위로 올릴 때 `position: relative`를 일일이 주지 않았다. 칸이 `display: flex`라 자식은 flex item이고, flex item은 position 없이도 `z-index`가 먹는다. 사진과 스크림만 `position: absolute; z-index: 0`으로 두고 나머지 자식에 `z-index: 1`을 줬다. 칸에는 `isolation: isolate`를 줘서 이 z-index가 칸 밖(생리 기간 막대 `z-index: 3`)과 섞이지 않게 했다.

![모바일 다크: 사진 위 일정 점에 흰 테두리, 2장 이상이면 구석에 장수](./month-phone-dark.png)

## 정리

- 헤더가 필요한 이미지는 `fetch` → `Blob` → `createObjectURL`로 보이고, 사라질 때 `revokeObjectURL`한다.
- 버전이 붙은 immutable URL이면 다시 받아도 캐시가 답하므로 blob URL은 보이는 동안만 들고 있는다.
- 사진 위 글자는 테마가 아니라 사진 기준으로 대비를 잡는다(스크림 + 흰 글자).
