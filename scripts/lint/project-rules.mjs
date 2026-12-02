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
  ];
}
