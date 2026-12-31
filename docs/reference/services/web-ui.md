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
- 날짜 칸의 조각을 모두 지우면 `onChange(null)`이 불린다. 앱이 `.myworld-seg`의 글자를 읽어 비었는지 가리지 않는다. 비울 수 있는 칸은 값을 비우고, 꼭 있어야 하는 칸은 `null`을 무시한다. 덜 적은 채 떠난 조각은 마지막 값으로 되돌아온다. 적던 글자를 두고 경고할 칸만 `onIncomplete`를 넘기고, 그동안 저장을 막는다. 규칙과 키보드 쓰는 법은 `apps/myworld-ui-common/README.md`의 `DatePicker`.
- 모달은 ui-common `Dialog`를 쓴다. `Dialog`가 `role="dialog"`·`aria-modal="true"`·이름(`aria-labelledby`), 포털, 뒤 화면 `inert`(+ `aria-hidden`), 첫 포커스, Tab 가두기, Escape, 바탕 누름(누름과 뗌이 둘 다 바탕일 때만), 연 자리로 포커스 복귀, `busy`일 때 닫지 않기를 맡는다. 겹친 창은 맨 위만 Escape·바탕 누름에 반응한다. `Dialog`로 그리지 않는 시트는 같은 훅(`useModalLayer`, `useModalEscape`, `useBackdropPress`, `trapTabIn`)을 쓴다.
- 로그인이 필요한 앱은 `useAuthSession`의 `checking`, `isLoggedIn`, `loginStalled`, `loginUnverified`, `retryLogin`을 ui-common `LoginRequired`에 넘겨 "로그인 확인 중", 로그인 화면으로 보내기, 실패 안내, "연결하지 못했어요" 안내를 그린다. 토큰을 주소에서 읽거나 `loginStalled`를 보지 않고 `redirectToLogin`을 부르지 않는다(로그인 화면과 끝없이 오간다). 흐름은 [jwt-security.md](../../explanation/jwt-security.md) 4.4.
- 로그인을 확인하지 못한 것(5xx, 408, 429, 네트워크 오류, 답 없음, 깨진 본문)을 로그아웃으로 보지 않는다. 로그인이 끝난 것은 서버가 분명히 거절했을 때(408과 429를 뺀 4xx)뿐이다. 쓰던 중이면 토큰과 화면을 두고 요청만 "로그인을 확인하지 못했어요. 잠시 뒤 다시 시도해 주세요."로 끝난다. 처음 열 때면 "연결하지 못했어요"와 "다시 시도"를 보이고(확인이 길어져도 25초에는 보인다), 망이나 화면으로 돌아오면 스스로 다시 확인한다. 4초가 지난 확인과 다시 시도의 실패 안내는 ui-common의 `useSlowCheck`, `useRetryNotice`가 정한다. 앱이 직접 여는 연결은 `refresh`가 오류로 끝나면 끊긴 것처럼 다시 붙고, `null`일 때만 멈춘다. `LoginRequired`를 쓰지 않고 스스로 로그인 화면으로 보내는 곳(블로그 운영 관리 `AdminArea.jsx`)도 `loginUnverified`를 먼저 본다. auth-ui의 첫 화면은 확인하지 못하면 로그인 칸을 보인다. 재시도 규칙은 `apps/myworld-ui-common/README.md`의 "로그인을 확인하지 못하면".
- 토큰을 갱신했을 때 로그인한 사용자(`sub`)가 앞 토큰과 다르면 `useAuthSession`이 토큰을 비우고 앱의 첫 화면(`/`)을 새로 불러온 뒤 "다른 계정으로 로그인되어 화면을 새로 열었어요."를 한 번 알린다("다시 로그인" 안내가 보이면 치운다). 401을 받은 요청은 다시 보내지 않는다. 앱마다 상태를 비우는 코드를 넣지 않는다. 앱이 직접 여는 연결은 `useAuthSession`의 `refresh`로 토큰을 갱신하고 `isLoggedIn`이 `false`가 되면 끊는다(invest, notify의 실시간 연결). 같은 사용자의 갱신은 화면을 새로 불러오지 않는다. 한계: 탭은 서버를 불러 토큰을 갱신하기 전에는 사용자가 바뀐 것을 알 수 없어, 그때까지는 앞 화면이 보인다. 자세한 동작은 `apps/myworld-ui-common/README.md`의 "로그인한 사용자가 바뀌면".
- 로그아웃은 `useAuthSession`의 `logout`을 부른다. 서버가 받아들였을 때만(2xx, 이미 로그아웃된 401) 토큰을 비우고 `true`를 돌려준다. 503은 `Retry-After`(없으면 1초, 길어도 5초) 뒤 한 번 다시 보내고, 그래도 안 되거나, 네트워크 오류거나, 요청 하나가 20초 안에 응답하지 않으면 로그인 상태를 그대로 두고 "로그아웃하지 못했어요. 다시 시도해 주세요." toast(`showToast`, 닫을 때까지 남는다)를 띄운 뒤 `false`를 돌려준다. 다시 보내기까지 합치면 길어도 약 45초(20초 + 대기 최대 5초 + 20초)다. 요청 중에는 다시 불러도 한 번만 보내고, 더보기 메뉴의 버튼은 그동안 "로그아웃하는 중…"이며 `aria-disabled`다(포커스는 남는다). 로그아웃 뒤에 앱 상태를 지우는 코드는 돌려받은 값이 `true`일 때만 지운다.
- 잠깐 뜨는 안내(toast, ui-common `showToast`)와 안내 줄(notify·auth-ui의 `Notice`)은 다르다. toast는 화면 위에 떠서 사라지거나 닫는 알림이고, 안내 줄은 칸 옆이나 본문 안에 자리를 차지하고 남는다. toast는 모달이 열려 있으면 그 안에 그려지고, 720px 이하에서는 위쪽에 뜬다.
- 훅은 모두 이른 `return`보다 위에서 부른다. 로그인 확인이 끝나는 순간 훅 수가 달라지면 React가 예외를 던져 로그인한 사용자에게 빈 화면이 나온다(invest가 그랬다). `verify.sh lint`가 `scripts/lint-hooks.mjs`와 루트 `eslint.config.mjs`로 `apps/` 전체(ui-common 포함)에 `react-hooks/rules-of-hooks` 하나만 오류로 본다. 예외 목록은 없고 `eslint-disable` 주석도 듣지 않는다. 규칙은 이름으로 훅을 가리므로 훅이 아닌 함수의 이름은 `use`로 시작하지 않는다. 앱마다 eslint 설정을 따로 두지 않는다. `apps/`의 모든 폴더에 틀린 코드를 하나씩 넣어 검사가 살아 있는지 먼저 보고, 검사가 보지 않는 화면 소스가 있으면 떨어진다. TypeScript 소스(`.ts`, `.tsx`)는 읽지 못해 늘 떨어진다.
- 브라우저 저장소(`localStorage`, `sessionStorage`)는 `try` 안에서 꺼낸다. 쿠키를 전부 막은 Chromium은 `window.localStorage`를 읽는 것만으로 `SecurityError`를 던지고, 첫 렌더(`useState` 초기값)에서 맞으면 화면이 통째로 빈 화면이 된다(invest, blog 글 화면이 그랬다). 기본 인자 `storage = globalThis.localStorage`도 함수 안의 `try`에 닿기 전에 던진다. 못 쓰면 값이 없는 것으로 보고 계속 그린다. 도우미: ui-common `getSafeLocalStorage`(테마·강조색), invest `src/safeStorage.js`, blog `src/lib/commentName.js`, yuunnmy `src/lib/browserStorage.js`, auth-ui `src/cookieNotice.js`. 앱마다 `App.jsx` 등이 저장소를 직접 부르지 않는지 보는 테스트가 있다.
- 화면 앱이 사용자에 딸린 값(직접 넣은 값, 쓰던 글, 이름, 설정)을 브라우저에 남길 때는 키를 ui-common `userStorageKey(키, accessToken)`로 만든다(`<키>:<사용자 id>`). `null`(사용자를 읽지 못함)이면 저장하지도 읽지도 않는다. 색과 테마처럼 기기의 것인 값은 그대로 둔다. 사용자에 딸린 값은 로그아웃해도 남고, 탈퇴하면 탈퇴한 그 주소(출처)의 것만 지워진다. ui-common `WithdrawalDialog`가 성공 답을 받은 뒤 두 저장소에서 `:<사용자 id>`로 끝나는 키를 지운다. 다른 주소에 남은 값과 `userStorageKey`를 쓰지 않은 키는 지워지지 않는다. 늦게 온 답으로 값을 쓰는 곳은 쓰기 전에 `isClearedUserKey(키)`를 보아 지운 값이 되살아나지 않게 한다(invest `writeStored`, yuunnmy `draftStatus.js`. node 시험이 읽는 파일은 `@myworld/ui-common/userStorage`에서 가져온다). 여러 줄을 한 키에 담는 값은 화면이 든 것을 통째로 쓰지 않고, 쓰기 바로 앞에 저장소를 다시 읽어 고친 칸만 합친다. 화면이 다른 탭이 쓴 줄을 모를 수 있다. invest의 옛 배당금(`investDividend:<사용자 id>`)은 여러 줄이 든 값이지만 이제 읽기만 하고 쓰지 않는다([invest.md](invest.md)).
- 쿠키가 막혔는지는 `navigator.cookieEnabled`로 알 수 없다. Chromium은 쿠키를 전부 막아도 `true`를 준다(2026-12-24 확인). 저장소 게터의 `SecurityError`가 신호다. 로그인 화면(auth-ui)은 이때 요청을 보내지 않고 "이 브라우저가 쿠키를 막고 있어 로그인할 수 없어요…"를 오류 줄에 보이고, 버튼을 누르면 같은 글을 다시 알린다. 저장소가 그냥 없는 문맥(`null`, DOM storage를 끈 웹뷰)은 쿠키가 될 수 있어 막지 않는다.
- 잡은 예외의 `message`를 사용자에게 그대로 보이지 않는다(브라우저의 영어 원문이다). 화면이 쓴 한글 문구만 보인다. auth-ui는 `LoginError`로 던진 문구만 그대로 쓰고 나머지는 `messageOf`가 쿠키 안내·네트워크 안내·기본 문구로 바꾼다.
- 디자인 토큰과 CSS는 zstack `design-system` 기준을 따른다.
- 오류·실패 안내는 `--mw-color-warning`(앰버)과 ! 아이콘을 쓴다. 빨강은 시세 상승과 위험 동작(`--mw-color-danger`)에만 쓴다.
- 서버가 계산·포맷한 값을 그대로 보여 준다(zstack `principle-thin-client`).
- 공용 `createApiClient`는 바이너리 응답을 못 받는다(JSON이 아니면 `null`). `Authorization`이 필요한 이미지는 ui-common `AuthorizedImage`(자리 표시 포함)나 `useAuthorizedImage`를 쓴다. 401에서 재발급하지 않고, 바뀌거나 사라지면 요청을 중단하고 blob URL을 revoke한다. 그 밖의 파일은 앱에서 `fetch`에 `Authorization`을 붙여 받는다.

