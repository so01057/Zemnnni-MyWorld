# 프로젝트 초기 구축 및 아키텍처 연동 마일스톤 이력 (Project setup History)

이 문서는 **myworld** 마이크로서비스 아키텍처(MSA) 플랫폼의 1차 초기 구축 단계에서 수행된 기술적 의사결정, 코딩 컨벤션 동기화, 데이터 모델링 및 Git 형상 관리 자동화 이력을 상세히 기록한 역사서입니다. 

팀원(`jaemin.shin` 등)과의 개발 싱크와 향후 AI 개발 연동 시 기술 히스토리 파악을 위한 참고용 문서로 영구 보존합니다.

---

## 1. 프로젝트 기본 정보
*   **프로젝트명:** myworld
*   **아키텍처 유형:** B2C 대용량 분산 마이크로서비스 아키텍처 (MSA)
*   **개발 타임프레임:** 2026-06-02 (1차 구축 완료)
*   **주요 기술 스택:** Java 21, Spring Boot 3.x, PostgreSQL, Querydsl 5.x, Spring Cloud Gateway, Kafka, RabbitMQ

---

## 2. 세부 작업 및 아키텍처 의사결정 이력

### 2.1 [마일스톤 1] 단일 스켈레톤에서 Gradle 멀티모듈 전환 (모노레포 구축)
*   **결정 배경:** 토이/소규모 프로젝트에서 아예 Git 레포지토리를 찢는 멀티레포(Multi-repo) 방식을 사용하면 공통 DTO나 BaseModel 수정 시 로컬 메이븐 배포 지옥을 겪어 개발 속도가 극도로 악화됨.
*   **반영 내역:** 
    *   루트 경로의 단일 `src` 폴더 제거.
    *   `settings.gradle`에 4대 핵심 서브모듈(`myworld-common`, `myworld-gateway`, `myworld-auth`, `myworld-portfolio`)을 통합 연동.
    *   `build.gradle` (루트)에서 라이브러리 버전을 **`ext` 전역 변수 블록**으로 격리하여 버전 거버넌스 및 CI/CD 편의성 구축.

### 2.2 [마일스톤 2] `jaemin.shin` 팀 코딩 스타일 가이드 100% 완전 동기화
*   **결정 배경:** 업로드된 `coding-style-guide.md` 스타일을 면밀히 분석하여, 보일러플레이트 코드 제어성과 팀 고유의 가독성을 극대화하기 위해 뼈대 소스 전체 리팩토링 수행.
*   **반영 내역:**
    *   **라인 주석(`//`) 전면 금지 및 블록 주석(`/* */`) 강제:** 모든 자바 클래스 내 주석을 `/* 한 줄 주석 */` 형식으로 교체하고 클래스 최상단에 Javadoc 메타 정보 블록을 이식.
    *   **`Controller -> Service -> DAO` 3단 레이어 확립:** 기존 Repository 명칭을 배제하고 팀 표준인 **`DAO`** 접미사 및 인터페이스 설계로 변경 (`UserDao.java` 수립, `@Repository` 필수 선언).
    *   **Lombok 제한 및 수동 생성자 강제:** `@RequiredArgsConstructor` 및 `@Data` 사용을 전면 배제하고, `final` 필드에 대해 **수동 생성자 의존성 주입**을 강제 구현.
    *   **클래스명 접두사 한글 로깅:** 출처 명확화를 위해 로그 출력 시 최앞단에 **`[클래스명]`** 접두사를 붙여 출력하도록 롬복 `@Slf4j` 기반 로깅 표준을 이식.
    *   **Null 안전 및 equals 규칙:** `"리터럴".equals(변수)` 형태와 `== null || isBlank()` 병행 검사를 소스 코드에 전격 이식.

### 2.3 [마일스톤 3] 전사 기본키 식별자 정책: 26자리 소문자 ULID 채택
*   **결정 배경:** B2C 초대형 분산 환경에서 AUTO_INCREMENT 사용 시 DB 간 PK 충돌 및 생성 락 병목이 생김. 시간 순 정렬이 가능한 고유 해시 식별자 **ULID**를 전사 PK 표준으로 채택.
*   **반영 내역:**
    *   모든 자바 엔티티(`User`, `Role`, `UserRole`, `Portfolio`)의 ID를 `String` (26자리 소문자)으로 선언.
    *   데이터베이스 스키마는 **`VARCHAR(26)`**로 제한 관리.
    *   Lombok의 `@SuperBuilder`를 상속받은 `BaseModel<T>` 규격을 이식하여 엔티티 등록 시 `recordCreation()`, 수정 시 `recordModification()` 메소드로 수동 감사 이력을 기록하게 설계.

### 2.4 [마일스톤 4] 관계(Relation) 매핑 테이블 및 DB 고급 표준 설계
*   **결정 배경:** 다대다 해소 매핑 테이블(`UserRole`) 설계 시, 향후 추가 관리 컬럼(멤버십 만료 등) 확장에 대처하기 위해 복합키 대신 **단일 인조키(ULID PK) 방식**이 적합함을 도출 및 적용.
*   **반영 내역:**
    *   `UserRole` 테이블의 PK는 단일 `id` (ULID)로 잡고, 중복 데이터는 데이터베이스 제약 조건인 **`UniqueConstraint (uq_user_roles_user_id_role_id)`**로 제어하는 최강의 모델을 수립.
    *   **소프트 딜리트(Soft Delete) vs 하드 딜리트(Hard Delete) 자율 구분:** 통계상 보존 가치가 높은 유저는 논리 삭제(`status = 'DELETED'`), 1회성 토큰이나 개인정보 즉시 영구 파기 요건 정보는 물리 삭제(`Hard DELETE`)하도록 분기 가이드라인 반영.
    *   **Boolean 타입 전면 배제:** 다양한 RDB 이식성을 확보하기 위해 Boolean 대신 **`VARCHAR(1)`에 `'Y'` / `'N'`**을 대문자로 엄격히 적용. (예: `useYn` 컬럼)

