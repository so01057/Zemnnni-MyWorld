# plan

어느 봇이든 plan을 건드리는 일을 시작하기 전에 읽는다. 새로 알게 된 사실은 이 문서에 PR로 더한다.

## 범위

- 서비스: `myworld-plan/` (Go). 일정, 반복 일정, 푸시.
- 화면: `apps/myworld-plan-ui-web/`
- 테이블: `pl_`

## 지켜야 할 것

- 반복 일정 계산을 고치면 단위 테스트를 함께 둔다.
- `go-common`을 바꿔야 하면 별도 spec으로 myworld-ops에게 넘긴다.

## 주인 결정

- 2026-12-15 일자별 사진·캘린더 대표 사진: 날짜당 사진 개수 제한 없음. 그 캘린더의 멤버면 누구나 그 캘린더의 날짜 사진을 보고 등록·수정·삭제할 수 있다. 대신 변경 이력을 남긴다.
- 2026-12-15 사진 화면 정책(T-5a 보기):
  - 월 칸: 보이는 캘린더의 대표사진을 칸 배경으로 깔고, 날짜 숫자 쪽에 반투명 그라데이션(스크림)을 얹어 대비를 확보한다. 모바일은 사진 위에 일정 점, 데스크톱은 사진 위에 일정 막대·시간 일정 줄.
  - 같은 날 보이는 캘린더 여럿이 대표사진을 가지면 `/calendars` 응답 순서에서 앞선 캘린더의 대표를 칸에 보인다. 시트에서는 캘린더별로 묶어 모두 보인다.
  - 사진이 2장 이상일 때만 칸에 작은 장수 숫자를 단다(보이는 캘린더의 그날 사진 합).
  - 생리·가임기 칸 색과 겹치면 사진이 배경을 차지한다. 기간 막대와 가임기·배란일 라벨은 그대로 사진 위에 둔다.
  - 시트 여는 길: 모바일은 달력 아래 고른 날 목록 머리의 "사진" 버튼과 대표사진 줄. 데스크톱은 칸 클릭(새 일정)은 그대로 두고, 칸 위쪽 작은 사진 버튼(사진 없는 칸은 hover·focus 때만 보임)을 누른다.
  - 시트는 보기 전용: 썸네일 격자, 대표 표시, 올린 사람(캘린더 상세 `members`로 `uploaderId` 매핑), 누르면 원본.
  - 사진 요청이 실패해도 화면 오류를 띄우지 않는다. 실패한 캘린더는 건너뛰고, 이미지는 회색 빈 자리로 둔다.

## 사진 API 요약

- `GET /api/v1/plan/calendars/{id}/photo-covers?from=&to=`: 날짜별 `photoCount`, `coverPhotoId`, `coverThumbnailUrl`. `from`·`to` 둘 다 필수, 400일까지(PLAN043/044). 화면은 월 격자(42칸) 첫날~끝날로 보이는 캘린더마다 한 번씩 부른다.
- `GET /api/v1/plan/calendars/{id}/days/{date}/photos`: 그날 사진 목록(`uploaderId`, `coverYn`, `imageUrl`, `thumbnailUrl` 등).
- `imageUrl`·`thumbnailUrl`은 게이트웨이 기준 상대경로(`/api/v1/plan/calendars/.../photos/{photoId}/original?v=<버전>`)다. 화면이 `VITE_GATEWAY_URL`을 앞에 붙인다.
- 이미지도 `Authorization`이 필요해서 `<img src>`로 바로 못 쓴다. 화면은 `fetch` → blob → `URL.createObjectURL`로 보이고, 달 이동·시트 닫기·언마운트 때 `URL.revokeObjectURL`로 해제한다(`useAuthorizedImage.js`). `?v=`가 현재 버전이면 서버가 `private, max-age=31536000, immutable`로 주므로 다시 받아도 브라우저 캐시가 답한다.
- 업로드 한도: 10MB, JPEG·PNG·WebP(파일 앞 바이트로 판별), 4,000만 화소.
- 지워진 캘린더나 멤버가 아닌 캘린더의 사진은 403이다.
