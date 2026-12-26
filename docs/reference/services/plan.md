# plan

어느 봇이든 plan을 건드리는 일을 시작하기 전에 읽는다. 새로 알게 된 사실은 이 문서에 PR로 더한다.

## 범위

- 서비스: `myworld-plan/` (Go). 일정, 반복 일정, 댓글, 날짜별 사진, 기프티콘 보관함, "내일 일정" 알림과 푸시. 할 일·마감 임박 알림·일정 진행 상태는 없다(아래 주인 결정 2026-12-25).
- 화면: `apps/myworld-plan-ui-web/`
- 테이블: `pl_`

## 지켜야 할 것

- 반복 일정 계산을 고치면 단위 테스트를 함께 둔다.
- `go-common`을 바꿔야 하면 별도 spec으로 myworld-ops에게 넘긴다.
- 모달은 role=dialog·aria-modal·제목 이름(`PlanModal`), 열려 있는 동안 뒤 화면 inert·aria-hidden. 메뉴에서 연 모달은 닫으면 메뉴 버튼으로 포커스가 돌아간다.
- 모달(`PlanModal`, 그날 창, 사진 창)의 Tab 가두기·Escape·바탕 누름·inert·연 자리로 돌아가기는 `@myworld/ui-common`의 modalFocus 도우미(`trapTabIndex`, `inertSiblings`, `returnFocusTarget`, `handleModalEscape`, `createBackdropPress`)를 쓴다. Escape·바탕 누름은 맨 위 창만 닫는다. 바탕 누르기는 누름과 뗌이 둘 다 바탕에서 일어났을 때만 닫고, 바탕→카드·카드→바탕 끌기와 처리 중 누름은 닫지 않는다. 처리 중(새 일정·수정 저장, 캘린더 추가, Pink 기록·공유, 사진 올리기·대표·삭제)에는 `PlanModal`의 `busy`와 ui-common `closeUnlessBusy`(`src/modalLayer.js`)로 바탕 누름·Escape·✕·취소 버튼 모두 닫지 않는다.
- 데스크톱 달력의 일정 막대·시간 일정 줄은 키보드로 열 수 있는 버튼(`role=button`, Enter·Space)이다. 막대로 연 수정 창을 Escape·✕·저장·삭제로 닫으면 포커스가 연 막대로 돌아오고, 저장·삭제로 막대가 다시 그려졌으면 같은 일정의 새 막대, 없으면 그 날짜 칸으로 간다(`eventFocus.js`).
- 캘린더 옵션(⚙) 패널은 톱니 버튼 오른쪽 끝에 맞추되, 열 때 보이는 화면(visualViewport) 좌우 12px 안에 들어오게 위치·폭을 잡는다(`dropdownPlacement.js`). 320px에서도 화면 밖으로 넘치지 않는다.
- 캘린더 옵션의 "내일 일정 알림 시각"은 늘 보인다. 설정 저장(`PUT /settings`)은 전체를 덮어쓰므로 바꾸지 않은 값도 지금 값 그대로 보낸다(`planSettings.js`).
- 캘린더 옵션 패널을 Escape나 톱니 버튼으로 닫으면 포커스가 톱니 버튼으로 돌아간다. 톱니는 어느 폭에서나 이동 줄에 있어 더보기로 돌아갈 일이 없다. 패널에서 연 모달은 공통 Dialog의 `data-menu-root` 규칙을 따른다.
- 푸시는 브라우저 구독과 서버 등록이 둘 다 있을 때만 켜짐으로 보인다(`pushSubscription.js`). 서버 등록이 실패하면 브라우저 구독을 풀고 꺼짐으로 둔다. 알림 창을 열 때 브라우저 구독이 `GET /push/subscriptions`에 없으면 꺼짐이고, 목록을 읽지 못하면 브라우저 값만 본다.
- 일정 고치기 창의 캘린더는 읽기 전용 글자다. 일정을 다른 캘린더로 옮기는 API가 없다.
- 읽어야 하는 작은 글자는 `--color-text-2`, 고른 탭은 `--mw-color-primary-text`를 쓴다. `--color-text-3`은 라이트에서 4.5:1에 못 미쳐 장식과 아이콘에만 쓴다. 고른 탭에는 `aria-current="true"`를 붙인다.
- 모든 plan 모달은 머리 줄 오른쪽에 ✕ 닫기(`aria-label="닫기"`, 누름 영역 44px)를 둔다. 동작은 취소와 같다.

