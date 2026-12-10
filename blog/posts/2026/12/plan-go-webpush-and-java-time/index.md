---
title: "plan을 Go로 옮기며 배운 것: 표준 라이브러리만으로 웹 푸시, java.time과 다른 날짜 계산"
slug: plan-go-webpush-and-java-time
date: 2026-12-10
category: go-study
tags: [go, webpush, vapid, time, migration]
series: go-intro
seriesOrder: 4
summary: "세 번째 Go 서비스로 plan을 옮겼다. 외부 모듈을 하나도 더하지 않고 웹 푸시(RFC 8291 암호화와 VAPID 서명)를 표준 라이브러리로 만들었고, LocalDate.plusMonths와 Go의 AddDate가 다르게 계산하는 곳을 테스트로 붙잡았다."
---

portfolio에 이어 plan(공유 캘린더, 반복 일정, 할 일, 알림, 생리 주기 기록)을 Go로 옮겼다. API 경로, JSON 모양, 오류 코드 PLAN001~PLAN044, DB 스키마는 Java 때와 같다. 마이그레이션은 portfolio 때처럼 Flyway V1~V4를 goose 00001~00004로 옮기고 `pgdb.AdoptFlyway`로 이력을 한 번 넘긴다.

이 글은 그중 새로 배운 두 가지를 정리한다. 하나는 라이브러리 없이 웹 푸시를 보내는 법, 다른 하나는 java.time과 Go `time`이 날짜를 다르게 다루는 곳이다.

## 왜 웹 푸시를 직접 만들었나

Java에서는 `nl.martijndwars:web-push`와 BouncyCastle이 암호화와 서명을 다 해 줬다. Go에도 비슷한 모듈이 있지만, 이번 작업 환경에서는 새 모듈을 받을 수 없었다. 그래서 의존성 목록은 portfolio와 똑같이 두고, 푸시는 표준 라이브러리로 만들었다.

해 보니 필요한 것이 Go 1.24부터 전부 표준에 있다. `crypto/ecdh`(키 교환), `crypto/hkdf`(키 유도), `crypto/aes`와 `crypto/cipher`(AES-GCM), `crypto/ecdsa`(JWT 서명)다.

:::callout{type=java-vs-go}
Java는 암호 알고리즘을 Provider(BouncyCastle)로 끼워 넣는다. Go는 `crypto/...` 패키지가 알고리즘별로 나뉘어 있고, 필요한 것만 import 한다. 등록 단계(`Security.addProvider`)가 없다.
:::

## 웹 푸시 한 통이 만들어지는 과정

브라우저가 구독할 때 서버에 주는 값은 세 개다. 푸시 서비스 주소(endpoint), 브라우저의 공개 키(p256dh), 16바이트 비밀(auth)이다. 서버는 이 값으로 본문을 암호화하고, 자기 VAPID 키로 "이 서버가 보냈다"는 JWT를 붙인다.

```mermaid
sequenceDiagram
    participant S as plan 서비스
    participant P as 푸시 서비스(FCM 등)
    participant B as 브라우저
    S->>S: 일회용 키 쌍 생성, ECDH(일회용 비밀키, p256dh)
    S->>S: HKDF(auth, 공유 비밀) → 내용 키 16B, nonce 12B
    S->>S: AES-128-GCM(payload + 0x02)
    S->>S: VAPID JWT(ES256, aud=푸시 서비스 origin)
    S->>P: POST endpoint (Content-Encoding: aes128gcm)
    P->>B: 전달
    B->>B: 자기 비밀키로 같은 키를 유도해 복호화
```

키 유도는 RFC 8291 그대로다. 정보 문자열과 순서가 하나라도 틀리면 브라우저가 조용히 버리므로, RFC 부록에 있는 예제 값을 그대로 넣어 바이트 단위로 같은 결과가 나오는지 테스트했다(`internal/webpush/webpush_test.go`).

::::tabs
:::tab{label="Go"}
```go
keyInfo := append(append([]byte("WebPush: info\x00"), uaPublic...), asPublic...)
ikm, _ := hkdf.Key(sha256.New, ecdhSecret, authSecret, string(keyInfo), 32)
prk, _ := hkdf.Extract(sha256.New, ikm, salt)
cek, _ := hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16)
nonce, _ := hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)
```
:::
:::tab{label="Java"}
```java
PushService pushService = new PushService(publicKey, privateKey, subject);
pushService.send(new Notification(subscription, payload), Encoding.AES128GCM);
/* 키 유도와 암호화는 라이브러리 안에 있다 */
```
:::
::::

