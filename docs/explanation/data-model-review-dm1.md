# DM-1 진행 상황 (2026-12-07 갱신)

`zemnnni/design/common/DM-1-data-model-review.md`에 반영할 내용. 이전 갱신(커밋 `4a47702`, B-8 Flyway 전환까지) 이후에 바뀐 것만 적었다.

## 요약

| 단계 | 상태 | PR |
|---|---|---|
| B-8 Flyway 전환 (auth, portfolio, invest, plan) | 완료 | #12, #13, #14 |
| 1단계 데이터 버그 (탈퇴 잔재, 담당자 잔재, 알림 시각) | 완료 | #8, #9, #10 |
| 2단계 무결성 (UNIQUE, 외래 키, 인덱스, 제약 이름) | 완료 | #11(plan), #15(auth), #16(invest·portfolio·등급) |
| 등급 삭제 보호 + 등급 외래 키 | 완료 | #16 |
| portfolio 관리자 API 게이트웨이 경로 | 완료 | #17 |
| 3단계 탈퇴 soft delete + 서비스 간 정리 | 완료 | #18 |
| 회원 본인 탈퇴 | 완료 | #19 |
| dist 갱신 | 머지 대기(자동) | #20 |
| 운영 배포 | **남음** | - |

## 서비스별 마이그레이션 (main 기준)

| 서비스 | 파일 | 내용 |
|---|---|---|
| auth | V1 baseline, V2 역할·포털 시드 | B-8 |
| auth | V3 | 이메일 UNIQUE(빈 문자열 → NULL, 중복이면 배포 중단), 소셜 연동·리프레시 토큰·설정·역할 매핑 외래 키(고아 행 정리 후), 유니크 제약 6개 `uq_<테이블>_<컬럼>` |
| auth | V4 | `auth_users.withdrawn_dt`, `withdrawal_sent_yn` (탈퇴 outbox) |
| plan | V3 | 조회·스케줄러 인덱스, 고아 담당자 정리, user_id 26자, 초대 코드 제약 이름 |
| plan | V4 | 등급 외래 키(+ MEMBER 등급 시드) |
| invest | V3 | 알림 시각 HH:mm 정규화 |
| invest | V4 | 조회 인덱스, 관심 종목 → 알림 설정 외래 키, 카카오 인증 제약 이름 |
| invest | V5 | 등급 외래 키(+ MEMBER 등급 시드) |
| portfolio | V2 | 예전 SQL로 만든 회원 테이블을 엔티티에 맞춤 |
| portfolio | V4 | 조회 인덱스, 링크 → 포트폴리오, 코드 → 코드 그룹 외래 키, 제약 이름 2개 |
| portfolio | V5 | 등급 외래 키(+ MEMBER 등급 시드) |

## 결정 기록

- **등급 외래 키와 삭제 보호를 함께**: 외래 키만 걸면 사용 중인 등급 삭제가 500이 된다. 삭제 API가 정회원·접근 정책 사용 수를 먼저 세어 409 `COMMON110`으로 거절하고, 외래 키는 그 뒤의 안전장치.
- **MEMBER 등급 시드**: 정회원 기본 등급 `MEMBER`를 등급 마스터에 넣는 곳이 없었다. 외래 키를 걸면 빈 DB에서 정회원 가입이 실패하므로 마이그레이션이 없으면 넣는다(priority 1, 가장 낮음).
- **고아 데이터 처리**: 지워진 부모에 매달린 자식(링크, 관심 종목, 소셜 연동 등)은 지운다. 운영 데이터 의미가 있는 것(그룹 없는 코드, 마스터에 없는 등급, 중복 이메일)은 지우지 않고 값을 알리며 마이그레이션을 멈춘다.
- **탈퇴는 soft delete**: 회원 행은 `DELETED`로 남기고 로그인 ID·비밀번호·이메일·소셜 ID를 비운다(같은 값으로 재가입 가능). 닉네임은 "탈퇴한 회원". 토스 본인인증 이력(이름·전화번호·생일)은 지운다. 통합 로그아웃 표식으로 발급된 액세스 토큰도 즉시 거부.
- **서비스 간 정리는 Redis Stream**: 서비스마다 DB가 달라 외래 키로 못 막는다. auth가 `auth_users`를 outbox로 써서 10초마다 `myworld:events:user-withdrawn`에 보내고, 각 서비스가 자기 소비자 그룹(서비스 이름)으로 30초마다 읽어 지운 뒤 ACK. Redis가 죽어 있어도 auth 쪽 목록이 남고, 서비스가 내려가 있어도 다시 뜨면 대기 목록부터 처리한다. Redis는 기존 클러스터 것(AOF + 볼륨)을 그대로 쓴다.
- **plan 캘린더**: 탈퇴한 회원이 주인인 캘린더는 다른 멤버가 있으면 가장 먼저 참여한 멤버에게 주인 이전, 혼자였으면 삭제. 공유 일정·댓글은 남긴다.
- **본인 탈퇴**: `GET/POST /api/v1/users/me/withdrawal`. 확인 문구 "탈퇴" 필수, 비밀번호로 가입한 계정은 비밀번호도. 안내 문구는 서버가 내려준다. plan·invest·portfolio 헤더 더보기에 "회원 탈퇴"(`@myworld/ui-common`의 `WithdrawalDialog`).
- **auth 컬럼 이름 정리는 하지 않음**: `identity_verified` → `_yn` 같은 이름 변경은 배포 중 이전 버전 파드가 깨진다. 얻는 것에 비해 위험이 커서 보류.