## 주인 결정

- 2026-12-25 주인 결정: 칸반과 진행 상태를 없앰. 할 일과 마감일 알림도 없애고 데이터도 지운다. 화면(T-77a)에는 일정 캘린더와 Pink 캘린더 탭만 있고, 할 일·상태·마감일 알림 설정이 없다. T-77b(서버) 전까지 `pl_events.status` 칸은 남아 있고 화면이 쓰지 않는다.
- 2026-12-15 일자별 사진·캘린더 대표 사진: 날짜당 사진 개수 제한 없음. 그 캘린더의 멤버면 누구나 그 캘린더의 날짜 사진을 보고 등록·수정·삭제할 수 있다. 대신 변경 이력을 남긴다.
- 2026-12-15 사진 화면: 월 칸은 칸 배경 사진 + 날짜 쪽 반투명 그라데이션.
- 2026-12-25 할 일·마감 임박 알림·일정 진행 상태: 기능을 없애고 데이터도 지운다(T-77a 화면, T-77b 서버). 서버는 마이그레이션 `00006_drop_todos_and_event_status.sql`로 지운다.

## 할 일·진행 상태를 없앤 뒤 (2026-12-25, T-77b)

- 테이블: `pl_event_todos`, `pl_todo_notification_logs` 테이블과 `pl_events.status`, `pl_user_settings.due_date_notification_yn` 칸이 없다. 알림함(`pl_notifications`)에 남아 있던 제목 "마감 임박" 줄도 마이그레이션이 지웠다. 다른 테이블과 칸은 그대로다.
- 되돌리기: 00006의 down은 테이블·칸·인덱스·제약의 모양만 되살린다. 지운 데이터(할 일, 발송 기록, 일정 상태, 마감 알림 설정, "마감 임박" 알림)는 되살리지 못한다. 데이터가 필요하면 운영 반영 전에 떠 둔 plan DB 덤프에서 복구한다. 그래서 ops는 반영 전에 덤프를 뜨고, 반영 뒤 일정 수·댓글 수·사진 수가 같은지 본다.
- API: `/api/v1/plan/events/{id}/todos` 아래 길(목록·추가·수정·삭제)이 없다(404 `COMMON404`). 일정 응답(`GET /events`, `GET·PUT /events/{id}`, `POST /events`)에 `status`가 없고, 설정 응답(`GET·PUT /settings`)에 `dueDateNotificationYn`이 없다.
- 옛 화면 호환: 요청 본문의 모르는 칸은 거절하지 않고 버린다(`web.Decode`). 옛 화면이 `PUT /events/{id}`에 `status`를, `PUT /settings`에 `dueDateNotificationYn`을 어떤 값으로 보내도 400이 아니라 무시하고 나머지를 반영한다.
- 오류 코드: `PLAN014`(일정 상태 값)와 `PLAN024`(할 일 없음)는 더 쓰지 않는다. 번호는 다시 쓰지 않는다.
- 반복 일정: 회차를 실제 행(`pl_events`)으로 만드는 때는 그 회차를 고치거나 댓글을 달 때뿐이다. 지우면 제외 날짜만 남는다.
- 알림: 스케줄러(10분마다)는 "내일 일정" 하나만 보낸다. 내일(한국 날짜) 시작하는 저장된 일정을 담당자에게, 담당자가 없으면 캘린더 멤버 모두에게, 각자의 알림 시각(기본 09:00)부터 10분 안에 하루 한 번 보낸다(`pl_event_notification_logs`). 새 일정·반복 규칙 등록 알림("새 일정 등록")도 그대로다.
- 푸시 로그: 구독의 endpoint 주소를 적지 않는다. 구독 행 id(`subscriptionId`)와 푸시 서비스 호스트(`pushHost`)만 적고, 발송 오류는 종류(`kind`)나 상태 코드로만 적는다.
- 푸시 구독 값: `POST /push/subscribe`는 `endpoint`가 허용된 푸시 서비스의 https 주소(포트 없음 또는 443, 1000자 이하)이고 `p256dh`(P-256 점 65바이트)와 `auth`(16바이트)가 맞을 때만 받는다. 아니면 400 `COMMON400`.
- 푸시 허용 목록: `fcm.googleapis.com`(Chrome 정식판)과 `jmt17.google.com`(Chrome Beta·Dev·Canary. 두 호스트의 출처는 Chromium 소스 `components/push_messaging/push_messaging_constants.cc`), `*.push.services.mozilla.com`, `*.notify.windows.com`, `*.push.apple.com`. 새 브라우저는 그 회사 공식 문서에서 호스트를 확인해 `internal/webpush/subscription.go`의 `pushHosts`에 한 줄 더하고 테스트를 더한다.
- 푸시 구독 수: 사용자당 20개. 넘으면 등록·갱신한 지 가장 오래된 것부터 지운다.
- 가짜 푸시 서버로 시험할 때만 `WEB_PUSH_EXTRA_ORIGINS`(쉼표로 나눈 `scheme://host:port`)를 켠다. 기본은 비어 있고 `k8s/`에 넣지 않는다. 켜져 있으면 시작할 때 경고 로그가 남는다.
- 지우기: 일정·반복 규칙·캘린더 지우기와 탈퇴 정리는 일정의 댓글·담당자까지만 지운다(할 일 테이블이 없다).

