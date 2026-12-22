# 오토 포스팅 (myworld-yuunnmy-autopost)

블로그 주인 Windows PC에서 도는 Python 앱이다. yuunnmy에서 확정한 리뷰를 고르면 원본 사진을 받아 네이버 블로그 글쓰기 창에 제목·글·사진·소제목·인용구·구분선·장소를 초안 순서대로 넣고 **임시저장**한 뒤, 결과를 MyWorld에 알린다(`save-results`). **발행은 어떤 경우에도 누르지 않는다.**

- 서버 쪽 규칙(데스크톱 앱용 API, 블록 포맷, 협찬 문구)은 [`docs/reference/services/yuunnmy.md`](../../docs/reference/services/yuunnmy.md) "데스크톱 앱 오토 포스팅"과 "데스크톱 앱용 API"에 있다.
- 기술: Python 3.12, Playwright for Python(설치된 Chrome을 보통 프로세스로 띄우고 127.0.0.1 CDP로 붙음, 브라우저를 내려받지 않음), 화면 tkinter, 빌드 PyInstaller `--onedir`.
- 버전은 `autopost/version.py` 한 곳이다. `save-results`의 `appVersion`과 zip 이름이 이 값을 쓴다.

## 빌드 (Windows)

Python 3.12(`py -3.12`)와 Chrome이 있는 PC에서 한다.

```powershell
cd apps\myworld-yuunnmy-autopost
powershell -ExecutionPolicy Bypass -File build.ps1
```