## 배포 전 운영 DB 확인 (아직 안 함)

```sql
-- auth: 행이 나오면 V3에서 배포가 멈춘다
SELECT email, count(*) FROM auth_users WHERE btrim(coalesce(email,'')) <> '' GROUP BY email HAVING count(*) > 1;
-- auth: V3가 지울 고아 행 수
SELECT 'oauth', count(*) FROM auth_user_oauth c WHERE NOT EXISTS (SELECT 1 FROM auth_users u WHERE u.id = c.user_id)
UNION ALL SELECT 'refresh', count(*) FROM auth_refresh_token c WHERE NOT EXISTS (SELECT 1 FROM auth_users u WHERE u.id = c.user_id)
UNION ALL SELECT 'prefs', count(*) FROM auth_user_preferences c WHERE NOT EXISTS (SELECT 1 FROM auth_users u WHERE u.id = c.user_id)
UNION ALL SELECT 'roles', count(*) FROM auth_user_roles c WHERE NOT EXISTS (SELECT 1 FROM auth_users u WHERE u.id = c.user_id);
-- auth: 이미 DELETED인 회원은 배포 직후 서비스 데이터가 정리된다
SELECT count(*) FROM auth_users WHERE status = 'DELETED';

-- portfolio: 행이 나오면 V4에서 배포가 멈춘다
SELECT DISTINCT group_code FROM pf_code c WHERE NOT EXISTS (SELECT 1 FROM pf_code_group g WHERE g.group_code = c.group_code);

-- plan(pl_), invest(inv_), portfolio(pf_) 각각: 행이 나오면 등급 외래 키 마이그레이션에서 멈춘다
SELECT DISTINCT grade FROM pf_service_member WHERE grade <> 'MEMBER' AND grade NOT IN (SELECT grade_code FROM pf_grade_master)
UNION SELECT DISTINCT required_grade FROM pf_access_policy
WHERE required_grade IS NOT NULL AND required_grade <> 'MEMBER' AND required_grade NOT IN (SELECT grade_code FROM pf_grade_master);
```

## 남은 일

- 운영 DB 확인 쿼리 실행(운영 DB에 닿는 컴퓨터에서) → 배포(`myworld-deploy` 스킬).
- 배포 후 k8s: portfolio·invest·plan에 `REDIS_HOST/PORT`(ConfigMap)와 `REDIS_PASSWORD`(`myworld-redis-secret`)가 들어갔는지 확인. `kubectl apply -f k8s/02-configmaps.yaml` 포함.
- 배포 후 Redis에서 소비자 그룹 확인: `XINFO GROUPS myworld:events:user-withdrawn` → portfolio·invest·plan, pending 0.

## 따로 발견한 것

- CI 화면 캡처 단계가 가끔 30초 시간 초과로 실패했다(#15). 원인은 응답 없는 외부 폰트 CSS(jsdelivr)가 `load`를 붙잡는 것. `e2e-screens.mjs`가 DOMContentLoaded까지만 필수로 기다리고 한 번 재시도하도록 고쳤다.
- 각 앱 Dockerfile은 소스에서 다시 빌드하므로 저장소의 `apps/*/dist`는 배포에 쓰이지 않는다. CLAUDE.md의 "dist는 배포용으로 따로 커밋" 규칙은 실제 배포 방식과 맞지 않으니 규칙을 고칠지 정할 것.