## 월간·주간 보기 (T-77e)

- 일정 캘린더는 월간과 주간으로 바꿔 본다. 고른 보기는 주소 `?view=month|week`와 이 브라우저(`localStorage`의 `planCalendarView`)에 남고, 주소가 먼저다(`calendarView.js`). 딥링크(`eventId`, `joinCode`)를 쓴 뒤 주소를 지울 때도 `view`는 남긴다.
- 기준 날짜(`cursor`) 하나를 월간은 그 달, 주간은 그 주로 읽는다. 일정·공휴일은 달 단위로 받고(`loadRange`: 앞달 20일 ~ 다음다음 달 5일), 같은 달 안에서 주를 넘길 때는 다시 받지 않는다.
- 주간의 날짜·시간 계산은 `weekLayout.js`, 화면은 `WeekView.jsx`다. 막대인지는 월간과 같은 `isBarEvent`(`eventTime.js`)로 가르므로, 자정을 넘는 시간 일정은 시간표가 아니라 종일 줄에 여러 칸 막대로 보인다.
- 시간표는 1분이 1px이다. 24분보다 짧은 일정은 24px로 그리고, 겹침도 그린 높이로 따진다. 빈 칸을 누르면 가장 가까운 15분부터 한 시간이고, 밤 11시 넘어서는 끝을 23:59로 자른다(자정을 넘으면 막대가 되어 누른 자리에 보이지 않는다).
- 날짜 머리는 버튼이고 월간의 칸 누르기처럼 그날 9시 새 일정을 연다. 키보드로 그날 일정을 만드는 길이자, 일정을 지운 뒤 포커스가 돌아가는 자리다.
- 휴대폰 폭의 주간은 7일 목록이고 날짜 제목을 누르면 그날 창이 열린다. 보기 고르기는 이동 줄에 자리가 없어 탭 줄 오른쪽에 둔다.
- 주간에는 날짜 사진과 Pink 기간을 보이지 않는다.

## 앨범 (T-77f)