## 가로 넘침

- 기준: 폭 320~412에서 문서가 가로로 밀리지 않는다(`scrollWidth`가 `clientWidth` 이하). 표는 `TableWrap` 안에서만 가로로 밀린다. `overflow-x: hidden`으로 덮지 않는다.
- `auto-fit`·`auto-fill` 격자의 최소 폭은 `minmax(min(360px, 100%), 1fr)`처럼 `min(값, 100%)`로 쓴다. 값만 쓰면 그보다 좁은 화면에서 칸이 그 폭으로 남아 화면 밖으로 나간다. admin은 `src/layout.test.js`가 확인한다.
- `verify:e2e` 화면은 폰 폭을 390 하나로, `scrollWidth - window.innerWidth`로 잰다. 그래서 390보다 좁을 때만 넘치는 것(admin의 360px 칸은 왼쪽 여백 24px를 더해 384px라 390에서는 오른쪽 여백만 먹고 넘침 0)과 세로 스크롤 막대가 자리를 차지하는 브라우저의 넘침(창 390, `clientWidth` 375)은 못 잡는다. 넘침은 경고로만 찍히고 실패는 아니다. 화면을 고치면 320·360에서도 열어 본다.
- `html`과 `body`에 px 글자 크기를 박지 않는다(브라우저의 큰 글자 설정과 큰 글자 검사가 먹지 않는다).
- 글자를 키운 기기(200%)에서도 문서가 가로로 밀리지 않고 모든 단추를 누를 수 있어야 한다. 폭과 글자 크기의 조합마다 예외를 두지 않고, 남은 자리로 모양이 바뀌게 한다: 줄바꿈(`flex-wrap`, `auto-fit`)이나 글자 크기를 따르는 `@container (max-width: …em)`. `@media`의 `em`은 앱의 글자 크기가 아니라 브라우저 기본값을 따른다. admin 헤더의 탭 줄(`40em`)과 portfolio 헤더의 새 포트폴리오 버튼(자리가 없으면 "+"만 남고 이름은 `aria-label`)이 이 방법이다.
- 날짜 칸(`.myworld-segmented-date`)은 조각과 달력 버튼이 다 들어가는 폭보다 좁아지지 않는다(`min-width: max-content`). 날짜 칸을 나란히 놓는 줄은 `flex-wrap: wrap`으로 두고 칸에 `min-width: 0`을 주지 않는다. 그러면 자리가 모자랄 때 위아래로 놓인다. react-datepicker는 `withPortal`일 때 바깥 상자에 `.react-datepicker-wrapper` 클래스를 주지 않으므로 그 이름으로 고르지 않는다. `datePickerWidth.test.js`가 확인한다. 자리 글자("MM", "YYYY")는 숫자보다 넓고, Pretendard를 못 받으면 브라우저의 대체 글꼴마다 폭이 다르다(Firefox의 "MM"이 가장 넓다). 칸 폭을 바꾸면 줄바꿈이 달라지므로, 빈 조각의 양옆 틈을 자리 글자에 내주어 맞춘다.

