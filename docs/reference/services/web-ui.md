# 웹 화면 공통 (ui-common · home · 디자인 기준)

화면(`apps/`)을 건드리는 일과 화면 검토 전에 읽는다. 새로 알게 된 사실은 이 문서에 PR로 더한다.

## 범위

- 공통 UI: `apps/myworld-ui-common/` (`@myworld/ui-common`). 쓰는 법은 그 폴더의 README.
- 홈: `apps/myworld-home-web/`
- 모든 앱의 PWA 파일과 `verify:e2e` 스크린샷
- 서비스 앱(`apps/myworld-*-ui-web`)의 서비스 쪽 사실은 각 서비스 문서에 있다.

## 지켜야 할 것

- 공통 UI는 `@myworld/ui-common`에서 가져온다. 앱마다 같은 컴포넌트를 새로 만들지 않는다. 필요하면 ui-common을 고치는 spec을 먼저 만든다.
- 날짜 입력은 공유 `DatePicker`를 쓴다(lint `web-use-common-datepicker`).
- 날짜 칸은 `<label id>`와 DatePicker `aria-labelledby`(또는 `aria-label`)로 이름을 붙인다. 조각 input은 ui-common이 연도·월·일·시·분으로 이름 붙인다.
- 모달은 ui-common `Dialog`를 쓴다. `Dialog`가 `role="dialog"`·`aria-modal="true"`·이름(`aria-labelledby`), 포털, 뒤 화면 `inert`(+ `aria-hidden`), 첫 포커스, Tab 가두기, Escape, 바탕 누름(누름과 뗌이 둘 다 바탕일 때만), 연 자리로 포커스 복귀, `busy`일 때 닫지 않기를 맡는다. 겹친 창은 맨 위만 Escape·바탕 누름에 반응한다. `Dialog`로 그리지 않는 시트는 같은 훅(`useModalLayer`, `useModalEscape`, `useBackdropPress`, `trapTabIn`)을 쓴다.
- 디자인 토큰과 CSS는 zstack `design-system` 기준을 따른다.
- 오류·실패 안내는 `--mw-color-warning`(앰버)과 ! 아이콘을 쓴다. 빨강은 시세 상승과 위험 동작(`--mw-color-danger`)에만 쓴다.
- 서버가 계산·포맷한 값을 그대로 보여 준다(zstack `principle-thin-client`).
- 공용 `createApiClient`는 바이너리 응답을 못 받는다(JSON이 아니면 `null`). `Authorization`이 필요한 이미지는 ui-common `AuthorizedImage`(자리 표시 포함)나 `useAuthorizedImage`를 쓴다. 401에서 재발급하지 않고, 바뀌거나 사라지면 요청을 중단하고 blob URL을 revoke한다. 그 밖의 파일은 앱에서 `fetch`에 `Authorization`을 붙여 받는다.

## 서비스 워커 (`public/sw.js`)

- 앱마다 `public/sw.js`가 하나 있고 번들되지 않는다. 9개가 같은 모양이라 하나를 고치면 나머지도 같이 고친다. `apps/myworld-home-web/src/serviceWorker.test.js`가 9개를 가짜 서비스 워커 환경에서 돌려 아래 규칙을 확인한다.
- 서비스 워커가 대신 받는(`respondWith`) 것은 같은 출처 GET뿐이다. GET이 아닌 요청과 다른 출처(API 게이트웨이) 요청은 `respondWith` 없이 return해 브라우저에 그대로 맡긴다. 로그인 응답, POST, SSE 스트림이 서비스 워커를 거치지 않는다.
- 대신 받은 요청은 네트워크 우선이다. 실패하거나 중단되면 캐시를 찾고, 캐시에도 없으면 `Response.error()`를 준다. `respondWith`에 `undefined`가 넘어가면 "Failed to convert value to Response" 예외가 난다.
- blog만 응답을 캐시에 남긴다(읽은 글을 오프라인에서 다시 열기). 남기는 것은 같은 출처 정적 자산과 공개 글 읽기(`/api/v1/blog/posts`, `/posts/{slug}`, `/posts/{slug}/comments`, `/categories`, `/tags`, `/series`의 GET)의 200 응답뿐이다. 공개 글 API는 다른 출처(게이트웨이)라서 blog만 이 경로를 허용 목록으로 둔다. sw.js는 `VITE_*`를 읽지 못해 출처가 아니라 경로로 가린다.
- blog는 `Authorization` 헤더나 `access_token` 쿼리가 있는 요청, `credentials: include` 요청, `/api/v1/blog/admin/...`을 대신 받지 않는다. 그래서 초안·관리 응답은 캐시에 들어가지도 캐시에서 나오지도 않는다. 공개 읽기 경로를 더하거나 로그인한 사람에게 다른 내용을 주는 공개 경로가 생기면 허용 목록(`PUBLIC_READ`)과 시험을 같이 고친다.
- 나머지 8개 앱은 캐시에 아무것도 넣지 않는다. 오프라인에서 열리는 껍데기는 없다.
- 캐시에 넣는 범위를 바꾸면 `CACHE` 이름을 올린다. activate가 이름이 다른 캐시를 지운다. install의 `skipWaiting`과 activate의 `clients.claim`으로 새 배포 뒤 새 sw.js가 바로 넘겨받는다.
- plan의 sw.js에는 웹 푸시(`push`, `notificationclick`) 핸들러가 더 있다.

## 앱 색 규칙

- admin 다크 팔레트도 공통 `--mw-color-*` 토큰에 잇는다(앱별 slate 다크 금지).
- 상태색(green·amber·red·purple)을 글자로 쓸 때는 글자 전용 토큰(`--color-*-text`)을 쓴다. 앱 팔레트의 `#23C96E`·`#F2AB28`·`#12B76A`는 흰 바탕 글자로 AA 미달이다. admin은 `src/contrast.test.js`가 확인한다.
- ui-common CSS가 앱 토큰(`--color-bg-surface` 등)을 읽을 때는 공통 토큰을 대체값으로 둔다(`var(--color-bg-surface, var(--mw-color-bg-surface))`). yuunnmy처럼 `--mw-color-*`만 쓰는 앱에서 앱 토큰이 비면 화면을 내릴 때 공통 머리(`AppHeader`) 바탕이 투명해져 본문 글과 겹쳐 보였다. `header.test.js`와 e2e 화면의 `headerOpaque` 확인이 이를 막는다.
- 사용자 강조색(accent)은 작은 글자에 쓰지 않는다. 테두리·옅은 바탕·막대·큰 숫자에만 쓴다.

## 디자인 기준

- 비교 기준: 캘린더는 Google Calendar, 투자는 토스증권, 블로그는 velog. 그리고 Material, Apple HIG, WCAG.
- 점검은 데스크톱·모바일 폭, 라이트·다크 모두 찍는다. 항목마다 스크린샷·레퍼런스·심각도를 붙인다.
- 명백한 버그는 앱별 PR로 고친다. 디자인 방향은 제안만 하고 주인이 정한다.
- 주인 취향: 헤더의 제품 이동 버튼 같은 UI에서 "AI 티" 나는 장식을 빼고 심플하게 만든다.
- 디자인 방향을 제안할 때는 글로만 쓰지 않고 예시 화면(스크린샷·목업)을 함께 보여 준다.

## 열린 과제

- 화면 개선 D1~D11 (2026-12-15 myworld-web에 넘겼던 목록). 전환하면서 남은 항목을 planner 대기열로 옮긴다.
