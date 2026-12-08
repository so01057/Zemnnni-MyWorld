# 서비스 설정 규격

재기동이나 재배포 없이 운영 중에 바꾸고 싶은 값(스팸 제한 개수, 토큰 만료일 같은 것)은 서비스마다 설정으로 둔다. 모든 서비스가 같은 규격으로 설정을 내주고, 화면은 공용 `SettingsPanel`(`@myworld/ui-common`) 하나로 그린다. 그래서 설정을 고치는 곳이 두 군데가 된다.

- **각 서비스의 운영 관리 화면.** 그 서비스를 운영하면서 바로 고친다. 예: 블로그 `/manage`.
- **관리자 포털 시스템 설정 탭.** 서비스를 골라 한곳에서 본다. `apps/myworld-admin-ui-web/src/constants.js`의 `SETTING_SERVICES`에 서비스를 한 줄 더하면 나타난다.

## API

ADMIN만 부를 수 있다. 게이트웨이가 넣은 `X-User-Role`로 확인한다.

| 요청 | 응답 |
|---|---|
| `GET {base}/admin/settings` | 설정 목록 |
| `PUT {base}/admin/settings/{key}` 본문 `{"value": "..."}` | 바뀐 설정 하나. 값이 틀리면 400과 사람이 읽을 메시지 |

설정 하나의 모양:

| 필드 | 뜻 |
|---|---|
| `key` | 설정 키. 점으로 나눈 소문자 (`comment.rate.per_minute`). API 주소에만 쓰고 화면에는 보이지 않는다 |
| `value` | 값. 언제나 문자열 |
| `valueType` | `INT`, `YN`, `TEXT`. 화면이 숫자 칸, 켜기/끄기 스위치, 글자 칸을 고른다. 없으면 `TEXT` |
| `minValue`, `maxValue`, `unit` | `INT`의 허용 범위와 단위(개, 일). 화면은 보여 주기만 하고 검사는 서버가 한다 |
| `description` | 화면에 보이는 이름 |
| `modifier`, `modifyText` | 마지막으로 고친 사람과 시각. 시각은 서버가 `yyyy.MM.dd HH:mm`(KST)으로 만든다 |

## 저장

- 테이블은 서비스 접두사를 붙인 `{prefix}_setting`(키, 값, 형식, 범위, 단위, 설명, 순서, 감사 컬럼)이다.
- 새 설정은 기본값과 함께 마이그레이션으로 넣는다. DB에 손으로 넣지 않는다.
- 코드는 값이 없거나 읽을 수 없으면 기본값으로 돈다. 잘못된 값 하나로 기능이 멈추지 않게 한다.
- 여러 레플리카가 같은 값을 보도록, 자주 읽지 않는 설정은 캐시 없이 매번 읽는다.

## 지금 상태

| 서비스 | 설정 | 고치는 곳 |
|---|---|---|
| myworld-blog | 댓글 받기, IP별 1분·하루 댓글 수, 링크 보류 기준, IP 해시 보관 기간 (`bl_setting`) | 블로그 `/manage`, 관리자 포털 |
| myworld-auth | 리프레시 토큰 만료일 (`auth_system_setting`). `valueType`이 아직 없어 글자 칸으로 보인다 | 관리자 포털 |
| myworld-portfolio, invest, plan | 아직 없음. 운영 중에 바꿀 값이 생기면 이 규격으로 더한다 | |