## 서비스 워커 (`public/sw.js`)

- 앱마다 `public/sw.js`가 하나 있고 번들되지 않는다. 9개가 같은 모양이라 하나를 고치면 나머지도 같이 고친다(blog는 공개 글 읽기가, plan은 웹 푸시 핸들러가 더 있다). `apps/myworld-home-web/src/serviceWorker.test.js`가 9개를 가짜 서비스 워커 환경에서 돌려 아래 규칙을 확인한다.
- 서비스 워커가 대신 받는(`respondWith`) 것은 같은 출처 GET뿐이다. GET이 아닌 요청, 다른 출처(API 게이트웨이) 요청, `Authorization` 헤더가 붙은 요청은 `respondWith` 없이 return해 브라우저에 그대로 맡긴다. 로그인 응답, POST, SSE 스트림이 서비스 워커를 거치지 않는다.
- 대신 받은 요청은 네트워크 우선이다. 캐시를 찾는 것은 네트워크가 실패하거나 중단됐을 때(오프라인, 화면 서버에 닿지 않음)뿐이고, 캐시에도 없으면 `Response.error()`를 준다. 서버가 응답을 준 경우(5xx 포함)는 껍데기든 정적 자산이든 그 응답을 그대로 돌려준다. 화면 서버 앞단이 5xx를 주면 캐시에 껍데기가 있어도 브라우저는 서버의 오류 화면을 보인다(옛 sw.js도 5xx는 그대로 돌려줬다). `respondWith`에 `undefined`가 넘어가면 "Failed to convert value to Response" 예외가 난다.
- `Response.error()`로 끝난 요청마다 Chromium은 서비스 워커 콘솔에 `The FetchEvent for "…" resulted in a network error response: the promise was resolved with an error response object.` 경고를 한 줄 찍는다. 브라우저가 네트워크 오류 응답에 찍는 줄이고 예외가 아니다. 이 줄을 없애려고 가짜 200이나 빈 응답을 돌려주지 않는다. 볼 것은 처리 안 된 예외(`Uncaught (in promise)`) 0건이다.
- 화면 껍데기: 화면 이동(navigate) 응답이 200 `text/html`이고 요청 경로가 파일 모양(확장자로 끝나는 경로: `/50x.html`, `/icon-192.svg`)이 아니면 본문만 새 응답에 담아 고정 키 하나(`<출처>/index.html`)로 캐시에 넣는다. 요청 주소를 키로 쓰지 않고 받은 응답을 그대로 넣지도 않는다. 로그인 뒤 돌아오는 주소가 `/…?accessToken=<JWT>` 모양이라, 그대로 넣으면 캐시 키와 캐시된 응답의 주소에 토큰이 남는다. nginx가 `index.html`에 `no-store`를 붙여도 넣는다(누구에게나 같은 공개 파일이고, 넣지 않으면 오프라인에서 화면이 열리지 않는다). 오프라인이거나 화면 서버에 닿지 않을 때(연결 실패) 어떤 화면 이동에도 이 껍데기를 준다. 네트워크가 되면 늘 새 껍데기로 바뀐다. 파일 모양 경로로 간 화면 이동은 정적 자산으로 다뤄 껍데기 키를 바꾸지 못한다(`/index.html`만 예외로 껍데기다). nginx의 오류 페이지 `/50x.html`을 직접 열어도 껍데기는 그대로다. 오프라인에서 그런 주소로 화면 이동을 하면 캐시의 그 파일을, 없으면 껍데기를 준다.
- 정적 자산(같은 출처의 그 밖의 GET): 쿼리가 없는 200 응답만 캐시에 넣는다. `Cache-Control`에 `no-store`·`private`가 있으면 넣지 않는다(nginx가 없는 경로에 주는 `index.html`이 여기서 걸러진다). 쿼리가 붙은 요청은 대신 받되 캐시에 넣지도 캐시에서 찾지도 않는다. 80개까지만 남기고 오래된 것부터 지운다. 80은 가장 큰 빌드(blog, 파일 64개)가 통째로 들어가는 크기다. 배포가 거듭돼 옛 해시 파일이 쌓이는 것을 막는다. 오프라인인 동안 캐시의 껍데기가 상한에서 밀려난 자산을 부르면 그 자산은 네트워크 오류가 되어 화면이 열리지 않는다. 온라인에서 한 번 열면 풀린다.
- 캐시에 넣은 것은 화면 껍데기와 정적 자산뿐이라 로그인한 사람의 데이터는 어느 앱의 캐시에도 없다. 오프라인에서 열린 화면은 API를 부르지 못해 앱이 보여 주는 오류나 로그인 화면으로 간다.
- blog만 다른 출처 응답을 캐시에 남긴다(읽은 글을 오프라인에서 다시 열기). 공개 글 읽기(`/api/v1/blog/posts`, `/posts/{slug}`, `/posts/{slug}/comments`, `/categories`, `/tags`, `/series`의 GET)의 200 응답이다. 공개 글 API는 다른 출처(게이트웨이)라서 blog만 이 경로를 허용 목록(`PUBLIC_READ`)으로 둔다. sw.js는 `VITE_*`를 읽지 못해 출처가 아니라 경로로 가린다.
- blog의 캐시 키에는 글을 가리키는 데 필요한 것만 쓴다. 글 목록은 아는 쿼리(`category`, `tag`, `series`, `page`, `size`)만 이름순으로 쓰고, 나머지 경로는 쿼리가 없다. 모르는 쿼리(`access_token`, `accessToken` 포함)가 붙었거나 같은 쿼리가 두 번 온 요청은 대신 받지 않는다. `Authorization` 헤더가 있는 요청, `credentials: include` 요청, `/api/v1/blog/admin/...`도 대신 받지 않는다. 그래서 초안·관리 응답은 캐시에 들어가지도 캐시에서 나오지도 않는다. 공개 읽기 경로나 목록 쿼리를 더하거나 로그인한 사람에게 다른 내용을 주는 공개 경로가 생기면 `PUBLIC_READ`·`LIST_QUERY`와 시험을 같이 고친다.
- blog 공개 글 캐시의 상한은 글(`/posts/{slug}`) 50개, 댓글 50개, 목록류(글 목록 쪽, 카테고리, 태그, 시리즈) 50개다. 넘으면 오래된 것부터 지운다. 글 하나를 읽으면 글과 댓글이 한 쌍으로 들어가므로 종류별로 세어 "최근에 읽은 글 50개"가 남게 했다. 글 하나가 10KB쯤이라 셋을 다 채워도 2MB 안팎이다.
- 네트워크가 404·403·410을 주면 그 캐시 항목을 지운다(blog의 글이면 그 글의 댓글도 같이). 숨기거나 지운 글은 온라인에서 다시 열 때 캐시에서 사라진다. 오프라인인 동안에는 이미 받은 글이 그대로 보일 수 있다(브라우저 캐시와 같은 성질). 숨긴 글의 제목이 든 목록 쪽도 그 목록을 온라인에서 다시 받을 때까지 남는다. 고친 글도 온라인에서 한 번 읽어야 새 본문으로 바뀐다.
- 캐시에 넣는 범위를 바꾸면 `CACHE` 이름을 올린다. activate가 이름이 다른 캐시를 지운다. install의 `skipWaiting`과 activate의 `clients.claim`으로 새 배포 뒤 새 sw.js가 바로 넘겨받는다.
- 브라우저는 그 앱으로 화면 이동을 할 때마다 sw.js를 다시 확인한다. nginx 이미지의 `/sw.js` 응답에는 `Cache-Control`이 없지만(이 문서를 쓸 때의 사실, nginx 설정), 등록의 기본값(`updateViaCache: 'imports'`)에서 브라우저는 sw.js 본문을 받을 때 HTTP 캐시를 쓰지 않는다. HTTP 캐시를 쓰는 설정이나 옛 브라우저에서도 마지막 확인에서 24시간이 지나면 HTTP 캐시를 건너뛴다. 그래서 새 sw.js는 다음 화면 이동 때, 늦어도 24시간 안에 퍼진다.
- 배포 메모(T-63): 이 변경 전의 invest sw.js는 대시보드 SSE를 중계했다. 그 스트림이 열려 있는 탭에서는 새 sw.js가 waiting에 머무르므로, 배포 뒤 열어 둔 invest 탭은 새로 고침해야 새 서비스 워커가 된다. 새 sw.js는 SSE를 중계하지 않아 이번 한 번만 생기는 일이다.
- plan의 sw.js에는 웹 푸시(`push`, `notificationclick`) 핸들러가 더 있다.