- 탭 "앨범"은 캘린더 하나의 사진 전부를 월별 격자로 보인다. 화면은 `AlbumView.jsx`(격자·고르기)와 `PhotoViewer.jsx`(크게 보기), 읽기·지우기는 `useAlbum.js`, 판단은 `album.js`다. 앨범 안에는 올리기가 없다.
- 처음 보일 캘린더는 달력에서 마지막으로 쓴 캘린더다. 일정을 열거나 저장할 때, 그날 사진을 바꿀 때, "이것만"이나 앨범에서 고를 때 이 브라우저(`localStorage`의 `planLastCalendar`)에 남긴다. 없으면 달력에 보이는 첫 캘린더다.
- 탭을 열 때마다 새로 읽는다. 그날 사진 창에서 올리거나 지운 것이 그래서 앨범에 보인다. 앨범에서 지우면 월 칸 대표를 다시 받는다.
- 썸네일은 화면 위아래 600px 안에 들어올 때 받고, 1초 넘게 멀리 있으면 놓는다. 바로 놓으면 창 크기가 바뀔 때 보이는 그림까지 한꺼번에 깜빡인다. 다시 가까워지면 브라우저 캐시가 답한다.
- 달로 바로 가는 API는 없다. 달 단추를 누르면 그 달이 나올 때까지 120장씩 이어 받는다.
- 월 제목의 장수는 `photo-months` 값이라 다 받기 전에도 전체 장수다.
- 올린 사람이 캘린더 멤버 목록에 없으면 "나간 멤버"로 보인다. id의 일부도 보이지 않는다. 멤버 목록을 받지 못했으면 이름을 뺀다.
- 한 번에 100장까지 고른다(서버 한도). 지우기가 `PLAN045`로 끝나면 목록을 처음부터 다시 읽어 없어진 사진을 고른 것에서 뺀다. 모두 없어졌으면 "이미 지워진 사진이에요."로 끝내고, 남았으면 몇 장인지 보이고 사람이 다시 누르게 한다.
- 크게 보기와 지우기 확인 창은 `document.body`에 그려 앱 전체를 뒤 화면으로 막는다. 앞뒤 한 장은 숨겨서 미리 그린다. 한 손가락 밀기는 `touchmove`의 기본 동작을 막는다. 막지 않으면 Chromium이 밀기 다음의 첫 탭을 삼킨다.
- "이 날로 가기"는 달력에서 숨긴 캘린더면 다시 보이게 한 뒤 그 날짜의 사진 창을 연다. 창을 닫으면 그 날짜 칸으로 포커스가 간다.

## 사진 화면 정책

주인 결정(월 칸은 칸 배경 사진 + 날짜 쪽 반투명 그라데이션)을 따르는 구현 선택이다(T-5a 보기).

- 월 칸: 보이는 캘린더의 대표사진을 칸 배경으로 깔고, 날짜 숫자 쪽에 반투명 그라데이션(스크림)을 얹는다. 날짜 숫자에는 반투명 칩(`rgba(0,0,0,0.68)`)을 깔아 흰 사진 위에서도 4.5:1 이상을 지킨다. "+N개"는 반투명 표면 바탕을 깐다. 모바일은 사진 위에 일정 점, 데스크톱은 사진 위에 일정 막대·시간 일정 줄.
- 같은 날 보이는 캘린더 여럿이 대표사진을 가지면 `/calendars` 응답 순서에서 앞선 캘린더의 대표를 칸에 보인다. 시트에서는 캘린더별로 묶어 모두 보인다.
- 사진이 2장 이상일 때만 칸에 작은 장수 숫자를 단다(보이는 캘린더의 그날 사진 합).
- 생리·가임기 칸 색과 겹치면 사진이 배경을 차지한다. 기간 막대와 가임기·배란일 라벨은 그대로 사진 위에 둔다.
- 모바일 날짜 누르기: 휴대폰 폭에서는 달력 아래 칸 없이 달력이 화면을 채우고, 날짜(다른 달 칸이면 그 달로 넘긴 뒤)를 누르면 아래에서 그날 창이 올라온다. 창에는 날짜 머리, "사진" 버튼, 대표사진 줄, 공휴일, 일정 목록(누르면 수정), + 일정 추가가 있고 Escape·닫기·바탕 누르기로 닫으면 누른 날짜 칸으로 포커스가 돌아온다.
- 휴대폰 새 일정 버튼: 휴대폰 폭에서는 떠 있는 + 버튼(FAB)을 그리지 않고, 캘린더 탭 월 이동 줄 오른쪽(옵션 톱니 옆)에 44px + 버튼을 둔다. 달력 마지막 줄을 가리지 않고, 320x568에서도 페이지가 세로로 스크롤되지 않는다. 데스크톱은 달력 오른쪽 아래 FAB 그대로다. 온보딩 투어 `data-tour="new-event"`는 보이는 버튼 하나에만 붙는다.
- 시트 여는 길: 모바일은 날짜를 누르면 뜨는 그날 창의 "사진" 버튼과 대표사진 줄. 데스크톱은 칸 클릭(새 일정)은 그대로 두고, 칸 위쪽 작은 사진 버튼(24px, 사진 없는 칸은 hover·focus 때만 보임)을 누른다.
- 시트: 썸네일 격자, 대표 표시, 올린 사람(캘린더 상세 `members`로 `uploaderId` 매핑), 누르면 원본. 캘린더 멤버는 시트에서 사진을 올리고(여러 장 골라도 한 장씩 차례로, 진행 n/m과 장별 실패 표시), 사진마다 대표를 바꾸고, 지운다(확인 대화상자, 되돌리기 없음). 시트 아래 접힌 "변경 이력"에서 그날 최신 100건을 본다. 교체·원본 저장 버튼은 없다. 열면 포커스가 시트 안(닫기)으로 가고, 닫으면 연 버튼으로 돌아온다.
- 사진 요청이 실패해도 화면 오류를 띄우지 않는다. 실패한 캘린더는 건너뛰고, 이미지는 회색 빈 자리로 둔다.

