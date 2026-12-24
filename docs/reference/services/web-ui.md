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
- 브라우저 저장소(`localStorage`, `sessionStorage`)는 `try` 안에서 꺼낸다. 쿠키를 전부 막은 Chromium은 `window.localStorage`를 읽는 것만으로 `SecurityError`를 던지고, 첫 렌더(`useState` 초기값)에서 맞으면 화면이 통째로 빈 화면이 된다(invest, blog 글 화면이 그랬다). 기본 인자 `storage = globalThis.localStorage`도 함수 안의 `try`에 닿기 전에 던진다. 못 쓰면 값이 없는 것으로 보고 계속 그린다. 도우미: ui-common `getSafeLocalStorage`(테마·강조색), invest `src/safeStorage.js`, blog `src/lib/commentName.js`, yuunnmy `src/lib/browserStorage.js`, auth-ui `src/cookieNotice.js`. 앱마다 `App.jsx` 등이 저장소를 직접 부르지 않는지 보는 테스트가 있다.
- 쿠키가 막혔는지는 `navigator.cookieEnabled`로 알 수 없다. Chromium은 쿠키를 전부 막아도 `true`를 준다(2026-12-24 확인). 저장소 게터의 `SecurityError`가 신호다. 로그인 화면(auth-ui)은 이때 요청을 보내지 않고 "이 브라우저가 쿠키를 막고 있어 로그인할 수 없습니다…"를 보인다. 저장소가 그냥 없는 문맥(`null`, DOM storage를 끈 웹뷰)은 쿠키가 될 수 있어 막지 않는다.
- 잡은 예외의 `message`를 사용자에게 그대로 보이지 않는다(브라우저의 영어 원문이다). 화면이 쓴 한글 문구만 보인다. auth-ui는 `LoginError`로 던진 문구만 그대로 쓰고 나머지는 `messageOf`가 쿠키 안내·네트워크 안내·기본 문구로 바꾼다.
- 디자인 토큰과 CSS는 zstack `design-system` 기준을 따른다.
- 오류·실패 안내는 `--mw-color-warning`(앰버)과 ! 아이콘을 쓴다. 빨강은 시세 상승과 위험 동작(`--mw-color-danger`)에만 쓴다.
- 서버가 계산·포맷한 값을 그대로 보여 준다(zstack `principle-thin-client`).
- 공용 `createApiClient`는 바이너리 응답을 못 받는다(JSON이 아니면 `null`). `Authorization`이 필요한 이미지는 ui-common `AuthorizedImage`(자리 표시 포함)나 `useAuthorizedImage`를 쓴다. 401에서 재발급하지 않고, 바뀌거나 사라지면 요청을 중단하고 blob URL을 revoke한다. 그 밖의 파일은 앱에서 `fetch`에 `Authorization`을 붙여 받는다.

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
