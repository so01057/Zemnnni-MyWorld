/* ==========================================================================
   [myworld-portfolio] 기술 스택 초기 마스터 데이터 삽입 초기화 컴포넌트 (TechStackInitializer.java)
   ========================================================================== */

package com.zemnnni.portfolio.domain.techstack.initializer;

import com.zemnnni.portfolio.domain.techstack.entity.TechStack;
import com.zemnnni.portfolio.domain.techstack.repository.TechStackRepository;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.common.util.YnUtils;
import lombok.extern.slf4j.Slf4j;
import org.springframework.boot.ApplicationArguments;
import org.springframework.boot.ApplicationRunner;
import org.springframework.stereotype.Component;
import org.springframework.transaction.annotation.Transactional;

import java.util.List;

/**
 * [TechStackInitializer] 애플리케이션 기동 시점에 기술 스택 초기 마스터 데이터를 삽입합니다.
 *
 * <p>DB에 기술 스택 데이터가 이미 존재하면 재삽입 없이 건너뜁니다.</p>
 *
 * @author jaemin.shin 스타일 연동 모듈
 * @since 2026-06-10
 */
@Slf4j
@Component
public class TechStackInitializer implements ApplicationRunner {

    private final TechStackRepository techStackRepository;

    /* 수동 생성자 주입 표준 준수 */
    public TechStackInitializer(TechStackRepository techStackRepository) {
        this.techStackRepository = techStackRepository;
    }

    @Override
    @Transactional
    public void run(ApplicationArguments args) {
        if (techStackRepository.count() > 0) {
            log.info("[TechStackInitializer] 기술 스택 초기 데이터 이미 존재. 건너뜁니다.");
            return;
        }

        final List<TechStack> stacks = List.of(
            /* Frontend */
            build("react",            "React",              "Frontend"),
            build("vue",              "Vue.js",             "Frontend"),
            build("nextjs",           "Next.js",            "Frontend"),
            build("angular",          "Angular",            "Frontend"),
            build("typescript",       "TypeScript",         "Frontend"),
            build("javascript",       "JavaScript",         "Frontend"),
            build("html-css",         "HTML/CSS",           "Frontend"),
            build("tailwindcss",      "Tailwind CSS",       "Frontend"),
            build("vite",             "Vite",               "Frontend"),
            build("svelte",           "Svelte",             "Frontend"),
            /* Backend */
            build("spring-boot",      "Spring Boot",        "Backend"),
            build("nodejs",           "Node.js",            "Backend"),
            build("express",          "Express",            "Backend"),
            build("nestjs",           "NestJS",             "Backend"),
            build("fastapi",          "FastAPI",            "Backend"),
            build("django",           "Django",             "Backend"),
            build("flask",            "Flask",              "Backend"),
            build("java",             "Java",               "Backend"),
            build("kotlin",           "Kotlin",             "Backend"),
            build("python",           "Python",             "Backend"),
            build("go",               "Go",                 "Backend"),
            build("rust",             "Rust",               "Backend"),
            build("graphql",          "GraphQL",            "Backend"),
            build("grpc",             "gRPC",               "Backend"),
            /* Database */
            build("postgresql",       "PostgreSQL",         "Database"),
            build("mysql",            "MySQL",              "Database"),
            build("mariadb",          "MariaDB",            "Database"),
            build("mongodb",          "MongoDB",            "Database"),
            build("redis",            "Redis",              "Database"),
            build("oracle",           "Oracle",             "Database"),
            build("elasticsearch",    "Elasticsearch",      "Database"),
            build("sqlite",           "SQLite",             "Database"),
            /* DevOps */
            build("docker",           "Docker",             "DevOps"),
            build("kubernetes",       "Kubernetes",         "DevOps"),
            build("jenkins",          "Jenkins",            "DevOps"),
            build("github-actions",   "GitHub Actions",     "DevOps"),
            build("aws",              "AWS",                "DevOps"),
            build("azure",            "Azure",              "DevOps"),
            build("gcp",              "GCP",                "DevOps"),
            build("terraform",        "Terraform",          "DevOps"),
            build("nginx",            "Nginx",              "DevOps"),
            build("linux",            "Linux",              "DevOps"),
            /* Tool */
            build("git",              "Git",                "Tool"),
            build("kafka",            "Kafka",              "Tool"),
            build("rabbitmq",         "RabbitMQ",           "Tool"),
            build("jira",             "Jira",               "Tool"),
            build("figma",            "Figma",              "Tool"),
            /* Mobile */
            build("react-native",     "React Native",       "Mobile"),
            build("flutter",          "Flutter",            "Mobile"),
            build("swift",            "Swift (iOS)",        "Mobile"),
            build("android-kotlin",   "Android (Kotlin)",   "Mobile")
        );

        techStackRepository.saveAll(stacks);
        log.info("[TechStackInitializer] 기술 스택 초기 마스터 데이터 {}건 삽입 완료.", stacks.size());
    }

    /* 기술 스택 엔티티 생성 헬퍼 */
    private TechStack build(final String code, final String name, final String category) {
        return TechStack.builder()
                .id(UlidUtils.generate())
                .code(code)
                .name(name)
                .category(category)
                .useYn(YnUtils.Y)
                .build();
    }
}