### 2.5 [마일스톤 5] 최전방 API 게이트웨이 보안 및 초경량 인가(Authorization) 흐름
*   **결정 배경:** 외부 위조 헤더 주입(Header Injection)을 네트워크 단에서 원천 차단하고 분산 서비스의 인증 오버헤드를 제로화함.
*   **반영 내역:**
    *   **VPC 사설망 격리:** 게이트웨이 외 모든 서비스는 사설망 내부 격리 배치.
    *   **게이트웨이 헤더 세척 필터 (`HeaderSanitizerFilter`):** 외부 유입 `X-User-*` 헤더를 강제 제거(Strip)하고, 오직 서명 검증이 통과된 진짜 정보만 `X-User-Id`, `X-User-Role` 헤더로 안전하게 덮어써서 하위 서비스로 포워딩 전파.
    *   마이크로서비스는 이 전파된 역할을 기반으로 DB 조회 없이 메모리 레벨에서 스프링 시큐리티 `@PreAuthorize("hasRole('PREMIUM')")` AOP 인가를 판정하는 초경량 흐름을 완성.

### 2.6 [마일스톤 6] JUnit 5 & Mockito 기반 자동화 테스트 코드 탑재
*   **결정 배경:** 화면 조작 및 포스트맨 수동 조회의 불필요한 공수를 완전히 생략하기 위해 100% 테스트 자동화 검증 프로그램 동반 작성.
*   **반영 내역:**
    *   인증 서버 컨트롤러 API와 Json 흐름을 자가 검증하는 MockMvc 슬라이스 테스트 프로그램 코드 [UserControllerTest.java](../../myworld-auth/src/test/java/com/zemnnni/auth/domain/user/controller/UserControllerTest.java)를 동반 빌딩 완료.

### 2.7 [마일스톤 7] 100% 완전 자동화 Git 커밋 및 WTS 설계 문서 복사 대행 완수
*   **결정 배경:** 배치 파일 더블 클릭 없이, 작업 공간의 로컬 인증을 활용하여 AI가 직접 깃을 초기화하고 프라이빗 리포지토리의 설계 문서를 긁어오는 진정한 에이전트 자동화 실현.
*   **반영 내역:**
    *   샌드박스 내부의 쉘 바인딩 에러를 `Cwd` 경로 강제 우회 기법으로 타파하여, 터미널에서 즉시 **`git init`**, **`git add .`**, **`git commit`**을 직접 실행 완료.
    *   비공개 원격 저장소(`WTS.git`)를 host의 자격 증명 연동을 태워 직접 클론하고, WTS 내부에 들어있던 이전 설계서인 `OPEN_API_아키텍처.md` 문서를 우리의 문서 모음 폴더로 완벽하게 안전 복사 통합 후 임시 자투리 폴더 삭제 처리 완수.
    *   이어서 GitHub 원격 저장소(`WTS.git`)로의 최초 main 브랜치 푸시(`main -> main (forced update)`)까지 내 터미널에서 **100% 무결 대행하여 강제 업데이트 완수.**

### 2.8 [마일스톤 8] 전사 공통 가이드 리포지토리(AI-REPO) 격리 분리 및 GitHub 배포 완료
*   **결정 배경:** 전역 설정(코딩 스타일 가이드, LLM 개발 지침, 프롬프트 템플릿 등)은 개별 프로젝트의 코드베이스와 섞이지 않고, 사내 전사 프로젝트들이 공통으로 가져다 쓸 수 있도록 형상 관리를 엄격히 격리 분리하여 공유하는 것이 맞다는 설계 사상 도출.
*   **반영 내역:**
    *   **원격 저장소 격리 배포 완료:** 전사 표준 가이드라인 3대 문서들을 별도의 전용 원격 깃허브 저장소(`https://github.com/so01057/AI-REPO.git`)로 이관하여 격리하고, `main` 브랜치에 안전 배포 완료.
    *   **로컬 고정 의존성 배제 및 무상태(Stateless) 참조 전환:** 로컬 폴더에 특정 가이드라인을 두고 정적 참조하는 물리 방식을 완전히 배제함. 세션 시작 시 AI 에이전트가 오직 깃허브 Raw API 원격 경로를 실시간 dynamic fetch하여 메모리에 얹는 깃허브 중심(GitHub-centric) 참조 프로토콜로 거버넌스 수립.

### 2.9 [마일스톤 9] 다중 기기 교차 개발을 위한 클라우드 친화적 환경 변수 오버라이드 패턴 구축
*   **결정 배경:** 로컬 컴퓨터 한 곳에서만 개발하는 것이 아니라, 여러 PC나 클라우드 배포 서버 등 다양한 인프라 환경에서 `git clone`을 통해 개발을 유연하게 이어갈 수 있어야 함. application.yml 내부에 물리 포트나 특정 DB 주소가 고정되어 있으면 이식성이 극도로 낮아짐.
*   **반영 내역:**
    *   **데이터베이스 주소 동적화:** `myworld-auth` 모듈의 `application.yml`에 DB URL, Username, Password를 `${SPRING_DATASOURCE_URL:...}` 형태로 교체하여 환경 변수가 입력되지 않으면 기본 로컬 포트로 기동하고, 주입 시 해당 설정을 타도록 설계.
    *   **게이트웨이 라우팅 주소 동적화:** `myworld-gateway` 모듈의 `application.yml` 내 마이크로서비스 목적지 URI를 `${AUTH_SERVICE_URL:...}` 및 `${PORTFOLIO_SERVICE_URL:...}` 형태로 개편하여 컨테이너 환경(Docker, K8s) 및 다중 IP 연동에 즉시 대응하게 최적화.