`build.ps1`은 `.venv`를 만들고 `requirements-dev.txt`(버전 고정)를 설치한 뒤 pytest를 돌리고, 통과하면 PyInstaller로 `dist\AutoPosting\AutoPosting.exe`가 든 폴더를 만들어 `dist\autopost-<버전>-win64.zip`으로 묶고 zip의 크기와 sha256을 출력한다. 테스트가 실패하면 exe를 만들지 않는다. zip은 `make_zip.py`(Python `zipfile`)가 만들어 안의 경로를 `/`로 나눈다. PowerShell 5.1 `Compress-Archive`는 `\`로 나눠서 `unzip`·`tar` 같은 도구가 경고를 내거나 폴더를 못 만든다.

- 테스트는 127.0.0.1에 띄운 가짜 MyWorld와 가짜 에디터(`tests/fake-editor.html`)만 쓴다. 실제 네이버·운영 MyWorld에 접속하지 않는다.
- 설치된 Chrome이 없으면 브라우저 테스트(`tests/test_browser.py`)는 건너뛰고 나머지는 돈다.
- 저장소 루트의 `npm run verify`·CI에는 아직 들어 있지 않다(머지 뒤 ops 작업).
- 블로그 주인에게 주는 방법은 yuunnmy 화면의 내려받기(T-40ad·T-40ae)다. zip과 sha256을 그쪽에 올리는 일은 ops가 한다.

## 블로그 주인 PC에 설치

1. zip을 아무 폴더에나 푼다. 블로그 주인 PC에는 **Chrome만** 있으면 된다(Python 필요 없음).
2. `AutoPosting\AutoPosting.exe`를 더블클릭한다.
3. 서명하지 않은 exe라 처음에 Windows SmartScreen이 "Windows의 PC 보호" 창을 띄우면 **추가 정보 → 실행**을 누른다.

## 처음 실행

앱이 전용 Chrome 프로필(`%LOCALAPPDATA%\myworld-autopost\profile`)로 Chrome을 연다. 평소 쓰는 Chrome 프로필과 따로라서 평소 Chrome의 로그인·쿠키는 건드리지 않는다. 평소 프로필 폴더(나 그 안·위 폴더)를 쓰게 하면 브라우저를 열기 전에 멈춘다.

Chrome은 사람이 여는 것과 같은 인자에 디버깅 포트(`--remote-debugging-port=0`, 127.0.0.1에서만)만 더해 띄우고, 앱은 그 포트로 붙는다. 0.1.1까지는 Playwright가 직접 띄워 `--no-sandbox` 같은 자동화 인자가 붙었고, 그 창에서 로그인하자 네이버가 "아이디 보호"를 걸었다. 앱이 끝나면 Chrome을 창 닫기처럼 정상 종료해(CDP `Browser.close`) 포트도 닫힌다. 다음에 켤 때 "Chrome이 제대로 종료되지 않았습니다" 풍선이 뜨지 않고 로그인 쿠키도 디스크에 남는다. 15초 안에 안 닫혀 강제로 끝냈거나 지난번에 강제로 끝난 프로필이면, 풍선이 다시 뜨지 않게 프로필의 종료 표시(`exit_type`)만 정상으로 고친다(0.1.12). 앱이 띄운 Chrome은 Windows Job Object로 앱 프로세스에 묶여 있어서, 작업 중에 창을 닫거나 작업 관리자에서 exe를 강제로 끝내도 함께 닫힌다(0.1.3). 사람이 따로 켠 Chrome과 전용 프로필의 로그인은 그대로 남는다. 전용 프로필 Chrome이 이미 열려 있으면 앱이 붙지 못하므로 그 창을 닫고 다시 연다.

1. **MyWorld 로그인**: 열린 Chrome의 yuunnmy 탭에서 평소처럼 로그인한다. 앱이 로그인을 알아채면 "MyWorld: 로그인됨"으로 바뀌고 확정한 리뷰 목록이 보인다. 앱은 그 탭의 로그인 상태로 API를 부르고, 토큰은 메모리에만 둔다.
2. **네이버 로그인**: "임시저장 시작"이나 "시험 글 넣기"를 처음 누르면 앱이 자기 Chrome을 닫고, 디버깅 포트가 없는 보통 Chrome 창을 네이버 로그인 화면으로 연다(디버깅 포트가 열려 있으면 Chrome이 `navigator.webdriver`를 켜서 네이버가 자동 로그인으로 볼 수 있다). 그 창에서 **로그인 상태 유지**를 켜고 직접 로그인한 뒤 **그 Chrome 창을 모두 닫는다**. 창이 닫히면 앱이 Chrome을 다시 띄워 이어 간다. 앱은 그 창에서 아무것도 하지 않고, 아이디·비밀번호를 받지도 저장하지도 않는다. 다음부터는 전용 프로필에 로그인이 남는다. 아이디 보호 화면이 뜨면 로그인을 되풀이하지 말고 휴대폰 네이버 앱 등에서 먼저 푼다.
3. 글쓰기 창은 블로그 아이디 없이 여는 주소로 먼저 연다. 그 주소로 열리지 않으면 블로그 아이디를 묻는다. 적은 아이디는 그 실행에서만 쓰고 저장·기록하지 않는다.

처음에는 **시험 글 넣기**로 지어낸 글(낱장 단색 사진 3장, 콜라주 2장·슬라이드 14장(10+4장으로 나눠 넣음), 장소 하나(공공장소 서울역), 스티커 하나, 끝 태그 문단, 대표사진은 슬라이드 둘째 묶음 안 사진)을 넣어 본다. MyWorld에는 아무것도 알리지 않는다. 보고서를 보고 넣기가 잘 되는지 확인한 뒤 실제 리뷰로 넘어간다. 네이버 임시저장 목록에서 `[오토 포스팅 시험]`으로 시작하는 글은 지운다.

## 쓰는 법

1. 목록에서 리뷰를 하나 또는 여럿 고른다(Ctrl·Shift 클릭). 다시 저장하려면 "임시저장한 리뷰도 보기"를 켠다.
2. **임시저장 시작**. 리뷰마다 원본 사진을 받아 크기·sha256을 확인하고, 글쓰기 창을 새로 열어 넣고 임시저장한 뒤 MyWorld에 알리고, 받은 사진(임시 폴더 `%TEMP%\autopost-*`)을 지운다. 작업 중에 창을 닫아도 지우고, 강제 종료로 남은 폴더는 다음에 앱을 켤 때 지운다(지금 도는 다른 오토 포스팅의 폴더와 이름 규칙이 다른 파일은 남김, 0.1.4).
3. 동작하는 동안 마우스·키보드를 건드리지 않는다. 글을 붙여 넣으려고 **Windows 클립보드를 덮어쓰고**, 리뷰 하나가 끝나면(실패해도) 처음 클립보드 내용으로 되돌린다(0.1.5).
4. 끝나면 "결과" 목록에 리뷰마다 결과와 이유가 보인다. 네이버 글쓰기의 임시저장 글을 열어 마무리하고 발행은 사람이 직접 한다.

- 사진을 받지 못했거나(REVIEW010), 확정 전 리뷰이거나(REVIEW028), 확정 버전이 바뀌었거나(REVIEW029), 네트워크 오류면 그 리뷰만 실패로 알리고 다음 리뷰로 간다.
- 장소는 에디터의 "장소" 버튼으로 **이름만 → 괄호 뺀 이름 → 이름 + 주소** 순서로 검색해, 결과 가운데 **이름(공백·괄호 무시)과 주소 앞부분(번호까지)이 모두 맞는 곳**을 넣는다(0.1.6). 끝까지 없으면 건너뛰고 보고서에 단계마다 결과 수와 첫 결과 이름, 이름이 같거나 비슷한 가장 가까운 후보와 어긋난 점을 적는다. Enter 뒤 새 목록이 검색어와 무관하면(앞 검색·추천 목록) 결과로 읽지 않고 더 기다리거나 한 번 더 검색한다(0.1.12).
- 글을 넣기 전에 캐럿에 남은 굵게·기울임·밑줄·취소선·글자색·배경색을 끈다(0.1.7). 네이버는 굵게나 글자색으로 끝난 글을 붙여 넣은 뒤 그 서식을 캐럿에 남겨 다음 글을 모두 그 서식으로 넣는다. 넣은 뒤에는 원본보다 굵은(또는 다른 서식이 걸린) 글자가 있는지 세어, 있으면 임시저장은 하되 그 리뷰를 "임시저장했지만 서식이 원본보다 넘친 블록 n개(…번 굵게 +n자)"로 실패로 알린다. 그 글은 네이버 임시저장 글에서 서식을 고쳐 쓴다. 0.1.8부터 인용구·소제목·장소 앞에서도 같은 서식 끄기(공통 함수)를 하고, 서식 넘침 검사도 인용구·소제목에 한다(소제목은 에디터 기본 굵기를 허용해 오탐이 없다).
- 스티커·링크·동영상 등 앱이 넣지 않는 블록은 건너뛰고 보고서에 적는다. 협찬 문구는 서버가 초안 첫 블록에 이미 넣었으므로 앱이 더하지 않는다.
- 협찬 코드(0.1.5): 초안 맨 위 `sponsorBanner` 블록에 `code`(서버가 거른 협찬 코드 HTML)가 있으면 클립보드 HTML로 첫 문단에 붙여 넣는다. 네이버는 링크 감싼 이미지를 사진 컴포넌트로 만들고 이미지 주소(쿼리까지)와 링크를 그대로 둔다. 붙인 뒤 맨 위에 이미지·링크가 원래 주소로 들어갔는지 보고, 아니면 그 리뷰를 "협찬 코드가 들어가지 않았어요(N번 블록 …, 어긋난 검사 이름)"로 멈춘다. 주소는 비교 전에 정규화하므로(0.1.10) 경로 없는 `https://host`에 네이버가 끝 `/`를 붙여도 들어간 것으로 본다(나머지 블록을 넣지 않고 임시저장하지 않음). 코드 없는 협찬 배너 블록은 지금처럼 건너뛰고 블로그 주인이 직접 올린다.
- 대표사진(0.1.13): 초안에 대표사진(`draft.coverFile`)이 있으면 블록을 모두 넣은 뒤 임시저장 전에 그 사진의 "대표" 버튼을 누르고 켜졌는지 본다. 낱장·콜라주·슬라이드 안 사진 모두 되고, 슬라이드에서 안 보이는 사진은 다음 버튼으로 넘겨 누른다. 못 하면 임시저장은 하고 MyWorld에는 `SAVED`로 알리되, 결과 줄이 노란 "임시저장함(확인 필요)"이 되고 "대표사진을 지정하지 못했어요. 네이버에서 직접 골라 주세요"가 보인다. 대표사진이 없는 초안(옛 서버 포함)은 누르지 않고 네이버가 정한 첫 사진 그대로 둔다.
- 해시태그(0.1.13): 초안 끝 `#태그 #태그` 문단은 다른 글처럼 붙여 넣고, 네이버가 본문에서 읽은 태그(`getTags`)에 모두 들었는지 본다. 빠졌으면 그 문단만 키 입력으로 다시 친다. 그래도 빠지면 대표사진처럼 "확인 필요"로 알린다. 네이버는 본문 해시태그를 글 태그로 쓰므로 발행 창은 열지 않는다.
- 시작할 때 새 버전이 있으면 화면 위에 알린다(자동 업데이트는 없다).
- 창은 작업 표시줄을 뺀 화면 영역 안에 열린다(1366x768·배율 125% 노트북 포함). 창 폭을 600px까지 줄여도 글은 줄을 바꾸고 버튼은 다음 줄로 내려가며, 표 칸은 창 폭에 맞춰 줄어든다. 표가 길면 오른쪽 스크롤 막대로 본다.