## 사진 API 요약

- `GET /api/v1/plan/calendars/{id}/photo-covers?from=&to=`: 날짜별 `photoCount`, `coverPhotoId`, `coverThumbnailUrl`. `from`·`to` 둘 다 필수, 400일까지(PLAN043/044). 화면은 월 격자(42칸) 첫날~끝날로 보이는 캘린더마다 한 번씩 부른다.
- `GET /api/v1/plan/calendars/{id}/days/{date}/photos`: 그날 사진 목록(`uploaderId`, `coverYn`, `imageUrl`, `thumbnailUrl` 등).
- `GET /api/v1/plan/calendars/{id}/photos?cursor=&limit=`: 캘린더의 사진 전부를 앨범 순서(날짜 내림차순, 같은 날은 올린 시각 내림차순)로 준다. `limit`은 기본 60, 1~120. 응답은 `{photos, nextCursor}`이고 사진 줄은 `id`, `photoDate`, `uploaderId`, `createDt`, `width`, `height`, `imageVersion`, `coverYn`이다. 다음 쪽이 없으면 `nextCursor`가 `null`이다. `cursor`는 받은 `nextCursor`를 그대로 돌려보내는 불투명한 값이다. 범위 밖 `limit`이나 읽을 수 없는 `cursor`는 400 `COMMON400`이다.
- 앨범 목록에는 올린 사람 이름과 이미지 주소가 없다. 화면이 캘린더 상세 `members`에서 `uploaderId`로 이름을 찾고, 이미지는 `/api/v1/plan/calendars/{id}/photos/{photoId}/thumbnail?v={imageVersion}`(원본은 `original`)로 받는다.
- `GET /api/v1/plan/calendars/{id}/photo-months`: 사진이 있는 달과 장수(`[{month:"2026-12", count:42}]`), 최신 달부터.
- `DELETE /api/v1/plan/calendars/{id}/photos`(본문 `{photoIds}`, 1~100개, 넘거나 비면 400 `COMMON400`): 한 트랜잭션에서 지운다. 그 캘린더에 없는 사진이 하나라도 있으면 404 `PLAN045`이고 아무것도 지우지 않는다. 사진마다 삭제 이력을 남기고, 대표가 지워진 날은 남은 것 중 가장 먼저 올린 사진이 대표가 된다. 한 장 지우기와 같은 코드를 탄다.
- 앨범 정렬은 인덱스 `idx_pl_day_photos_calendar_id_photo_date`(calendar_id, photo_date, create_dt)를 거꾸로 읽는다. 내림차순 인덱스를 따로 두지 않는다.
- `imageUrl`·`thumbnailUrl`은 게이트웨이 기준 상대경로(`/api/v1/plan/calendars/.../photos/{photoId}/original?v=<버전>`)다. 화면이 `VITE_GATEWAY_URL`을 앞에 붙인다.
- 이미지도 `Authorization`이 필요해서 `<img src>`로 바로 못 쓴다. 화면은 `fetch` → blob → `URL.createObjectURL`로 보이고, 달 이동·시트 닫기·언마운트 때 `URL.revokeObjectURL`로 해제한다(ui-common `useAuthorizedImage`·`AuthorizedImage`, 자리 표시는 `placeholder="blank"`). `?v=`가 현재 버전이면 서버가 `private, max-age=31536000, immutable`로 주므로 다시 받아도 브라우저 캐시가 답한다.
- 업로드 한도: 10MB, JPEG·PNG·WebP(파일 앞 바이트로 판별), 4,000만 화소. 화소 수가 한도 안이어도 형식까지 보고 크기를 거른다(400 `PLAN054`). JPEG은 스캔 수를 제한한다(400 `PLAN049`). 사진은 한 장씩 풀고, 이어서 올릴 때의 처리는 `dayphoto.Check` 한 곳에 있다.
- 동시에 처리하는 올리기(날짜 사진 올리기·바꾸기, 기프티콘 올리기)는 서비스 전체 8개, 한 사용자 3개까지다. 자리가 없으면 본문을 읽지 않고 503 `PLAN055`와 `Retry-After: 3`으로 답한다. 본문은 2분 안에 다 보내야 하고, 넘으면 408 `COMMON408`이다. 이미지를 받는 새 API도 `dayphoto.Uploads.Serve`로 받는다.
- 올리기나 바꾸기가 실패하거나 끊기면 그 요청이 넣은 파일을 치운다(`dayphoto.StoreNew`, `undoReplace`). DB에 기록됐는지 알 수 없으면 지우지 않는다.
- 지워진 캘린더나 멤버가 아닌 캘린더의 사진은 403이다. 요청이 도는 사이에 캘린더가 지워지면 404일 수 있다.
- 모양이 잘못된 id(제어 문자, 깨진 UTF-8, 26자 초과)는 없는 id와 같은 응답을 준다. 주소의 id는 `web.ID`·`event.PathID`가 거르고, 본문의 담당자 id(`assigneeUserIds`)는 캘린더 멤버가 아닌 id와 같이 400 `PLAN012`다. 본문의 NUL 문자는 id든 아니든 아래 "요청 본문의 글자"를 따른다.