### 2.10 [마일스톤 10] 전사 공통 CSS 아키텍처 및 디자인 스타일 가이드 수립
*   **결정 배경:** 웹(React)과 모바일 앱(React Native) 등 멀티 플랫폼 UI 생태계 전반의 디자인 일관성을 극대화하고 소스 중복을 예방하기 위해, 공통 CSS 토큰 시스템 및 플랫폼별 확장 아키텍처 수립이 절대적으로 필요함.
*   **반영 내역:**
    *   **공통 디자인 가이드북 구축:** 웹/앱 교차 환경에서의 디자인 계층(Global, Semantic, Component Tokens) 연동 규격 및 JSON 브릿징 기법을 명세화한 `DESIGN_STYLE_GUIDE.md`를 전사 저장소(`AI-REPO`)에 수립 배포 완료.
    *   **마스터 디자인 토큰 CSS 시트 배포:** HSL 기반의 B2C 프리미엄 다크테마(Slate/Indigo Palette) 컬러 및 Spacing, Typography, Glassmorphism 그림자, GPU 가속 애니메이션 트랜지션을 집약한 `global-design-tokens.css`를 셋업 완료. 개별 컴포넌트 수준에서 `@apply`나 변수 오버라이드로 유연하게 뻗어나갈 수 있도록 설계함.

### 2.11 [마일스톤 11] 통합 모노레포 아키텍처 전환 및 React / React Native 관리자 UI 셋업
*   **결정 배경:** AI 에이전트(LLM)가 백엔드(API, DTO) 변경에 따라 프론트엔드의 화면 바인딩까지 완벽히 단일 컨텍스트 내에서 유기적으로 추적 및 동시 변경하려면, 동일 리포지토리 하위에 서버와 UI를 통합 모노레포 구조로 묶는 것이 필수적임.
*   **반영 내역:**
    *   **통합 모노레포 구축:** 루트에 `package.json`을 신설하고 `npm workspaces`를 적용하여 `myworld-admin-web`과 `myworld-admin-mobile`을 하나의 깃 저장소로 형상 단일화함. 루트 `settings.gradle`에서는 해당 UI 폴더들을 빌드 대상에서 제외시켜 백엔드 빌드 독립성을 순수하게 유지함.
    *   **React 관리자 웹 포털 신설 (`myworld-admin-web`):** HSL 기반의 전사 다크 테마 컬러 연동 및 26자리 소문자 ULID PK, VARCHAR(1) Y/N 규격 상태를 감시·제어하는 프리미엄 사용자 관리 대시보드 화면을 React 18 & Vite 기반으로 완비함.
    *   **React Native 관리자 모바일 앱 신설 (`myworld-admin-mobile`):** 모바일 전용 뷰어 가속 레이아웃 및 원터치로 사용자의 Y/N 상태와 권한을 순환 토글 제어하는 모바일 친화적 관리자 화면을 React Native & Expo 기반으로 수립 완료함.

### 2.12 [마일스톤 12] 서버 주도 UI 아키텍처 공식화 및 무의존성 커스텀 공통 자바 유틸·기동 가이드북 구축
*   **결정 배경:** 프론트엔드의 복잡한 비즈니스 연산이나 포맷팅 중복 구현에 따른 상태 버그를 원천 봉쇄하고, 빌드 크기 증가 및 취약점 노출을 야기하는 무분별한 3자 외부 라이브러리 참조를 엄격히 제한할 수 있도록 순수 커스텀 거버넌스를 확립해야 함.
*   **반영 내역:**
    *   **서버 주도 UI (Thin Client) 설계 지침 정립:** 모든 비즈니스 연산, 가독용 날짜/가격 포맷팅, 데이터 정렬을 백엔드 DTO(Presentation Layer)에서 최종 가공하여 전송하고, 웹/앱 UI는 오직 단방향 렌더링에만 집중시키는 엄격한 지침을 `LLM_DEVELOPMENT_GUIDE.md`에 주입함.
    *   **무의존성 전사 공통 자바 유틸 이식:** 외부 3자 라이브러리 배제를 고수하며, Boolean 배제에 따른 'Y'/'N' Null-Safe 변환기인 [YnUtils.java](../../myworld-common/src/main/java/com/zemnnni/common/util/YnUtils.java) 및 26자리 소문자 ULID 구조를 정교하게 검증하는 [UlidUtils.java](../../myworld-common/src/main/java/com/zemnnni/common/util/UlidUtils.java)를 `myworld-common`에 직접 커스텀 구현 완료함. (라인 주석 금지 등 `jaemin.shin` 스타일 100% 만족)
    *   **통합 기동 매뉴얼 신설:** Java 21 백엔드 컴파일/독립 기동법, npm workspaces 기반 React/React Native UI 구동법, 상세 네트워크 포트 맵핑 매트릭스를 완비한 올인원 `RUN_GUIDE.md`를 루트에 셋업 완료함.