## 앱 색 규칙

- admin 다크 팔레트도 공통 `--mw-color-*` 토큰에 잇는다(앱별 slate 다크 금지).
- 상태색(green·amber·red·purple)을 글자로 쓸 때는 글자 전용 토큰(`--color-*-text`)을 쓴다. 앱 팔레트의 `#23C96E`·`#F2AB28`·`#12B76A`는 흰 바탕 글자로 AA 미달이다. admin은 `src/contrast.test.js`가 확인한다.
- 달력과 날짜 고르기의 일요일·공휴일(빨강), 토요일(파랑) 글자는 `--mw-color-sunday`, `--mw-color-saturday`를 쓴다. `danger`나 앱의 `primary`를 빌려 쓰지 않는다. 라이트·다크와 옅게 칠한 칸 위에서 4.5:1 이상이고 plan의 `src/dayColors.test.js`가 확인한다.
- ui-common CSS가 앱 토큰(`--color-bg-surface` 등)을 읽을 때는 공통 토큰을 대체값으로 둔다(`var(--color-bg-surface, var(--mw-color-bg-surface))`). yuunnmy처럼 `--mw-color-*`만 쓰는 앱에서 앱 토큰이 비면 화면을 내릴 때 공통 머리(`AppHeader`) 바탕이 투명해져 본문 글과 겹쳐 보였다. `header.test.js`와 e2e 화면의 `headerOpaque` 확인이 이를 막는다.
- 사용자 강조색(accent)은 작은 글자에 쓰지 않는다. 테두리·옅은 바탕·막대·큰 숫자에만 쓴다.