## 발행 안전장치

앱의 모든 클릭과 키 입력은 누르기 전에 대상(과 그것을 감싼 버튼·링크)의 글자·속성을 본다. "발행"이나 "publish"가 있으면 그 자리에서 멈추고 그 리뷰를 실패("안전장치로 멈춤")로 알리며 남은 리뷰는 하지 않는다. 선택자를 잘못 고쳐 임시저장 버튼 자리에 발행 버튼을 적어도 누르지 않는다.

## 선택자 고치기

기본 주소·선택자·넣기 방법 순서는 앱에 든 `autopost/naver-editor.json`이다. 네이버 화면이 바뀌어 버튼을 못 찾으면, 다시 빌드하지 않고 `%LOCALAPPDATA%\myworld-autopost\naver-editor.json`에 바꿀 칸만 적는다. 앱이 시작할 때 읽는다.

```json
{
  "imageButton": "button[class*=image-toolbar-button]",
  "placeResult": "li[class*=search_result]",
  "saveButton": "button[class*=save_btn]",
  "settleMs": 1500
}
```

1. 앱이 연 Chrome 창에서 글쓰기 창을 열고 F12(개발자 도구)로 그 버튼을 찍어 class를 본다. 에디터는 iframe(`mainFrame`) 안에 있다.
2. 바꿀 칸만 담아 위 파일로 저장하고 앱을 다시 연 뒤 **시험 글 넣기**로 확인한다.