VAPID 키는 Java 때와 같은 base64url 문자열을 그대로 읽는다. 그래서 운영에서 이미 구독한 브라우저는 다시 구독할 필요가 없다. 키가 없으면 Java처럼 경고 한 줄만 남기고 발송을 건너뛴다.

## 커밋 뒤에 보내기

Java는 `@TransactionalEventListener(AFTER_COMMIT)`로 "알림 행이 커밋된 뒤에만 푸시"를 지켰다. Go에는 그런 훅이 없어서 흐름을 코드로 드러냈다. 트랜잭션 안에서는 알림을 저장하며 보낼 목록(`Pending`)에 쌓고, 커밋이 성공한 뒤에만 `Flush`가 고루틴에서 보낸다. 롤백되면 `Flush`까지 가지 않으니 보내지 않는다.

## java.time과 다르게 계산하는 곳

반복 일정은 날짜 계산이 전부다. Java 테스트를 Go로 옮기다가 같은 이름의 연산이 다른 값을 내는 곳을 만났다.

| 상황 | Java | Go | 대응 |
|---|---|---|---|
| 1월 31일 + 1개월 | `plusMonths(1)` → 2월 28일 | `AddDate(0,1,0)` → 3월 3일 | 말일로 자르는 `jtime.AddMonths` |
| 요일 번호 | 월=1 … 일=7 | 일=0 … 토=6 | API가 원래 0=일요일이라 오히려 그대로 |
| `Math.round(2.5)` | 3 | `math.Round` 3, 음수는 다름 | Java와 같게 `Floor(x+0.5)` |
| 시간대 | `ZoneId.of("Asia/Seoul")` | `time.LoadLocation`은 zoneinfo 필요 | 일광 절약이 없으니 `time.FixedZone("KST", 9h)` |

:::callout{type=warn}
`AddDate`는 넘친 날을 다음 달로 넘긴다(정규화). 매월 31일 반복을 그대로 옮기면 2월 회차가 3월 3일에 생긴다. Java 테스트 "31일 규칙은 짧은 달에 말일로 맞추고 다음 달에 31일로 돌아온다"를 Go로 옮겨 둔 덕에 바로 잡혔다.
:::

JSON 모양도 Jackson과 맞췄다. `LocalDateTime`은 초까지 항상 쓰고(`2026-12-10T09:00:00`), 소수 초는 있을 때만 쓴다. 화면이 `notificationTime.slice(0, 5)`처럼 문자열을 자르기 때문에 이런 작은 차이도 화면을 깨뜨릴 수 있다.

## 테스트를 어떻게 나눴나

:::steps
1. DB가 필요 없는 계산은 순수 패키지로 뺐다: 반복 날짜(`recurrence`), 생리 주기 예측(`cycle`), 알림 창(`reminder`), 웹 푸시(`webpush`). Java 단위 테스트의 시나리오를 그대로 옮겼다.
2. 알림 스케줄러는 저장소를 인터페이스(`reminder.Store`)로 받아 가짜 저장소로 테스트한다. Java에서 Mockito로 하던 일이다.
3. DB가 필요한 시나리오(캘린더 주인 이전, 나간 멤버의 담당자 정리, 댓글 100개 제한, 커밋 뒤 푸시)는 `internal/app/app_integration_test.go` 하나에 모았다. `verify:e2e`가 로컬 Postgres로 돌린다.
:::

## 정리

- Go 1.24 이후 표준 라이브러리만으로 웹 푸시(RFC 8291 + VAPID)를 만들 수 있다. RFC 예제 값으로 바이트 단위 테스트를 먼저 둔다.
- `AddDate`는 `plusMonths`와 다르다. Java 테스트를 옮기면 이런 차이가 바로 드러난다.
- `@TransactionalEventListener` 같은 프레임워크 훅이 없으면, "커밋 뒤에 할 일"을 값(`Pending`)으로 들고 다니면 된다.
