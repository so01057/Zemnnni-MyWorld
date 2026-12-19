# myworld-yuunnmy-desktop: 네이버 에디터 붙여넣기 시험 도구

데스크톱 앱(T-40p)을 만들기 전에, 블로그 주인 Windows PC에서 네이버 블로그 글쓰기 창에 초안을 어떻게 넣어야 하는지 시험하는 도구다. 실제 네이버 시험 결과로 T-40p spec을 정한다.

- 설치된 Chrome을 전용 프로필(`%LOCALAPPDATA%\myworld-yuunnmy-desktop\profile`)로 연다. 평소 쓰는 Chrome 프로필(`%LOCALAPPDATA%\Google\Chrome\User Data`)은 쓰지 않고, `--profile-dir`가 그 폴더(나 그 안·위 폴더)를 가리키면 브라우저를 열기 전에 종료 코드 64로 끝난다.
- 네이버 로그인은 사람이 그 창에서 직접 한다. 도구는 아이디·비밀번호를 받지도 저장하지도 않고, 로그인 쿠키가 생겼는지만 본다(값은 읽지 않는다).
- 지어낸 초안 하나(`src/main/resources/sample-draft.json`: 제목, 글 블록, 사진 3장, 소제목·구분선·인용구)와 도구가 그때 만드는 단색 사진만 넣는다. MyWorld API는 부르지 않는다.
- 끝에 **임시저장**만 누른다. **발행은 어떤 경우에도 누르지 않는다.** 모든 클릭과 키 입력은 누르기 전에 대상(과 그것을 감싼 버튼·링크)의 글자·속성을 보고, "발행"이나 "publish"가 있으면 그 자리에서 멈추고 종료 코드 2로 끝난다(`PublishGuard`, `SafeActions`). 멈춘 회차도 그때까지의 결과를 보고서에 남긴다(아래 [보고서](#보고서)).
- 블로그 아이디는 실행할 때 입력하거나 `--blog-id`로 받아 글쓰기 주소에만 쓴다. 파일·보고서·로그에 남기지 않는다.

## 무엇을 시험하나

새 글쓰기 창을 회차마다 하나씩 열어(기본 3회차) 같은 초안을 넣고 각각 임시저장한다. 회차마다 블록 종류별로 먼저 쓰는 넣기 방법이 다르다. 먼저 쓴 방법이 아무것도 넣지 못하면 다음 방법으로 이어서 넣는다.

| 블록 | 1회차 | 2회차 | 3회차 |
|---|---|---|---|
| text, heading | 클립보드 HTML 붙여넣기(Ctrl+V) | paste 이벤트 직접 보내기 | 키 입력(문단은 Enter, 줄바꿈은 Shift+Enter) |
| quote | 에디터 인용구 버튼 + 글자 입력 | 클립보드 HTML 붙여넣기 | paste 이벤트 |
| divider | 에디터 구분선 버튼 | 클립보드 HTML(`<hr>`) | 클립보드 HTML(`<hr>`) |
| image | 사진 버튼 + 파일 선택 창(setFiles) | 파일 입력에 바로 setInputFiles | 사진 파일 paste 이벤트 |

블록마다 넣기 전후의 에디터 모양을 비교해 남긴다.

- 글: 글이 끝에 그대로 붙었는지, 줄바꿈(문단·`<br>`)이 그대로인지, 컴포넌트 종류(소제목·인용구)가 맞는지, 서식(굵게·정렬·글자색)이 남았는지
- 사진·구분선: 하나 늘었는지, 맨 끝(넣은 자리)에 있는지
- 회차마다: 전체 순서가 초안과 같은지, 임시저장이 확인됐는지(저장 확인 문구가 새로 보였는지)

## 주인 PC에서 빌드

JDK 21이 있는 주인 PC에서 한다. 저장소 루트 빌드(`npm run verify`)와 따로 도는 독립 Gradle 프로젝트다.

```bat
cd apps\myworld-yuunnmy-desktop
gradlew.bat test
gradlew.bat jpackageImage
```

- `test`는 로컬에 띄운 가짜 에디터(`src/test/resources/fake-editor.html`, 127.0.0.1)로만 넣기·임시저장·발행 안전장치를 본다. 설치된 Chrome이 있어야 하고, 실제 네이버에는 접속하지 않는다.
- `jpackageImage`는 `build\jpackage\myworld-yuunnmy-desktop\` 폴더(약 370MB, Java 런타임 포함)를 만든다. WiX는 필요 없다.

## 블로그 주인 PC로 복사

`build\jpackage\myworld-yuunnmy-desktop\` 폴더를 통째로 zip이나 USB로 옮겨 아무 곳에나 푼다. 블로그 주인 PC에는 Chrome만 설치되어 있으면 되고 JDK는 필요 없다. 도구는 브라우저를 내려받지 않는다.

## 실행

1. `myworld-yuunnmy-desktop.exe`를 더블클릭하면 콘솔 창이 뜬다.
2. 블로그 아이디를 입력하고, 안내가 나오면 Enter를 누른다.
3. 열린 Chrome 창에서 네이버에 직접 로그인한다(처음 한 번. 전용 프로필에 로그인이 남아 다음에는 건너뛴다).
4. 로그인이 확인되면 도구가 글쓰기 창을 열고 초안을 넣고 임시저장한다. 끝날 때까지 마우스·키보드를 건드리지 않는다. 이 동안 Windows 클립보드를 덮어쓴다.
5. 콘솔에 보고서 위치가 나오면 Enter로 닫는다.

| 인자 | 뜻 |
|---|---|
| `--blog-id 아이디` | 묻지 않고 이 아이디의 글쓰기 주소를 연다. 저장·기록하지 않는다 |
| `--passes 1~3` | 회차 수(기본 3). 회차마다 임시저장 글이 하나 생긴다 |
| `--config 파일.json` | 주소·선택자 몇 칸만 덮어쓴다(아래 [선택자 고치기](#선택자-고치기)) |
| `--draft 파일.json` | 다른 지어낸 초안(블록 포맷과 같은 모양) |
| `--profile-dir 폴더` | 전용 Chrome 프로필 폴더(기본 `%LOCALAPPDATA%\myworld-yuunnmy-desktop\profile`). 기본 Chrome 프로필 폴더를 주면 종료 코드 64 |
| `--reports-dir 폴더` | 보고서를 다른 곳에 쓴다(기본 `%LOCALAPPDATA%\myworld-yuunnmy-desktop\reports`) |
| `--channel 이름` | Playwright 브라우저 채널(기본 `chrome`). Chrome이 없고 Edge만 있으면 `msedge` |
| `--headless` | 창 없이 연다. 로그인을 사람이 해야 하므로 이미 로그인이 남은 전용 프로필에서만 쓴다 |
| `--yes` | 시작 전 Enter 확인을 건너뛴다 |
| `--help`, `-h` | 사용법과 종료 코드를 보여 주고 0으로 끝난다 |

### 종료 코드

| 코드 | 뜻 |
|---|---|
| 0 | 모든 회차를 임시저장했다 |
| 1 | 실패했거나 일부 회차만 저장했다(보고서 `result`가 `FAILED`·`PARTIAL`), 또는 보고서를 쓰지 못했다 |
| 2 | 발행 안전장치로 멈췄다(보고서 `result`가 `STOPPED_BY_GUARD`) |
| 64 | 잘못된 인자, 잘못된 블로그 아이디, 또는 `--profile-dir`가 기본 Chrome 프로필 폴더다. 브라우저를 열지 않는다 |

### 선택자 고치기

기본 주소·선택자는 `src/main/resources/naver-editor.json`에 있다. 네이버 화면이 달라 버튼을 못 찾으면, 다시 빌드하지 않고 바꿀 칸만 담은 JSON을 `--config`로 준다.

예를 들어 회차마다 사진 넣기가 실패하고 `fail-p1-b02.png`에 사진 버튼 모양이 다르게 보이면:

1. 도구가 연 Chrome 창에서 글쓰기 창을 열고 F12(개발자 도구)로 그 버튼을 찍어 class를 본다. 에디터는 iframe(`mainFrame`) 안에 있다.
2. 바꿀 칸만 담은 파일을 앱 폴더 옆에 만든다. 예: `fix.json`

   ```json
   {
     "imageButton": "button[class*=image-toolbar-button]",
     "saveButton": "button[class*=save_btn]",
     "saveConfirmPattern": "저장\\s*(되었|됐|완료)",
     "settleMs": 1500
   }
   ```

3. 그 파일을 주고 한 회차만 다시 해 본다.

   ```bat
   myworld-yuunnmy-desktop.exe --config fix.json --passes 1
   ```

- 덮어쓰기는 맨 위 칸 단위다. `componentTypes`처럼 안에 칸이 있는 값을 바꾸려면 그 안의 칸을 모두 적는다.
- 칸 이름은 `naver-editor.json`과 같다: `popupCloseButtons`, `title`, `component`, `paragraph`, `componentTypes`, `imageButton`, `fileInput`, `dividerButton`, `quoteButton`, `saveButton`, `saveConfirmPattern`, 그리고 기다리는 시간 `editorTimeoutMs`, `loginTimeoutMs`, `imageTimeoutMs`, `settleMs`.
- 찾은 선택자는 보고서와 함께 T-40p spec에 넘긴다. `fix.json`에 블로그 아이디나 글 내용을 넣지 않는다.

`saveButton`이 발행 버튼을 가리키게 잘못 적어도 안전장치가 누르기 전에 멈추고 종료 코드 2로 끝난다.

## 보고서

`%LOCALAPPDATA%\myworld-yuunnmy-desktop\reports\<날짜-시각>\`

- `report.txt`: 사람이 읽는 표. 회차·블록 번호·종류·방법·성공 여부·걸린 시간·확인 항목(글, 줄바꿈, 종류, 위치, 서식)
- `report.json`: 같은 내용. T-40p spec을 쓸 때 이 파일을 넘긴다
- `fail-p<회차>-b<블록>.png` 등: 실패한 단계의 화면 캡처
- `stopped-publish-guard.png`: 발행 안전장치로 멈춘 순간의 화면 캡처

발행 안전장치로 멈춰도 보고서를 쓴다. `result`는 `STOPPED_BY_GUARD`, `error`(`report.txt`의 "멈춘 이유")는 무엇을 누르려다 멈췄는지(예: `발행으로 보이는 대상이라 누르지 않음: 임시저장 버튼 (속성 class)`)이다. 멈춘 회차는 `stoppedByGuard: true`로 표시되고 그때까지 넣은 블록 결과를 그대로 담는다. 멈춘 블록의 마지막 시도 `error`에도 같은 이유가 남는다.

보고서에는 블로그 아이디·제목·글 내용·주소가 없다(오류 문구는 첫 줄만 남기고 주소·이메일·아이디를 가린다). 화면 캡처에는 블로그 화면이 그대로 찍히므로 그 PC에만 두고 저장소·PR·채팅에 올리지 않는다.

## 지우는 법

1. 네이버 글쓰기 창의 임시저장 목록에서 이 도구가 만든 글(제목이 `[붙여넣기 시험]`으로 시작)을 지운다.
2. 전용 프로필의 네이버 로그인을 끝내려면 도구가 연 창에서 로그아웃하거나, 아래 폴더를 지운다.
3. `%LOCALAPPDATA%\myworld-yuunnmy-desktop` 폴더(전용 프로필과 보고서)와 복사한 앱 폴더를 지운다. 사진은 실행 중에 임시 폴더에 만들고 끝나면 지운다.
