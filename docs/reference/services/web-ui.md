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
- 로그인이 필요한 앱은 `useAuthSession`의 `checking`, `isLoggedIn`, `loginStalled`를 ui-common `LoginRequired`에 넘겨 "로그인 확인 중", 로그인 화면으로 보내기, 실패 안내를 그린다. 토큰을 주소에서 읽거나 `loginStalled`를 보지 않고 `redirectToLogin`을 부르지 않는다(로그인 화면과 끝없이 오간다). 흐름은 [jwt-security.md](../../explanation/jwt-security.md) 4.4.
- 디자인 토큰과 CSS는 zstack `design-system` 기준을 따른다.
- 오류·실패 안내는 `--mw-color-warning`(앰버)과 ! 아이콘을 쓴다. 빨강은 시세 상승과 위험 동작(`--mw-color-danger`)에만 쓴다.
- 서버가 계산·포맷한 값을 그대로 보여 준다(zstack `principle-thin-client`).
- 공용 `createApiClient`는 바이너리 응답을 못 받는다(JSON이 아니면 `null`). `Authorization`이 필요한 이미지는 ui-common `AuthorizedImage`(자리 표시 포함)나 `useAuthorizedImage`를 쓴다. 401에서 재발급하지 않고, 바뀌거나 사라지면 요청을 중단하고 blob URL을 revoke한다. 그 밖의 파일은 앱에서 `fetch`에 `Authorization`을 붙여 받는다.

## 앱 색 규칙

- admin 다크 팔레트도 공통 `--mw-color-*` 토큰에 잇는다(앱별 slate 다크 금지).
- 상태색(green·amber·red·purple)을 글자로 쓸 때는 글자 전용 토큰(`--color-*-text`)을 쓴다. 앱 팔레트의 `#23C96E`·`#F2AB28`·`#12B76A`는 흰 바탕 글자로 AA 미달이다. admin은 `src/contrast.test.js`가 확인한다.
- ui-common CSS가 앱 토큰(`--color-bg-surface` 등)을 읽을 때는 공통 토큰을 대체값으로 둔다(`var(--color-bg-surface, var(--mw-color-bg-surface))`). yuunnmy처럼 `--mw-color-*`만 쓰는 앱에서 앱 토큰이 비면 화면을 내릴 때 공통 머리(`AppHeader`) 바탕이 투명해져 본문 글과 겹쳐 보였다. `header.test.js`와 e2e 화면의 `headerOpaque` 확인이 이를 막는다.
- 사용자 강조색(accent)은 작은 글자에 쓰지 않는다. 테두리·옅은 바탕·막대·큰 숫자에만 쓴다.

## 공통 헤더 (`AppHeader`, `header.css`)

- 제품 이름표(`.brand-tag`)는 글자가 `--color-text-2`, 바탕이 `--color-primary`를 10% 섞은 값이다. 테마 색이 무엇이든 라이트·다크에서 4.5:1 이상이고, `header.test.js`가 고를 수 있는 색 전부로 계산해 확인한다.
- 헤더 아이콘 버튼(`.svc-menu-btn`, `.app-header-icon-btn`, 헤더 안의 `.myworld-onboarding-trigger`)은 보이는 크기 32px에 `::before`로 누를 곳만 44px로 넓힌다. 크기는 `.app-header`의 `--header-btn-size`(32px)와 `--header-hit-size`(44px)로 정하고, 720px 이하에서는 보이는 크기도 44px이다(온보딩 가이드 버튼은 32px 그대로, 누를 곳만 44px).
- 누를 곳이 겹치지 않게 `.header-controls`와 `.header-more-children`의 간격은 두 크기의 차(12px) 이상이다. 앱이 헤더나 더보기 메뉴에 이 버튼들을 직접 나란히 놓을 때는 좌우·위아래로 6px 이상 띄운다. `::before`는 `position: relative`인 버튼 위에 놓이므로 더 가까이 붙이면 이웃 컨트롤의 가장자리를 가린다.

## 디자인 기준

- 비교 기준: 캘린더는 Google Calendar, 투자는 토스증권, 블로그는 velog. 그리고 Material, Apple HIG, WCAG.
- 점검은 데스크톱·모바일 폭, 라이트·다크 모두 찍는다. 항목마다 스크린샷·레퍼런스·심각도를 붙인다.
- 명백한 버그는 앱별 PR로 고친다. 디자인 방향은 제안만 하고 주인이 정한다.
- 주인 취향: 헤더의 제품 이동 버튼 같은 UI에서 "AI 티" 나는 장식을 빼고 심플하게 만든다.
- 디자인 방향을 제안할 때는 글로만 쓰지 않고 예시 화면(스크린샷·목업)을 함께 보여 준다.

## 화면 e2e (`scripts/e2e-screens.mjs`)

- 장면이 실패하면 스크린샷 폴더의 `failures.json`에 일어난 순서로 남는다: 장면, 그때의 주소, 오류 처음 몇 줄, 콘솔 오류와 실패한 요청(처음 몇 줄과 건수), 스크린샷. 출력에는 묶음마다 첫 실패 하나만 풀어 찍고 뒤따른 실패는 수만 찍는다. 흔들림을 볼 때는 맨 위 "첫 오류"부터 읽는다.
- 기록의 주소는 출처와 경로만 남는다. 쿼리(`?accessToken=` 등)와 토큰 모양 글자는 지운다(`scrubUrl`, `scrubText`). 기록에 새 값을 더할 때도 이 함수를 거친다.
- 장면은 저마다 새 브라우저 컨텍스트에서 시작하고, 실패하거나 예외가 나도 닫은 뒤 다음 장면으로 간다. 서버에 남는 값(같은 시드 사용자의 리뷰)은 장면끼리 같이 쓴다.
- 앱의 dev 서버는 `scripts/e2e-vite-server.mjs`로 띄우고 의존성 캐시를 서버마다 `<앱>/node_modules/.vite-e2e/<포트>`로 따로 쓴다. 같은 앱 폴더에서 Vite dev 서버 여러 개가 캐시(`node_modules/.vite`) 하나를 같이 쓰면 서로의 묶음을 바꿔 놓아, 그 가운데 한 서버가 React를 두 벌 읽고("Invalid hook call") 끝날 때까지 빈 화면이 된다(T-65: 찬 캐시로 서버 3개를 띄우면 24번에 5번). 장면이 많아 세 묶음으로 나뉘는 yuunnmy만 떨어지던 이유다.
- 지어낸 응답(`fulfill`의 `respond`)은 요청 횟수로 답을 바꾸지 않는다. dev는 `React.StrictMode`라 화면을 열 때 effect가 두 번 돌아 같은 요청이 두 번 나가고, 두 응답이 그려지는 순서는 정해져 있지 않다. 페이지가 어디에 다녀왔는지 같은 상태로 답을 정한다(`REVIEW_LIST_STATUS_FULFILL`).
- 조작에 고정 대기를 더하거나 5초 제한을 늘려 흔들림을 덮지 않는다. 먼저 `failures.json`의 첫 오류로 원인을 가린다.

## 열린 과제

- 화면 개선 D1~D11 (2026-12-15 myworld-web에 넘겼던 목록). 전환하면서 남은 항목을 planner 대기열로 옮긴다.