## 공통 헤더 (`AppHeader`, `header.css`)

- 제품 이름표(`.brand-tag`)는 글자가 `--color-text-2`, 바탕이 `--color-primary`를 10% 섞은 값이다. 테마 색이 무엇이든 라이트·다크에서 4.5:1 이상이고, `header.test.js`가 고를 수 있는 색 전부로 계산해 확인한다.
- 헤더 아이콘 버튼(`.svc-menu-btn`, `.app-header-icon-btn`, 헤더 안의 `.myworld-onboarding-trigger`)은 보이는 크기 32px에 `::before`로 누를 곳만 44px로 넓힌다. 크기는 `.app-header`의 `--header-btn-size`(32px)와 `--header-hit-size`(44px)로 정하고, 720px 이하에서는 보이는 크기도 44px이다(온보딩 가이드 버튼은 32px 그대로, 누를 곳만 44px).
- 가운데 탭(`.nav-tab`, 지금은 admin만 쓴다)도 `::before`로 누를 곳을 `--header-hit-size`(44px)로 넓힌다. 스크롤 영역(`.header-nav-tabs`)은 밖으로 나간 `::before`를 잘라 누를 수 없게 하므로 위아래로 9px 여백을 두고 `-6px` margin으로 되돌린다. 탭 줄의 바탕과 테두리는 감싸는 `.header-center`가 그린다. 탭을 고치면 누를 곳을 `elementFromPoint`로 재어 확인한다.
- 누를 곳이 겹치지 않게 `.header-controls`와 `.header-more-children`의 간격은 두 크기의 차(12px) 이상이다. 앱이 헤더나 더보기 메뉴에 이 버튼들을 직접 나란히 놓을 때는 좌우·위아래로 6px 이상 띄운다. `::before`는 `position: relative`인 버튼 위에 놓이므로 더 가까이 붙이면 이웃 컨트롤의 가장자리를 가린다.
- 앱이 헤더에 넣는 아이콘 버튼은 `.app-header-icon-btn`을 쓴다(plan의 알림 벨). 글자 버튼(invest 종목검색, portfolio 새 포트폴리오)은 보이는 높이를 두고 앱 CSS에서 `::before`로 누를 곳만 `--header-hit-size` 높이로 넓힌다. 이 변수는 `.app-header` 안에서만 읽힌다.