- 덮어쓰기는 맨 위 칸 단위다. `componentTypes`·`insertMethods`처럼 안에 칸이 있는 값은 안의 칸을 모두 적는다. 모르는 칸 이름이나 쓸 수 없는 넣기 방법을 적으면 앱이 시작할 때 알려 주고 멈춘다.
- 칸: `loginUrl`, `loginCookie`, `writeUrl`, `writeUrlWithBlogId`, `popupCloseButtons`, `title`, `component`, `paragraph`, `componentTypes`, `placeholder`(빈 문단 안내 글), `caret`(에디터가 그리는 캐럿), `selectedComponent`, `uploadingIndicator`, `endArea`(본문 끝 빈 영역), `layerSelector`(진단 모드가 보는 팝업), `imageButton`, `fileInput`, `imageLayoutPopup`(사진 여러 장을 고르면 뜨는 "사진 첨부 방식" 창), `imageLayoutOption`(그 창의 선택지, `{layout}`은 collage·slide), `imageLayoutClose`(그 창 닫기), `imageLayoutDisabled`(꺼진 선택지, 0.1.12), `imageGroupMax`(한 묶음 최대 장수, 기본 10, 0.1.12), `imageGroupNext`(슬라이드 다음 사진 버튼, 0.1.13), `coverButton`(사진의 "대표" 버튼, 0.1.13), `coverActive`(켜진 대표 버튼 표시, 0.1.13), `dividerButton`, `quoteButton`, `alignButton`·`alignOption`(`{align}`은 left·center·right·justify), `textFormatButton`·`textFormatOption`(`{format}`은 text·sectionTitle), `inlineFormatButtons`(굵게·기울임·밑줄·취소선 버튼, 안의 칸 `bold`·`italic`·`underline`·`strike`), `colorPickers`(글자색·배경색 버튼, 안의 칸 `color`·`background`), `colorIndicator`(색 버튼 안 지금 색 막대), `colorNone`(색 메뉴의 "색상 없음"), `toolbarActive`(켜진 버튼·골라진 색 표시), `placeButton`, `placeSearchInput`, `placeSearchButton`, `placeResult`, `placeResultName`, `placeResultAddress`, `placeNoResult`(검색 결과 없음 표시), `placeAddButton`, `placeConfirmButton`, `placeCancelButton`, `saveButton`, `saveCount`(저장 버튼 옆 임시저장 글 수), `saveConfirmPattern`, `insertMethods`, 기다리는 시간 `actionTimeoutMs`, `editorTimeoutMs`, `loginTimeoutMs`, `imageTimeoutMs`, `placeTimeoutMs`, `saveTimeoutMs`, `settleMs`.
- 넣기 방법(`insertMethods`): 블록 종류마다 앞에서부터 쓰고, 먼저 쓴 방법이 아무것도 못 넣으면 다음 방법을 쓴다. `CLIPBOARD_PASTE`(클립보드 HTML + Ctrl+V), `PASTE_EVENT`(paste 이벤트), `KEYBOARD`(키 입력, 글만), `TOOLBAR`(에디터 인용구·구분선 버튼, 소제목은 문단 서식 "소제목"으로 바꾸고 입력), `FILE_CHOOSER`(사진 버튼 + 파일 선택), `FILE_INPUT`(파일 입력에 바로), `IMAGE_PASTE_EVENT`(사진 paste 이벤트), `PLACE_SEARCH`(장소 버튼 + 검색).
- 묶음 사진(0.1.11): `imageGroup`은 콜라주, `imageStrip`은 슬라이드로 넣는다. 사진을 한 번에 고르고 "사진 첨부 방식"에서 고른 뒤, `componentTypes`의 `collage`(`se-l-collage`)·`slide`(`se-l-slide`) 컴포넌트가 생겼고 사진 수가 맞는지 본다. 못 만들면 낱장으로 바꿔 넣지 않고 그 리뷰를 멈춘다(임시저장 안 함, "콜라주를 만들지 못했어요"·"슬라이드를 만들지 못했어요"). 그 이유로 멈추면 `imageLayout*`·`componentTypes` 칸을 고친다. 2026-12-21 실제 글쓰기 창에서 확인했다.
- 10장 넘는 묶음(0.1.12): 네이버는 11장 이상 고르면 콜라주·슬라이드를 꺼 둔다. 앱은 10장(`imageGroupMax`) 이하 묶음으로 순서대로 나눠 넣는다. 서버 배치 계획과 같은 규칙으로 나뉜 묶음마다 1장 낱장, 2~3장 콜라주, 4장 이상 슬라이드다(14장 → 슬라이드 10 + 4). 선택지가 꺼져 있으면(`imageLayoutDisabled`) 기다리지 않고 바로 멈춘다.
- 기본값은 2026-12-20 실제 글쓰기 창에서 확인했다(제목·사진·인용구·구분선·장소 창·저장 버튼, 정렬·문단 서식 메뉴, 캐럿 SVG). 장소 창 결과의 이름·주소·결과 없음·검색 버튼, 굵게 등 서식 버튼·색 메뉴는 2026-12-21에 확인했다. 대표 버튼·켜짐 표시·슬라이드 다음 버튼과 해시태그(`getTags`)는 2026-12-23에 확인했다. 대표사진을 지정하지 못했다는 알림이 늘 뜨면 `cover*`·`imageGroupNext` 칸을 고친다. 시험 글의 장소는 서울역이라 실제로 들어가야 한다. 장소가 "장소를 넣지 못해 건너뜀"이거나 모든 단계가 "결과 0개"이면 `place*` 칸을 고친다.
- 이 파일에 블로그 아이디나 글 내용을 넣지 않는다.