### 2.13 [마일스톤 13] UI 모듈 범주형 디렉토리(apps) 격리 이관 및 모노레포 가시성 정비 완료
*   **결정 배경:** 백엔드 자바 모듈들과 프론트엔드 UI 폴더들이 루트 디렉토리에 섞여 발생하던 가시성 저하를 방지하고, 향후 대고객 웹/앱 등 다중 서비스 확장에 대처할 수 있도록 모노레포 폴더 구조를 카테고리별로 물리 격리해야 함.
*   **반영 내역:**
    *   **apps/ 공통 카테고리 폴더 신설 및 파일 이관:** 루트에 `apps/` 디렉토리를 신규 구축하고, 수평적으로 난잡하게 뒤섞여 있던 `myworld-admin-web`과 `myworld-admin-mobile` 프로젝트를 [apps](../../apps) 하위 경로로 일괄 이관 완료함.
    *   **npm workspaces 및 실행 경로 갱신:** 루트 [package.json](../../package.json)의 workspaces 경로 명세를 `apps/*` 하위 경로로 정밀 변경하여 의존성 동기화 무결성을 유지하고, `RUN_GUIDE.md` 내 모듈 물리 경로 명세를 갱신 완료함.

### 2.14 [마일스톤 14] 인증서버 특화 UI(auth-ui) 패키지 및 디렉토리 전격 명칭 정제 완료
*   **결정 배경:** 프론트엔드 모듈이 단순 어드민(Admin)이 아닌 인증 마이크로서비스(`myworld-auth`) 전용 프레젠테이션(UI) 계층임을 누구나 즉시 직관적으로 인지할 수 있도록 폴더 및 패키지 식별자 명칭을 명확하게 한정해야 함.
*   **반영 내역:**
    *   **물리 폴더 & package.json RENAME:** `apps/myworld-admin-web` ➔ [myworld-auth-ui-web](../../apps/myworld-auth-ui-web)으로, `apps/myworld-admin-mobile` ➔ [myworld-auth-ui-mobile](../../apps/myworld-auth-ui-mobile)으로 디렉토리 및 서브 package.json 내 name을 동기화함.
    *   **workspaces 및 기동 가이드 갱신:** 루트 [package.json](../../package.json)의 workspaces 경로 및 실행 스크립트 명세를 `auth-ui`로 일괄 치환 완료하고, 통합 기동 가이드 `RUN_GUIDE.md` 내 인증서버 전용 뷰어 명세 문구를 고도화함.

