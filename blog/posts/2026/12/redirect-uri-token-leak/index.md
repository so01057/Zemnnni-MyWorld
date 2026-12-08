---
title: "링크 하나로 토큰이 새는 로그인: redirect_uri 허용 목록"
slug: redirect-uri-token-leak
date: 2026-12-09
category: troubleshooting
series: myworld-platform
seriesOrder: 5
tags: [security, sso, oauth, react]
summary: "로그인 화면이 돌아갈 주소를 검사하지 않고 그 뒤에 액세스 토큰을 붙여 보내고 있었다. SSO 쿠키가 있으면 조작된 링크를 열기만 해도 토큰이 바깥으로 넘어갔다. 허용된 origin 패턴에 맞는 주소만 통과시키도록 고쳤다."
---

블로그 운영 관리 화면에 로그인을 붙이다가 로그인 화면(auth-ui) 코드를 다시 읽었다. 로그인이 끝나면 이렇게 돌려보낸다.

```js
const target = redirectUri || ADMIN_URL;
window.location.href = `${target}?accessToken=${token}`;
```

`redirectUri`는 주소창의 `?redirect_uri=` 값 그대로다.

## 무엇이 문제였나

누군가 이런 링크를 보낸다고 하자.

```
https://auth.zemnnni.com/?redirect_uri=https://evil.example/steal
```

로그인하면 토큰이 `https://evil.example/steal?accessToken=...`로 간다. 더 나쁜 건 auth-ui가 열리자마자 SSO 쿠키로 조용히 로그인을 시도한다는 점이다. 이미 로그인한 사람은 링크를 **열기만 해도** 아무것도 누르지 않은 채 토큰이 넘어간다.

:::callout{type="danger" title="토큰을 URL에 실어 보내는 쪽이 검사한다"}
OAuth의 `redirect_uri`를 등록된 주소와 정확히 맞춰 보는 이유가 이것이다. 토큰을 받는 쪽이 아니라 보내는 쪽이 목적지를 확인해야 한다.
:::

## 고친 방법

돌아갈 주소를 origin 패턴 목록과 맞춰 본다. 목록은 빌드 환경 변수로 둔다.

```
VITE_REDIRECT_ALLOWED=https://zemnnni.com,https://*.zemnnni.com
```

- `https://*.zemnnni.com`은 `blog.zemnnni.com`처럼 점 앞에 이름이 붙은 호스트만 맞는다. `zemnnni.com.evil.example`이나 `evilzemnnni.com`은 끝이 `.zemnnni.com`이 아니라서 걸러진다.
- 문자열 비교가 아니라 `new URL()`로 나눈 뒤 프로토콜, 호스트, 포트를 따로 본다. `http://`로 낮춘 주소, 다른 포트, `user:pass@` 가 든 주소, `javascript:` 는 모두 막힌다.
- 목록 밖이면 오류를 내지 않고 기본 주소(관리자 포털)로 보낸다.
- OAuth 로그인 전에 주소를 잠깐 맡겨 두는 `sessionStorage` 값도 꺼낼 때 다시 검사한다.

## 확인한 것

- `node:test`로 통과해야 할 주소와 막아야 할 주소 11가지를 확인한다. `npm run verify`가 앱의 `*.test.js`를 같이 돌리게 했다.
- 로컬에서 실제 로그인 화면을 열어, 바깥 주소로는 토큰이 나가지 않고 관리자 포털로 가는 것, 허용된 주소로는 그대로 가는 것을 봤다.