## 요청 본문의 글자

- JSON 본문의 글자 값이나 칸 이름에 NUL 문자(U+0000)가 있으면 400 `COMMON400`이다. 목록과 안쪽 값, 서버가 모르는 칸도 본다. Postgres가 NUL을 저장하지 못하기 때문이다. 응답과 로그에 그 값을 적지 않는다. 줄바꿈과 이모지는 그대로 받는다.
- 검사는 본문을 읽는 `web.Decode` 한 곳에 있다. 새 API도 본문을 `web.Decode`로 읽으면 따로 할 일이 없다. 캘린더 초대 코드와 기간 공유 코드도 여기에 든다. multipart의 글자 칸은 `dayphoto.readForm`이 같은 규칙(`web.Storable`)으로 본다.

## 캘린더에 딸린 줄을 만들 때

- 캘린더에 딸린 줄을 새로 만드는 트랜잭션은 멤버인지 본 뒤 `calendar.Hold`로 캘린더 줄을 잠그고 나서 쓴다. 이미 지워졌으면 404 `PLAN001`이다. 대부분의 테이블은 캘린더로 가는 외래 키가 없어서, 잠그지 않으면 지운 캘린더의 줄이 남을 수 있다.
- 지금 잠그는 곳: 일정·반복 규칙 만들기, 일정 고치기와 댓글 달기(`event.Resolve`, 반복 회차를 실제 행으로 만드는 때 포함), 일정 지우기(제외 날짜를 만든다), 초대 코드로 참여, 날짜 사진 쓰기, 기프티콘 쓰기. 지우는 쪽은 `calendar.Purge`가 같은 줄을 먼저 잠근다. 일정을 다른 캘린더로 옮기는 API는 없다.