## 보고서

`%LOCALAPPDATA%\myworld-autopost\reports\<날짜-시각>.txt`. 화면의 **보고서 열기**가 이번 보고서(없으면 폴더)를 연다.

- 리뷰마다: 리뷰 ID, 초안 버전, 사진 파일 이름, 제목 확인, 블록마다 종류·글자 수·넣기 방법별 결과(넣었는지, 글·줄바꿈·종류·서식·서식 넘침·위치 확인)·건너뛴 이유, 순서 확인, 임시저장 확인, 결과와 이유, MyWorld에 알렸는지.
- 대표사진을 고른 초안이면 `대표사진: 지정함(파일)`이나 `대표사진: 지정 못 함(파일, 이유)` 줄이 붙고, 임시저장했지만 사람이 볼 것(대표사진·해시태그)은 결과 아래 `!!! 확인 필요: …` 줄로 보인다(0.1.13). 태그 문단의 넣기 방법 줄에는 `해시태그=O/X`가 붙는다.
- 협찬 코드가 안 들어가거나 콜라주·슬라이드를 못 만들어 리뷰를 멈추면, 그 블록과 뒤 블록은 `멈춤`(이유와 함께)으로 보이고 `멈춘 블록: …` 줄이 붙는다. 결과는 `FAILED`다(0.1.12).
- 넣기 방법마다 커서 줄: `커서: 처음 text·끝 → 옮김(이미 끝 빈 문단) text·끝 → 넣은 뒤 text·끝`(컴포넌트 종류와 위치만). 옮긴 방법은 `이미 끝 빈 문단`(사진·인용구 뒤 네이버가 만든 빈 문단에 캐럿이 있어 누르지 않음), `마지막 문단`, `본문 끝 영역`, `마지막 아래 빈 자리`, `Enter 새 문단`, `못 옮김` 중 하나다.
- `--diagnose`면 넣기 방법마다 `진단 넣기 전/넣은 직후/기다린 뒤/오류 뒤:` 줄이 더 붙는다. 예: `컴포넌트 [text(23) image(img1)* text(0)] | 선택 2번 p.se-text-paragraph | 활성 iframe | 업로드 0 | 레이어 div.se-popup`. 괄호는 글자 수(사진은 사진 수), `*`는 선택 표시가 붙은 컴포넌트, `선택`은 DOM selection이 있는 컴포넌트와 노드, `활성`은 포커스가 있는 요소(네이버는 입력을 받는 iframe), `업로드`는 업로드 표시 수, `레이어`는 보이는 팝업의 클래스 이름이다.
- 장소를 건너뛰면 이유에 검색 단계마다 결과 수와 첫 결과 이름(네이버 장소 검색 결과의 장소 이름, 40자까지)을 적는다: `장소 검색에서 이름·주소가 맞는 결과가 없어 건너뜀 (이름: 결과 7개, 첫 결과 '…' / 괄호 뺀 이름: 결과 0개 / 이름+주소: 결과 1개, 첫 결과 '…')`. `--diagnose`면 넣었을 때도 단계마다 `진단 검색 단계 이름: 결과 2개, 검색 칸 값 맞음, 검색어와 관련 | 후보 1. 이름 같음, 주소 도로명 번호까지 같음; …`처럼 검색 칸 값이 검색어와 같은지, 다시 검색했는지, 후보의 이름·주소 형태(원문 없이)를 남긴다(0.1.12).
- 남기지 않는 것: 블로그 아이디, 토큰·쿠키, 가게 이름(위 장소 첫 결과 이름 말고)·제목·글 본문, 주소·이메일(오류 문구는 첫 줄만 남기고 가린다). 진단 줄도 태그·클래스 이름·글자 수만 남긴다.