## 디자인 기준

- 비교 기준: 캘린더는 Google Calendar, 투자는 토스증권, 블로그는 velog. 그리고 Material, Apple HIG, WCAG.
- 점검은 데스크톱·모바일 폭, 라이트·다크 모두 찍는다. 항목마다 스크린샷·레퍼런스·심각도를 붙인다.
- 명백한 버그는 앱별 PR로 고친다. 디자인 방향은 제안만 하고 주인이 정한다.
- 주인 취향: 헤더의 제품 이동 버튼 같은 UI에서 "AI 티" 나는 장식을 빼고 심플하게 만든다.
- 디자인 방향을 제안할 때는 글로만 쓰지 않고 예시 화면(스크린샷·목업)을 함께 보여 준다.

## 화면 e2e (`scripts/e2e-screens.mjs`)

- 장면이 실패하면 스크린샷 폴더의 `failures.json`에 일어난 순서로 남는다: 장면, 그때의 주소, 오류 처음 몇 줄, 콘솔 오류와 실패한 요청(처음 몇 줄과 건수), 스크린샷. 출력에는 묶음마다 첫 실패 하나만 풀어 찍고 뒤따른 실패는 수만 찍는다. 흔들림을 볼 때는 맨 위 "첫 오류"부터 읽는다.
- 앱마다(auth 제외) 토큰 없이 여는 장면이 둘 있다: 쿠키로 silent 로그인을 지나는 `silent-login`, 로그인 화면으로 가는 `login-none`. 처리 안 된 예외는 일부러 오류를 만든 장면에서도 실패다. 자세한 것은 [screen-e2e.md](../../how-to/screen-e2e.md)의 "로그인 길 장면".
- 기록의 주소는 출처와 경로만 남는다. 쿼리(`?accessToken=` 등)와 토큰 모양 글자는 지운다(`scrubUrl`, `scrubText`). 기록에 새 값을 더할 때도 이 함수를 거친다.
- 장면은 저마다 새 브라우저 컨텍스트에서 시작하고, 실패하거나 예외가 나도 닫은 뒤 다음 장면으로 간다. 서버에 남는 값(같은 시드 사용자의 리뷰)은 장면끼리 같이 쓴다.
- 앱의 dev 서버는 `scripts/e2e-vite-server.mjs`로 띄우고 의존성 캐시를 서버마다 `<앱>/node_modules/.vite-e2e/<포트>`로 따로 쓴다. 같은 앱 폴더에서 Vite dev 서버 여러 개가 캐시(`node_modules/.vite`) 하나를 같이 쓰면 서로의 묶음을 바꿔 놓아, 그 가운데 한 서버가 React를 두 벌 읽고("Invalid hook call") 끝날 때까지 빈 화면이 된다(T-65: 찬 캐시로 서버 3개를 띄우면 24번에 5번). 장면이 많아 세 묶음으로 나뉘는 yuunnmy만 떨어지던 이유다.
- 지어낸 응답(`fulfill`의 `respond`)은 요청 횟수로 답을 바꾸지 않는다. dev는 `React.StrictMode`라 화면을 열 때 effect가 두 번 돌아 같은 요청이 두 번 나가고, 두 응답이 그려지는 순서는 정해져 있지 않다. 페이지가 어디에 다녀왔는지 같은 상태로 답을 정한다(`REVIEW_LIST_STATUS_FULFILL`).
- 조작에 고정 대기를 더하거나 5초 제한을 늘려 흔들림을 덮지 않는다. 먼저 `failures.json`의 첫 오류로 원인을 가린다.