## 기프티콘 보관함 (T-77h)

- 캘린더 멤버가 기프티콘 그림을 올려 함께 보고, 쓴 것은 사용 완료로 표시한다. 보기·등록·수정·사용 표시·되돌리기·삭제 모두 그 캘린더의 멤버면 누구나 한다. 멤버가 아니면 403 `PLAN002`, 그 캘린더에 없는 기프티콘은 404 `PLAN051`이다.
- 테이블 `pl_gifticons`(마이그레이션 00007). `used_by`·`used_dt`는 `used_yn = 'Y'`일 때만 있다(CHECK). down은 테이블을 지운다. 스토리지의 파일은 남는다. 다음 마이그레이션 번호는 00008이다.
- 그림 검사·크기 제한·썸네일은 날짜 사진과 같은 코드(`dayphoto.Check`)이고 오류 코드도 같다(`PLAN046`~`PLAN050`, `PLAN054`). 파일은 `plan/gifticons/<calendarId>/<id>/` 아래에 둔다. 캘린더를 지우거나 혼자 쓰던 주인이 탈퇴하면 행과 파일을 함께 지우고, 함께 쓰는 캘린더에서는 탈퇴한 사람이 올린 것도 남는다.
- 로그에는 id만 적는다. 제목, 파일 이름, 그림 내용은 적지 않는다.

API는 모두 `/api/v1/plan/calendars/{id}/gifticons` 아래다.

- `GET /?used=N|Y|all&cursor=&limit=`: `{gifticons, nextCursor}`. `used`는 기본 `N`, `limit`은 기본 60, 1~120. `N`(안 쓴 것)은 만료일이 이른 순이고 만료일이 없으면 맨 뒤다. 이미 지난 것도 빼지 않아 맨 앞에 온다. `Y`(쓴 것)는 쓴 시각 최신순, `all`은 안 쓴 것 다음에 쓴 것이다. `cursor`는 받은 `nextCursor`를 그대로 보내고, 다른 `used`에서 받은 것이면 400 `COMMON400`일 수 있다.
- 줄: `id`, `title`, `expireDate`, `uploaderName`, `createDt`, `usedYn`, `usedByName`, `usedDt`, `width`, `height`, `imageVersion`. 이름 둘은 서버가 캘린더 별명, 계정 닉네임 순으로 고른 표시 이름이다. `title`·`expireDate`·`usedByName`·`usedDt`는 `null`일 수 있다. 등록·수정·사용 표시·되돌리기도 이 줄 하나를 준다.
- `POST /`: multipart `file` 한 장과 `title`(선택, 100자, 넘으면 400 `PLAN052`), `expireDate`(선택, `2026-12-31`). 칸의 순서는 상관없다.
- `PUT /{gid}`: 본문 `{title, expireDate}`로 둘 다 바꾼다. 빠지거나 `null`이거나 빈 값이면 지운다.
- `PUT /{gid}/used`, `DELETE /{gid}/used`: 사용 완료 표시와 되돌리기. 이미 그 상태면 아무것도 바꾸지 않고 200이다. 그래서 먼저 표시한 사람과 시각이 남는다. 되돌리면 누가 언제 썼는지는 지워진다.
- `DELETE /{gid}`: 행과 파일을 지운다. 되돌리기는 없다.
- `GET /{gid}/original`, `GET /{gid}/thumbnail`: `Authorization`이 필요하고 `Cache-Control: private, no-store`다. 썸네일은 흐리지 않다. 흐림은 화면이 한다.
- 안 쓴 것은 캘린더마다 500개까지다. 넘기는 등록과, 꽉 찼을 때의 되돌리기는 409 `PLAN053`이다.
