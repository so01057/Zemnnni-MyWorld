# 이메일 발송 가이드 (전사 공통)

> `myworld-common` 에 통합된 Gmail SMTP 기반 이메일 발송 기능 사용법. 새 서비스에서 메일 발송이 필요할 때 이 문서를 참고해서 그대로 가져다 쓴다.

---

## 1. 구조

```
myworld-common
  └── com.zemnnni.common.mail
        ├── MailAutoConfiguration   ← spring-boot-starter-mail 이 클래스패스에 있고
        │                              spring.mail.host 가 설정된 서비스에서 자동 활성화
        ├── MailProperties          ← myworld.mail.from (발신자 주소)
        └── EmailNotificationService ← send(to, subject, htmlBody)
```

- `JavaMailSender` 빈은 Spring Boot 표준 `MailSenderAutoConfiguration` 이 `spring.mail.*` 값으로 자동 생성한다. `myworld-common` 이 직접 만들지 않는다.
- `EmailNotificationService` 는 `myworld-common` 이 `@ConditionalOnClass(JavaMailSender.class)` + `@ConditionalOnProperty(spring.mail.host)` 조건으로 자동 등록한다. 서비스 코드에서 별도 `@Bean` 등록이 필요 없다.

## 2. 새 서비스에서 사용하는 방법

### 2.1 의존성 추가 (`{서비스}/build.gradle`)

```groovy
dependencies {
    implementation project(':myworld-common')
    implementation 'org.springframework.boot:spring-boot-starter-mail'
}
```

### 2.2 `application.yml` 설정

```yaml
spring:
  mail:
    host:     ${MAIL_HOST:smtp.gmail.com}
    port:     ${MAIL_PORT:587}
    username: ${MAIL_USERNAME:}
    password: ${MAIL_PASSWORD:}
    properties:
      mail.smtp.auth: true
      mail.smtp.starttls.enable: true

myworld:
  mail:
    from: ${MAIL_FROM:noreply@zemnnni.com}
```

### 2.3 코드에서 주입받아 사용

```java
/* 생성자 주입 */
public MyService(EmailNotificationService emailNotificationService) {
    this.emailNotificationService = emailNotificationService;
}

/* 발송 */
emailNotificationService.send(user.getEmail(), "제목", "<b>HTML 본문</b>");
```

- 발송 실패는 예외를 던지지 않고 내부에서 로그(`[EmailNotificationService]`)만 남긴다. 발송 결과를 반드시 확인해야 하는 흐름이면 별도 재시도/알림 로직을 호출부에서 구현한다.

## 3. SMTP 계정 (Gmail)

전사 공용 발신 계정으로 통일한다. 서비스별로 별도 Gmail 계정을 만들지 않는다.

| 항목 | 값 |
|---|---|
| 계정 | 발신 전용 Gmail 계정 (주소는 `myworld-mail-secret`의 `MAIL_USERNAME`) |
| SMTP Host | `smtp.gmail.com` |
| SMTP Port | `587` (STARTTLS) |
| 앱 비밀번호 | Google 계정 → 2단계 인증 → 앱 비밀번호 에서 발급 (Gmail 로그인 비밀번호가 아님) |

계정 자체를 바꾸거나 앱 비밀번호를 재발급하면 `myworld-mail-secret` 값만 갱신하면 되고, 이 계정을 참조하는 모든 서비스에 동시 반영된다.

## 4. K8s 시크릿

모든 서비스가 아래 공용 시크릿을 공유한다. 서비스별로 별도 메일 시크릿을 새로 만들지 않는다.

```
Secret: myworld-mail-secret (namespace: myworld)
  MAIL_USERNAME  - Gmail 계정
  MAIL_PASSWORD  - Gmail 앱 비밀번호 (공백 제거)
  MAIL_FROM      - 발신자로 표시될 주소 (보통 MAIL_USERNAME 과 동일)
```

템플릿은 `k8s/01-secrets.example.yaml` 에 있다. 실제 값은 git에 커밋하지 않고, git이 무시하는 `k8s/01-secrets.local.yaml` 에 두거나 클러스터에 직접 적용한다.

### 4.1 시크릿 생성/갱신

```bash
kubectl create secret generic myworld-mail-secret -n myworld \
  --from-literal=MAIL_USERNAME='<발신 Gmail 주소>' \
  --from-literal=MAIL_PASSWORD='<앱비밀번호-공백제거>' \
  --from-literal=MAIL_FROM='<발신 Gmail 주소>' \
  --dry-run=client -o yaml | kubectl apply -f -
```

### 4.2 새 서비스 배포 매니페스트에 추가

```yaml
- name: MAIL_HOST
  value: "smtp.gmail.com"
- name: MAIL_PORT
  value: "587"
- name: MAIL_USERNAME
  valueFrom:
    secretKeyRef:
      name: myworld-mail-secret
      key: MAIL_USERNAME
- name: MAIL_PASSWORD
  valueFrom:
    secretKeyRef:
      name: myworld-mail-secret
      key: MAIL_PASSWORD
- name: MAIL_FROM
  valueFrom:
    secretKeyRef:
      name: myworld-mail-secret
      key: MAIL_FROM
```

### 4.3 시크릿 값 변경 후 주의사항

K8s Secret 값을 갱신해도 이미 떠 있는 Pod 의 환경변수는 바뀌지 않는다. 반드시 재배포/재시작이 필요하다.

```bash
kubectl rollout restart deployment/{서비스명} -n myworld
```

## 5. 현재 적용 현황

- `myworld-invest` : `MorningBriefScheduler` 가 모닝 브리핑 알림 발송에 사용 중 (기존 자체 구현을 `myworld-common` 으로 이전, 2026-07-01)
- 그 외 서비스(`myworld-auth`, `myworld-portfolio`) : 아직 메일 발송 기능 없음. 필요 시 위 2번 절차대로 의존성/설정만 추가하면 바로 사용 가능.
