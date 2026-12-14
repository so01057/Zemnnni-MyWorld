---
title: "invest를 Go로 옮기며 배운 것: Java가 남긴 바이트와 숫자 문자열을 그대로 맞추기"
slug: invest-go-java-compat
date: 2026-12-11
category: go-study
tags: [go, aes-gcm, bigdecimal, goose, migration]
series: go-intro
seriesOrder: 5
summary: "네 번째 Go 서비스로 invest를 옮겼다. DB에 남은 암호문, 브로커 응답에서 뽑은 숫자, 알림 문구가 Java 때와 바이트 단위로 같아야 했다. Java가 만든 픽스처와 골든 파일로 맞췄고, Flyway 어디에도 없던 테이블을 goose IF NOT EXISTS로 메웠다."
---

portfolio와 plan에 이어 invest(증권사 키 관리, 대시보드, 주문, 종목 검색·차트, 아침 브리핑 알림)를 Go로 옮겼다. API 경로, 오류 코드, DB 스키마는 그대로이고, 마이그레이션은 앞의 두 서비스처럼 Flyway V1~V5를 goose 00001~00005로 옮긴 뒤 `pgdb.AdoptFlyway`로 이력을 한 번 넘긴다.

invest는 앞의 두 서비스보다 "Java가 이미 써 둔 것"이 많았다. 이 글은 그것을 Go에서 똑같이 읽고 쓰기 위해 한 일을 정리한다.

## 1. 암호문은 양쪽에서 풀려야 한다

증권사 API 키와 카카오 토큰은 DB에 암호화되어 있다. 전환 날 Java가 쓴 행을 Go가 읽어야 하고, 되돌릴 일이 생기면 Go가 쓴 행을 Java가 읽어야 한다. 그래서 형식을 하나도 바꾸지 않았다.

- 알고리즘: AES-256-GCM, 태그 128비트
- 키: `INVEST_ENCRYPTION_KEY`의 UTF-8 바이트를 32바이트로 자르거나 0으로 채운다
- 저장: Base64(nonce 12바이트 ‖ 암호문 ‖ 태그)

Go의 `crypto/cipher`의 `Seal`은 암호문 뒤에 태그를 붙여 준다. Java의 `Cipher.doFinal`도 같은 순서다. 그래서 nonce를 앞에 붙이기만 하면 형식이 같아진다.

:::callout{type=java-vs-go}
Java는 `Cipher.getInstance("AES/GCM/NoPadding")`처럼 문자열로 알고리즘을 고르고 `init`에 `GCMParameterSpec`을 넘긴다. Go는 `aes.NewCipher`로 블록을 만들고 `cipher.NewGCM`으로 감싼다. 상태가 없어서 한 번 만든 AEAD를 여러 고루틴이 같이 쓴다.
:::

말로 같다고 하는 대신, 실제 Java `EncryptionUtil`로 만든 암호문을 테스트 픽스처로 넣고 Go가 푸는지 확인했다. 키가 32바이트보다 짧은 경우, 긴 경우, 멀티바이트 키도 넣었다. 반대 방향은 Go 출력이 nonce 12바이트 + 평문 길이 + 태그 16바이트 배치인지로 확인한다.

## 2. 숫자 문자열은 골든 파일로 맞춘다

브로커 응답(토스, KIS, 키움)은 숫자를 문자열로도, 숫자로도 준다. Java는 Jackson과 `BigDecimal`, `Double.toString`으로 이것을 읽고 응답과 브리핑 문구로 만들었다. 응답에는 `"1380.50"`과 `"1.0E+7"`처럼 Java가 쓴 모양이 그대로 나간다. Go의 `strconv.FormatFloat`는 `Double.toString`과 지수 표기 경계가 다르고, `BigDecimal.toPlainString`과 `stripTrailingZeros`에 딱 맞는 함수도 없다.

그래서 `internal/jv` 패키지에 Java 쪽 동작만 골라 옮겼다. 그리고 손으로 정답을 적지 않고, Java가 실제로 출력한 결과를 `testdata/golden_java.txt`에 넣어 Go 출력과 한 줄씩 비교한다. 경계값(0, 음수, 아주 큰 수, 소수 끝 0)은 사람이 예상하기 어려워서 골든이 가장 믿을 만했다.

## 3. 아무도 만들지 않은 테이블

카카오 알림 연결은 `inv_kakao_oauth_state`에 OAuth state를 잠깐 넣었다가 콜백에서 꺼낸다. 그런데 Flyway V1~V5 어디에도 이 테이블을 만드는 파일이 없었다. 새 DB(로컬, CI)라면 auth-url 호출이 테이블이 없어 실패한다. 운영에서 카카오 연결이 돌았다면 누군가 손으로 만든 테이블이 있을 수도 있다.

goose 00006으로 `CREATE TABLE IF NOT EXISTS`를 더했다. 이미 테이블이 있으면 건드리지 않고, 새 DB에는 만들어진다. 되돌리면 손으로 만든 테이블까지 지울 수 있어서 Down은 두지 않았다.

DB 통합 테스트는 두 경우를 다 본다. 빈 DB에서 auth-url → callback이 state를 한 번만 쓰는지, 그리고 테이블이 이미 있는 DB 위에서 00006이 오류 없이 지나가는지다.

## 정리

전환에서 가장 시간이 든 곳은 새 기능이 아니라 "Java가 남긴 것"이었다. 암호문, 숫자 문자열, 마이그레이션 밖에서 생긴 테이블처럼 코드 밖에 흔적이 남은 것은 Java가 만든 실제 값으로 테스트를 세우는 편이 가장 빨랐다.