## 화면 없이 돌리기 (확인용)

| 인자 | 뜻 |
|---|---|
| `--test-draft` | 시험 글을 넣고 임시저장하고 끝난다(MyWorld API를 부르지 않음) |
| `--review ID` | 그 리뷰를 임시저장하고 MyWorld에 알리고 끝난다(여러 번 줄 수 있음). MyWorld 로그인을 `--login-wait`초까지 기다린다 |
| `--base-url 주소` | MyWorld 화면 주소(기본 운영 `https://yuunnmy.zemnnni.com`). 테스트는 가짜 서버만 쓴다 |
| `--api-url 주소` | MyWorld API 주소(기본: 운영이면 운영 게이트웨이, 아니면 `--base-url`) |
| `--editor-config 파일` | 선택자 덮어쓰기 파일(기본 `%LOCALAPPDATA%\myworld-autopost\naver-editor.json`) |
| `--profile-dir 폴더` | 전용 Chrome 프로필 폴더. 기본 Chrome 프로필 폴더면 종료 코드 64 |
| `--reports-dir 폴더` | 보고서 폴더 |
| `--channel 이름` | 설치된 브라우저(`chrome` 기본, `msedge`) |
| `--diagnose` | 블록을 넣을 때마다 에디터 상태(컴포넌트 종류·선택·글자 수 등)를 보고서에 남긴다 |
| `--monitor 이름` | 창을 띄울 모니터(`\\.\DISPLAY1`, `1` 등). 기본은 환경 변수 `MYWORLD_AUTOPOST_MONITOR`, 없으면 주 모니터 |
| `--headless` | 창 없이(로그인이 남은 프로필에서만) |

종료 코드: 0 모두 임시저장, 1 실패가 있음, 2 발행 안전장치로 멈춤, 64 잘못된 인자·선택자 파일 또는 기본 Chrome 프로필. 창 앱으로 빌드했으므로 PowerShell에서는 `Start-Process -Wait -PassThru`로 종료 코드를 본다.

## 지우는 법

1. 네이버 임시저장 목록에서 필요 없는 글을 지운다.
2. 앱 폴더와 `%LOCALAPPDATA%\myworld-autopost`(전용 프로필·보고서·선택자 파일)를 지운다. 전용 프로필을 지우면 그 안의 MyWorld·네이버 로그인도 사라진다.