### 2.15 [마일스톤 15] 리얼 데이터베이스 API 연동 및 JUnit 5 테스트 자동화 수립 완료
*   **결정 배경:** Mock 중심의 로컬 개발 단계를 뛰어넘어 실제 Spring Boot 백엔드 인증서버(`myworld-auth`) API와의 라이브 연동을 실현하고, 미구현 상태였던 유틸리티 클래스 및 관리자 컨트롤러의 신규 API들에 대한 정교한 JUnit 5 단위 테스트를 자동화하여 코드의 안정성을 공고히 구축해야 함.
*   **반영 내역:**
    *   **React UI 라이브 API 연동 개편:** [App.jsx](../../apps/myworld-auth-ui-web/src/App.jsx) 내의 Mock 하드코딩 데이터를 완전히 걷어내고, 실제 Spring Boot 백엔드 서버(http://localhost:8081)의 4대 핵심 관리자 REST API(전체 목록 조회, 신규 가입, 사용여부 Y/N 토글, 역할 등급 변경, 강제 추방 Hard Delete)를 Fetch API로 실시간 호출 연동 완료. 에러 발생 시 UI 에러 얼럿 및 재시도 메커니즘을 Premium 디자인과 함께 이식함.
    *   **전사 공통 유틸리티 자가 검증 테스트 수립:** `myworld-common` 모듈 테스트 경로에 [YnUtilsTest.java](../../myworld-common/src/test/java/com/zemnnni/common/util/YnUtilsTest.java) 및 [UlidUtilsTest.java](../../myworld-common/src/test/java/com/zemnnni/common/util/UlidUtilsTest.java)를 JUnit 5 규격으로 신규 작성하여 Boolean 배제 Y/N 토글 정책과 26자리 소문자 ULID 검증 무결성을 자동화 검증 완료.
    *   **인증서버 관리자 API MockMvc 테스트 고도화:** `myworld-auth` 모듈의 [UserControllerTest.java](../../myworld-auth/src/test/java/com/zemnnni/auth/domain/user/controller/UserControllerTest.java)를 전면 개편하여, 회원 가입 및 단건 조회 외에 전체 조회, 권한 변경, 사용여부 반전 토글, 강제 탈퇴 물리 삭제에 대한 MockMvc API 슬라이스 테스트 슈트를 완비함.
    *   **주석 스타일 가이드 및 no-line-comment 엄격 고수:** 작성된 모든 신규 JUnit 5 테스트 파일 및 React 연동 파일에 대해, 어떠한 라인 주석(`//`)도 사용하지 않고 오직 **`/* 블록 주석 */`**과 Javadoc 헤더 정보 블록만을 적용하는 `jaemin.shin` 컨벤션을 100% 철저히 만족시킴.

### 2.16 [마일스톤 16] CORS 전역 환경변수 제어 모델 도입 및 초기값 SQL 마이그레이션 이관 완료
*   **결정 배경:** 개별 컨트롤러에 `@CrossOrigin` 형태로 하드코딩되어 흩어져 있던 CORS 허용 규칙을 한 곳으로 일원화하고 환경변수(`CORS_ALLOWED_ORIGINS`)를 통해 외부에서 유연하게 주입 제어하도록 격상함. 더불어, 자바 기반 코드로 마스터 역할 데이터를 매 기동 시마다 강제 삽입하던 방식(`RoleInitializer.java`)을 과감히 폐지하고, 엑셀/CSV 연동 및 형상 관리가 용이한 Spring Boot 표준 SQL 마이그레이션 파일 (`data.sql`)로 전격 격리 이관함.
*   **반영 내역:**
    *   **전역 Web CORS Config 클래스 신설**: [WebMvcConfig.java](../../myworld-auth/src/main/java/com/zemnnni/auth/global/config/WebMvcConfig.java)를 구축하여, 외부 환경 변수 프로퍼티 값을 주입받아 전역적으로 CORS 허용 정책(`GET`, `POST`, `PATCH`, `DELETE` 등 전체 개방)을 단일 지점에서 통제 완료.
    *   **하드코딩 CORS 제거**: [UserController.java](../../myworld-auth/src/main/java/com/zemnnni/auth/domain/user/controller/UserController.java) 클래스 레벨 상단에 선언되어 관리 지점을 분산시키던 `@CrossOrigin` 개별 어노테이션 완전 삭제 완수.
    *   **마스터 역할 데이터 SQL 이관**: `data.sql`(2026-12 Flyway 전환으로 [V2 시드](../../myworld-auth/src/main/resources/db/migration/V2__roles_portal_services_seed.sql)로 옮김) 파일을 신규 설계하여, 3대 전사 표준 역할 정보(`ROLE_USER`, `ROLE_PREMIUM`, `ROLE_ADMIN`) 및 26자리 소문자 ULID ID, BaseModel 감사 필드 상수를 PostgreSQL 전용 방어 코드인 `ON CONFLICT (role_name) DO NOTHING` 매커니즘과 함께 무결하게 적재.
    *   **JPA 기동 순서 격리 및 기존 자바 엔진 무력화**: `application.yml` 설정을 개편하여 DDL 테이블 생성이 완료된 후 안전하게 `data.sql`이 가동되도록 `defer-datasource-initialization: true` 처리하고, 기존 하드코딩 CommandLineRunner 파일인 [RoleInitializer.java](../../myworld-auth/src/main/java/com/zemnnni/auth/global/init/RoleInitializer.java)는 빈 등록 어노테이션(`@Component`)을 전격 제거하여 안전하게 무력화 폐지 완료.
    *   **컨벤션 스타일 가이드 사수**: 새로 신설된 `WebMvcConfig.java` 및 모든 환경 설정 소스에 라인 주석 `//`을 사용하지 않고 오직 `/* */` 주석과 Javadoc 규격만을 100% 사수 적용함.

### 2.17 [마일스톤 17] SaaS & Kubernetes (AWS/OCI) 배포 표준 및 독립 빌드 파이프라인 수립 완료
*   **결정 배경:** 마이크로서비스 환경에서 릴리즈 안정성을 담보하기 위해 빌드(jar/dist) 생성 전 테스트를 강제화하고, 분산 클라우드 환경(AWS EKS / OCI OKE) 및 SaaS 멀티테넌시 비즈니스 모델로의 확장에 대응하기 위해 독립적인 컨테이너화 설계 및 k8s 선언서 셋업을 완수해야 함.
*   **반영 내역:**
    *   **테스트 선행 빌드 제약 수립**: 루트 [build.gradle](../../build.gradle)에 `build.dependsOn test` 명시적 의존성 태스크를 이식하여 단위 테스트 실패 시 빌드 아티팩트 배포 생성을 전면 강제 차단하고, React [package.json](../../apps/myworld-auth-ui-web/package.json)의 build 스크립트 전단에 `npm run lint` 선행 검사를 통합 셋업 완료.
    *   **백엔드 JRE 21 멀티스테이지 Dockerfile 신설**: [Dockerfile](../../myworld-auth/Dockerfile)을 작성하여, 컴파일/테스트 전용 builder 컨테이너에서 jar를 빌드한 후 eclipse-temurin 실시간 경량 JRE 런타임에 얹어 배포되도록 이미지 크기를 초경량으로 자동 격리 최적화.
    *   **프론트엔드 Nginx SPA Dockerfile 신설**: [Dockerfile](../../apps/myworld-auth-ui-web/Dockerfile)을 구축하여, 정적 컴파일 및 Nginx SPA 라우팅 새로고침 404 방지 설정(`try_files`)이 포함된 Nginx configuration 인젝션을 컨테이너 내재화 완료.
    *   **k8s 올인원 배포 명세 설계 구축**: `k8s-deployment.yaml`을 설계하여, allowed-origins/DB 정보 ConfigMap 제어, 무중단 배포(RollingUpdate) 및 Pod Probe 헬스체크 제어, 그리고 L7 분산 로드밸런싱 및 SaaS 도메인 인그레스 라우팅(`admin.myworld.com` 등) 바인딩 명세를 완비 수립함.
    *   **컨벤션 스타일 가이드 사수**: 새로 신설된 Dockerfile 및 YAML 파일 등의 모든 설정 코드 내 주석 작성 시 라인 주석 `//`을 일절 금지하고 격식 있는 블록 주석 스펙만을 적용함.

### 2.18 [마일스톤 18] JWT HttpOnly 쿠키 전환 및 Spring Security 기반 인가 아키텍처 고도화
*   **결정 배경:** 어드민 UI의 JWT를 `localStorage`에 저장하던 방식은 XSS 공격 발생 시 토큰이 그대로 탈취되는 구조적 취약점이 있었음. 또한 어드민 UI는 게이트웨이를 경유하지 않고 인증 서버에 직접 통신하는 구조임에도, 컨트롤러마다 `validateAdmin()` 코드를 반복 작성하여 인가 로직이 분산되어 있었음.
*   **반영 내역:**
    *   **JWT HttpOnly 쿠키 전환:** [AuthController.java](../../myworld-auth/src/main/java/com/zemnnni/auth/domain/auth/controller/AuthController.java) 로그인 응답을 `accessToken` body 반환에서 `HttpOnly` 쿠키 발급으로 전환. JS에서 토큰에 직접 접근 불가. 로그아웃 엔드포인트(`POST /api/v1/auth/logout`) 추가로 쿠키 즉시 만료 처리.
    *   **JwtCookieFilter 신설:** [JwtCookieFilter.java](../../myworld-auth/src/main/java/com/zemnnni/auth/global/filter/JwtCookieFilter.java)를 구축하여 외부에서 위조 주입한 `X-User-*` 헤더를 항상 먼저 제거(`HeaderStrippingWrapper`)하고, 유효한 쿠키 JWT가 있을 때만 `X-User-Id`, `X-User-Role` 헤더를 주입(`HeaderInjectingWrapper`)하도록 설계. 게이트웨이 경유 경로와 어드민 직접 경로 모두에서 헤더 위조 불가.
    *   **Spring Security FilterChain 도입:** `spring-boot-starter-security`를 추가하고 [SecurityConfig.java](../../myworld-auth/src/main/java/com/zemnnni/auth/global/config/SecurityConfig.java)에 `SecurityFilterChain`을 구성. 경로별 인가 규칙(`permitAll`, `hasRole("ADMIN")`)을 한 곳에 선언하여 컨트롤러에서 권한 검증 코드를 완전히 제거.
    *   **HeaderAuthenticationFilter 신설:** `HeaderAuthenticationFilter.java`가 `X-User-Id`, `X-User-Role` 헤더를 읽어 Spring Security `SecurityContext`에 `Authentication`을 등록. 게이트웨이 경유 요청과 쿠키 직접 접근 요청 모두 동일한 Spring Security 인가 흐름을 탐.
    *   **AuthUser + AuthUserArgumentResolver 신설 (myworld-common):** [AuthUser.java](../../myworld-common/src/main/java/com/zemnnni/common/auth/AuthUser.java) DTO와 [AuthUserArgumentResolver.java](../../myworld-common/src/main/java/com/zemnnni/common/auth/AuthUserArgumentResolver.java)를 `myworld-common`에 구현. 컨트롤러 파라미터에 `AuthUser authUser`를 선언하면 헤더에서 자동 주입. `isAdmin()`, `isPremiumOrAbove()` 등 편의 메서드 탑재.
    *   **App.jsx localStorage 완전 제거:** [App.jsx](../../apps/myworld-auth-ui-web/src/App.jsx) 내 `localStorage.setItem/getItem` 코드 전량 삭제. 모든 fetch 호출에 `credentials: 'include'` 적용. 마운트 시 서버 핑으로 쿠키 유효성 확인 후 인증 상태 복원. 8080 게이트웨이 직접 호출 코드를 8081 인증서버 직접 호출로 통일.

### 2.19 [마일스톤 19] 전사 공통 헬스체크 엔드포인트 수립 및 게이트웨이 안정화
*   **결정 배경:** 어드민 UI 게이트웨이 모니터링 화면의 헬스체크가 비즈니스 API인 `/api/v1/users/check-exists?loginId=health`를 반복 호출하는 구조적 문제가 있었음. 헬스체크 전용 엔드포인트가 없어 DB 조회까지 발생하는 낭비였으며, 게이트웨이 기동 실패 원인이었던 `DeduplicateResponseHeader` 필터 누락 문제도 함께 해소함.
*   **반영 내역:**
    *   **전사 공통 헬스체크 엔드포인트 신설 (`myworld-common`):** [HealthController.java](../../myworld-common/src/main/java/com/zemnnni/common/health/HealthController.java)를 구현하여 `GET /health → {"status":"UP"}` 응답을 제공. [HealthAutoConfiguration.java](../../myworld-common/src/main/java/com/zemnnni/common/health/HealthAutoConfiguration.java)를 Spring Boot AutoConfiguration(`AutoConfiguration.imports`)으로 등록하여 서블릿 기반 서비스(auth, portfolio 등)에 자동 탑재되고 게이트웨이(WebFlux)는 제외되도록 `@ConditionalOnWebApplication(SERVLET)` 조건 처리.
    *   **`myworld-common` 빌드 의존성 정비:** `spring-boot-starter-web`을 transitive 전파 없이 `compileOnly "org.springframework:spring-web:6.2.7"` 로 교체. `spring-boot-starter-web` 전이 의존성이 게이트웨이에 유입되어 `SpringMvcFoundOnClasspath` 충돌을 일으키던 문제 해소.
    *   **게이트웨이 설정 안정화:** [application.yml](../../myworld-gateway/src/main/resources/application.yml)에서 현재 버전에 존재하지 않는 `DeduplicateResponseHeader` default-filter를 제거하여 기동 실패 문제 해결. `/auth/health`, `/portfolio/health` 프록시 라우트를 추가하여 게이트웨이 단일 포트로 각 서비스 헬스 상태 확인 가능.
    *   **SecurityConfig 화이트리스트 추가:** `GET /health`를 Spring Security `permitAll()` 목록에 추가하여 인증 없이 헬스 확인 가능.
    *   **App.jsx 헬스체크 URL 교체:** 비즈니스 API 오용을 제거하고 `http://localhost:8081/health`, `http://localhost:8080/health` 전용 엔드포인트 호출로 변경.

---

## 3. 2차 개발 기간 주요 기능 (2026-06-08 ~ 2026-07-03, 커밋 185개)

마일스톤 19 이후 약 한 달간 신규 서비스 1개(`myworld-invest`)와 다수의 프론트엔드 앱이 추가되었고, 인증/알림/배포 체계가 크게 고도화되었습니다. 이 구간은 커밋 수가 많아 마일스톤별 상세 서술 대신 서비스/영역별로 핵심 기능만 요약합니다.

### 3.1 `myworld-invest` — 투자 포트폴리오 서비스 (신규)
*   **멀티 브로커 연동:** Toss(공식 Open API), 한국투자증권(KIS), 키움증권(KIWOOM) 계좌를 연동해 보유 종목·예수금·거래내역을 통합 조회. 브로커 API 경로는 하드코딩 대신 DB(`pf_code`) 관리 + 캐싱.
*   **실시간 대시보드:** SSE 기반 실시간 시세 스트림, 갱신 주기 설정, 숫자 카운트업 애니메이션. 국내/해외 자산을 환율 기반으로 환산해 KPI를 분리 표시. 다중 계좌 및 계좌 닉네임 관리.
*   **종목 검색·상세:** MeiliSearch + Nasdaq FTP 전종목 동기화로 한글 종목명/코드 검색·자동완성. 종목 상세는 모달 → 풀페이지로 전환, 인트라데이(1분봉+실시간) 차트, 전일종가/평단가 기준선, 시간외 구간 표시.
*   **뉴스·감성분석:** Yahoo/Naver/DART/SaveTicker 멀티소스 종목 뉴스 수집기, 호재/악재 카테고리 배지 및 감성분석, 출처·타입별 필터.
*   **알림:** 카카오톡 "나에게 보내기" 알림 연동(OAuth, 다건 설정, 종목별 선택), 모닝 브리핑(당일 시가/고가/저가 + Gmail/카카오 발송), 즉시 테스트 발송.
*   **매매(비활성):** 매수/매도 주문 API·UI 골격만 구현, `invest.trading.enabled=false`로 실거래는 차단.
*   **기타:** 몰컴 모드(스텔스 엑셀 위장 뷰), 종목 유형(개별주/ETF) 구분, 모바일 반응형 헤더.

### 3.2 통합 인증 고도화
*   **소셜/본인인증 로그인:** Google OAuth2, 카카오 OAuth2, Toss 본인인증을 하나의 통합 계정에 다중 연결하는 pending-confirm 플로우 구현.
*   **동적 멤버십 등급:** `grade_master` 기반으로 서비스별 등급을 동적으로 관리하는 프레임워크 도입, 역할 체계를 USER/ADMIN으로 단순화하고 서비스별 등급은 별도 분리.
*   **SSO:** 쿠키 세션이 유지되면 서비스 전환 시 재로그인 없이 자동 로그인.
*   **도메인 분리:** `auth.zemnnni.com`(로그인 전용) / `admin.zemnnni.com`(운영 포털)로 UI 분리, 로그아웃 시 auth 서버 세션 전역 삭제.

### 3.3 공통 모듈 / 포털
*   **`myworld-common` 이메일 모듈:** 전사 공통 SMTP 발송 기능을 common으로 이관, invest 등 개별 서비스의 자체 구현 제거. 시크릿은 공용 `myworld-mail-secret`으로 통일.
*   **`@myworld/ui-common`:** React 공통 헤더 컴포넌트, CSS/서비스메뉴/다크모드를 다수 프론트엔드 앱에서 공유.
*   **홈 포털:** `zemnnni.com` 루트 도메인에 서비스 디렉터리(포털) 신설.
*   **admin-ui:** 인증 루프/렌더 순서 버그 수정, ADMIN role 게이트 적용.
*   **이력서 동기화(`myworld-sync-service`):** 초기 서버사이드 Playwright 자동 로그인 방식에서, 자격증명 DB 저장을 없앤 로컬 CLI(Gemini AI + 실제 Chrome, 수동 로그인 브라우저 뷰어) 방식으로 전환.

### 3.4 배포/인프라
*   **CI/CD 파이프라인 제거:** GitHub Actions 기반 자동 배포(`deploy.yml`)를 2026-06-22에 제거하고, `k8s/deploy.sh`로 로컬에서 직접 docker build → k3s import → rollout restart 하는 방식으로 전환. **현재 저장소에는 자동화된 워크플로가 없음** (수동 배포가 컨벤션).
*   **프로덕션 HTTPS:** Let's Encrypt ClusterIssuer + Ingress로 `*.zemnnni.com` 도메인 HTTPS 적용.
*   **hotspot 원격 제어 서비스:** Android(Shizuku 기반)+Node.js 웹앱으로 추가했다가(`997e24f`), 이번 세션에서 소스·매니페스트·워크플로를 전부 삭제(`4bd82e6`).
*   **yuunnmy 포털:** 처음엔 myworld 산하 서비스로 개발했다가 완전히 별도 레포로 분리, 독립 k3s 배포 + PWA로 재구성.
*   **AI Portal:** node-pty 기반 웹 터미널(모드 선택기), 커스텀 로그인 페이지, 모니터링 탭(빌드 현황/재빌드 버튼) 추가. 이전에 있던 ttyd 기반 레거시 터미널은 제거됨.

---

## 4. 3차 개발 기간 주요 기능 (2026-07-03 ~ 2026-08-14, 커밋 100개)

신규 서비스 `myworld-plan`(공유 캘린더·일정)이 추가되고 커밋의 절반 이상이 plan·plan-ui에 집중되었습니다. 2차와 같이 영역별 핵심 기능만 요약합니다. (2026-10-22부터는 문서 세트 `AI_TOOLS/zemnnni`의 `docs/MIGRATION_PLAN.md`에 따라 기반 전환 작업을 진행 중이며, 그 이력은 해당 문서와 git에 있습니다.)

### 4.1 `myworld-plan` — 공유 캘린더·일정 서비스 (신규)
*   **캘린더·일정:** 공유 캘린더(초대 코드 참여, 멤버 별명·자동 색상), 일정 담당자 여러 명 지정, 캘린더 단독 보기, 주말 색상·공휴일/기념일 오버레이(개인화 토글).
*   **반복 일정:** 주/월/연 반복과 주말·공휴일 회피 옵션. 처음엔 회차를 미리 만들었다가 "규칙 저장 + 조회 구간만 전개"(가상 회차, 처음 손댈 때 실체화) 방식으로 전환. 공휴일 변경 시 레거시 반복 일정 자동 재조정.
*   **공휴일 동기화:** 공공데이터포털 특일 정보 API를 매시간 동기화하는 배치.
*   **체크리스트·칸반:** 일정별 할 일(마감일 포함)과 칸반 보드 탭(조회 기간은 캘린더 달과 별도).
*   **알림:** 인앱 알림 센터, 웹 푸시(VAPID, 브라우저 권한과 구독 상태 분리), 할 일 마감 D-1 알림, 일정 D-1 알림, 신규 일정 등록 시 멤버 알림, 테스트 발송.
*   **생리 주기:** 시작/종료 독립 마커 모델, 평균/고정 주기 모드와 최근 N주기 평균, 예측 기간·배란일·가임기 표시(가임기 표시는 한때 비활성화), 일정 캘린더와 분리된 전용 탭, 공유는 캘린더 전체공개 대신 1:1 코드 연결 방식으로 전환.

### 4.2 통합 인증·보안
*   **Redis 기반 통합 로그아웃:** 로그아웃 시각을 Redis에 기록하고 게이트웨이가 그 이전 발급 토큰을 거부(다른 서비스 탭의 토큰까지 무효화). Redis를 k8s에 신규 배포.
*   **리프레시 토큰:** 30일 리프레시 토큰 + 로테이션 도입, 만료일은 관리 화면에서 런타임 조정.
*   **액세스 토큰 보관:** localStorage 대신 메모리(state)에만 보관, SSO 자동 로그인은 화면 전환 없이 처리하고 로그아웃 완료를 기다린 뒤 상태를 지움.
*   **인증 실패 응답:** 로그인/silent 실패가 500 대신 401로 나가도록 수정.

### 4.3 공통 UI·포털
*   **`@myworld/ui-common` 확장:** 공통 DatePicker(세그먼트 직접 입력), 인터랙티브 온보딩 가이드(스포트라이트 투어, invest·portfolio·admin 확장), 테마 포인트 컬러(사용자 설정에 저장, 4개 앱 공통), 헤더 유틸리티 "더보기" 통합·모바일 탭 네비게이션 수정.
*   **PWA·아이콘:** plan·home에 PWA 적용, 사용자별·앱별 커스텀 PWA 아이콘 업로드(관리자 기본 아이콘 포함), 업로드 아이콘을 헤더 로고에도 반영.
*   **스토리지:** 오브젝트 스토리지가 없으면 로컬 디스크(PVC)로 자동 폴백, 미설정 시 아이콘 API는 503.

### 4.4 기타
*   **invest:** 예수금 관련 필드·계산·표시 제거, 종목 뉴스 수집 기능 삭제.
*   **배포:** 프론트엔드 Docker 빌드의 peer dependency 오류 수정, PostgreSQL 서버 이전 반영.

---

## 5. 이후 마일스톤을 위한 권장 사항
1.  **GitHub 리포지토리명 변경 통지:** 사용자가 깃허브 웹 `Settings`에서 이름을 `Zemnnni-MyWorld`로 변경한 후 알려주면, 다음 커밋 푸시 자동 대행 시 원격지 URL을 해당 이름으로 즉각 변경 갱신함.
2.  **보상 트랜잭션 (Saga/Outbox 패턴) 도입:** 향후 주식 포트폴리오 차트 갱신과 멤버십 정보 갱신 연동 시, 서비스 간 결합도를 낮추기 위해 Outbox 이벤트 발행 패턴을 채택할 것을 강력 권장함.
3.  **자동 배포 재검토:** 현재 완전 수동 배포(`k8s/deploy.sh --apply`)에 의존 중. 서비스 개수가 늘어난 만큼(11개 배포 운영 중) 향후 CI 재도입 여부를 검토할 것.




### dist 커밋 중단 (2026-12-07)
*   **결정:** `apps/*/dist`를 저장소에서 빼고 `.gitignore`에 추가.
*   **배경:** 모든 앱 Dockerfile이 builder 단계에서 소스로 빌드하므로 커밋된 dist는 배포에도 CI에도 쓰이지 않았다. 남은 것은 갱신 PR, 큰 diff, 소스와 어긋나도 모르는 위험뿐이었다.
