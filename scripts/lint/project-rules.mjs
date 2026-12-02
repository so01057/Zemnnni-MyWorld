/*
 * myworld 전용 lint 규칙. 이 파일은 프로젝트가 직접 관리한다 (zstack sync 대상 아님).
 * 같은 지적이 두 번 나오면 여기에 규칙을 추가하고 CLAUDE.md 규칙 표에 올린다.
 */
export default function projectRules(ctx) {
  return [
    {
      id: 'jwt-verify-only-in-gateway',
      message: 'Only myworld-gateway verifies JWTs. Services read the user from the X-User-Id and X-User-Role headers the gateway injects (AuthUser, @RequestHeader). Tests may call JwtUtils.parseAndValidateToken.',
      check(push) {
        const files = ctx.files.filter(
          (p) => /\/src\/main\/.*\.java$/.test(p) && !p.startsWith('myworld-gateway/') && !p.endsWith('/util/JwtUtils.java'),
        );
        for (const f of files) {
          ctx.read(f).split('\n').forEach((text, idx) => {
            if (/JwtUtils\.parseAndValidateToken\s*\(/.test(text)) push(f, idx + 1);
          });
        }
      },
    },
    {
      id: 'web-use-common-datepicker',
      message: "No native <input type=\"date|datetime-local\">. Use import { DatePicker } from '@myworld/ui-common'.",
      check(push) {
        const files = ctx.files.filter(
          (p) => /^apps\/[^/]+\/src\/.*\.(jsx?|tsx?)$/.test(p) && !p.startsWith('apps/myworld-ui-common/'),
        );
        for (const f of files) {
          ctx.read(f).split('\n').forEach((text, idx) => {
            if (/type\s*=\s*["'{`]+(date|datetime-local)["'`}]/.test(text)) push(f, idx + 1);
          });
        }
      },
    },
    {
      id: 'java-no-lombok-data',
      message: 'No Lombok @Data. It adds setters to every field and equals/hashCode over all fields (breaks JPA entities and lazy loading). Use @Getter and named methods that change state, or a record for a DTO.',
      check(push) {
        for (const f of javaMain()) {
          ctx.read(f).split('\n').forEach((text, idx) => {
            if (/^\s*@(lombok\.)?Data\b/.test(text)) push(f, idx + 1);
          });
        }
      },
    },
    {
      id: 'java-no-empty-catch',
      message: 'No empty catch block. Handle the exception, rethrow it as a domain exception, or log it with the "[ClassName]" prefix and say why it is safe to continue.',
      check(push) {
        for (const f of javaAll()) {
          const src = ctx.read(f);
          for (const m of src.matchAll(/catch\s*\([^)]*\)\s*\{\s*\}/g)) push(f, src.slice(0, m.index).split('\n').length);
        }
      },
    },
    {
      id: 'java-layer-direction',
      message: 'Layers depend one way: controller → service → repository/entity. A repository, DAO, or entity never imports a controller or service, and a service never imports servlet or web-binding types (jakarta.servlet, org.springframework.web.bind.annotation). Pass plain values or domain objects down instead.',
      check(push) {
        for (const f of javaMain()) {
          const data = /\/(repository|dao|entity)\/[^/]+\.java$/.test(f);
          const service = /\/service\/[^/]+\.java$/.test(f);
          if (!data && !service) continue;
          ctx.read(f).split('\n').forEach((text, idx) => {
            if (data && /^import\s+com\.zemnnni\.[\w.]*\.(controller|service)\./.test(text)) push(f, idx + 1);
            if (service && /^import\s+(jakarta\.servlet\.|org\.springframework\.web\.bind\.annotation\.)/.test(text)) push(f, idx + 1);
          });
        }
      },
    },
  ];

  function javaAll() {
    return ctx.files.filter((p) => /^myworld-[^/]+\/src\/.*\.java$/.test(p));
  }

  function javaMain() {
    return ctx.files.filter((p) => /^myworld-[^/]+\/src\/main\/.*\.java$/.test(p));
  }
}