## 로그인 화면(auth-ui)의 오류 줄과 안내 줄

- 줄은 `src/Notice.jsx`의 `LiveNotice` 하나로 그린다. 경고 톤(오류·실패)은 `--mw-color-warning` 글자와 ! 아이콘에 `role="alert"`, 정보 톤(취소, 가입됨)은 `--mw-color-text-secondary` 글자와 i 아이콘에 `role="status"`다. 이모지와 빨강은 쓰지 않는다. ui-common에 같은 컴포넌트가 생기면 그쪽으로 옮긴다.
- live 영역은 빈 채로 먼저 그리고 80ms 뒤에 글을 넣는다. 그래서 화면이 뜰 때부터 있는 안내(주소의 `error` 코드, 만료된 소셜 대기 정보)도 한 번 읽힌다. 오류를 놓을 때마다 비웠다가 다시 넣으므로 같은 오류를 다시 내도 다시 읽힌다(`notice.js`의 `lineReducer`, `announce`).
- 요청을 보내지 않고 멈추는 자리(쿠키 막힘)는 `errorLine.announce(글)`을 부른다. 같은 글을 다시 알리고 포커스를 줄로 옮긴다.
- 자리: 로그인·가입·소셜 확인의 오류는 버튼 위의 오류 줄이다. 어느 칸의 오류인지 알 때만 그 칸 바로 아래에 보이고 칸이 `aria-describedby`로 가리킨다: 가입 화면의 아이디(아이디 규칙, 이미 쓰는 아이디 `AUTH010`, 짧은 아이디 `AUTH049`)와 닉네임(`AUTH016`), 소셜 가입의 닉네임(`AUTH016`·`AUTH046`·`AUTH047`, 글자 칸이 하나라서다). 가입 화면의 아이디 칸 아래에는 규칙 안내 줄("영문 소문자, 숫자, _ . - 로 4~30자")이 늘 보이고 오류는 그 아래에 온다.
- 그 밖의 안내: 소셜 로그인이 돌려보낸 안내(`oauth_cancelled`는 정보 톤, `oauth_failed`·`oauth_provider_unavailable`은 경고 톤)는 소셜 버튼 바로 위(버튼이 없으면 카드 위쪽), "가입됐어요. 로그인해 주세요."는 카드 위쪽이다.
- 화면이 쓰는 문구는 `src/authFlow.js`의 `MSG`에 모여 있고 말투는 "~어요/~주세요" 하나다. 서버 문구(`detail`)는 화면이 아는 코드일 때만 그대로 보인다: 소셜 대기 조회의 `AUTH044`, 소셜 확인·잇기·가입의 `SOCIAL_CODES`, 닉네임 없음(`AUTH016`), 길이·문자 검사(`AUTH046`·`AUTH047`, 어느 칸인지 서버 문구가 알려 준다). 모르는 코드거나 코드가 없으면 화면의 기본 문구다. 아이디·비밀번호 로그인과 가입의 그 밖의 실패는 서버 문구를 보이지 않는다(계정이 있는지 알려 주지 않는다).
- 가입은 됐는데 이어지는 자동 로그인이 안 되면 가입을 다시 보내지 않고 로그인 화면으로 보낸다. 아이디는 채워 두고 비밀번호는 비운다(`signUpThenLogin`).
- 429는 어느 화면에서나 "요청이 너무 많아요. 잠시 뒤 다시 시도해 주세요."다. `AUTH050`은 서버가 준 뜻에 맞는 안내를 보인다.
- 소셜 확인·잇기·가입이 더 진행될 수 없으면(409, 410, `AUTH009`·`AUTH013`·`AUTH017`, 규칙은 `authFlow.js`의 `socialEnded` 하나) 대기 정보를 버리고 로그인 화면으로 돌아가 오류 줄에 까닭을 보인다. 포커스는 제목이 받는다(오류 줄은 `role="alert"`라 스스로 읽힌다). 그 밖의 실패(5xx, 429, 네트워크 오류, 닉네임 값)는 그 화면에 남고 넣은 닉네임도 그대로다.
- 소셜 대기 조회가 429, 5xx, 네트워크 오류면 만료로 보지 않고 "소셜 로그인 확인" 화면에서 다시 확인하게 한다. 대기 토큰은 화면 메모리에만 있어 새로 고치면 사라진다.
- 떠난 화면의 요청이 늦게 실패하면 버린다. 같은 화면으로 돌아왔어도 같다. 늦게 온 로그인 성공은 이어 간다(서버에서 이미 로그인됐다). 화면은 `goTo`로만 옮긴다(`screenVisits`가 화면마다 요청과 "진행 중" 표시를 가린다).
- 입력 칸은 모두 `htmlFor`와 `id`로 label과 잇는다. 제공자 이름은 소셜 버튼과 확인·가입 화면이 같은 것(`PROVIDER_LABEL`)을 쓴다.
- 글자 버튼(`.auth-ghost`)과 소셜 버튼의 누를 곳은 44px 이상이고, 카카오와 구글 버튼의 높이는 같다.

## 개발자 센터 (home `/developer`)

- 로그인한 사용자가 개인 API 키를 만들고, 보고, 끊고, 쓰는 법을 보는 화면이다. 코드는 `apps/myworld-home-web/src/developer/`, 키의 규칙은 [open-api.md](../open-api.md), API의 모양은 [auth-gateway.md](auth-gateway.md) "개인 API 키"에 있다.
- 들어가는 길은 홈 머리의 더보기 메뉴 하나이고 로그인했을 때만 보인다. 로그인하지 않고 주소로 열면 로그인 화면으로 갔다가 `/developer`로 돌아온다. 홈의 다른 화면은 지금처럼 로그인 없이 본다. 홈에는 라우터가 없고 `App.jsx`가 주소를 보고 둘 가운데 하나를 그린다.
- 비밀번호와 키 원문은 `CreateKeyDialog`의 상태에만 있다. 비밀번호는 보내면서 지우고, 원문은 창이 닫히면 사라진다. 저장소, 주소, 콘솔에 남기지 않는다. 화면 장면이 이것을 0.1초마다 본다(`watchDevSecrets`).
- 원문이 보이는 창은 바탕 누름과 Escape로 닫히지 않고 "닫기"로만 닫힌다. 다시 볼 수 없는 값이라 잘못 눌러 잃지 않게 한 예외다. 만든 창은 만들기 창이 그대로 바뀐 것이라 제목과 경고가 저절로 읽히지 않으므로, 포커스를 받는 "키 복사"의 설명(`aria-describedby`)으로 잇는다. 원문은 설명에 넣지 않는다.
- 만들기는 한 번만 보낸다. 답이 올 때까지 칸과 단추를 잠그고, 누르고 있는 Enter가 거듭 보내는 누름은 버린다(`ignoreHeldEnter`). 30초 동안 답이 없으면 끊는다. 공통 클라이언트가 401에서 토큰을 다시 받아 한 번 더 보내는 것은 그대로다(401은 gateway가 거절한 것이라 키가 만들어지지 않았다).
- 실패를 가리는 규칙은 `apiKeys.js`의 `createFailure` 하나다. 429는 auth 것이든 gateway 것이든 `Retry-After`로 "n분 뒤에"(1분이 안 되거나 없으면 "잠시 뒤에")를 보이고 비밀번호가 틀렸다고 하지 않는다. 답이 없거나 5xx면(`AUTH057` 제외) 키가 만들어졌는지 모르는 것이라 목록을 다시 읽고 모르는 키를 끊으라고 안내한다.
- 할 수 있는 일은 서버의 목록(`/scopes`)을 그대로 보인다. 하나뿐이면 골라 두고, 둘 이상이면 비워 둔 채 하나 이상 고르게 한다. 쓰는 법 예시는 알림 보내기만 있다.

## 열린 과제

- 화면 개선 D1~D11 (2026-12-15 myworld-web에 넘겼던 목록). 전환하면서 남은 항목을 planner 대기열로 옮긴다.
