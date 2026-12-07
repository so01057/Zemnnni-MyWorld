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
    {
      id: 'blog-post-frontmatter',
      message: 'Blog posts live at blog/posts/<YYYY>/<MM>/<slug>/index.md with frontmatter title, slug (= folder name), date (YYYY-MM-DD, same year/month as the path), and a category from blog/blog.config.json. series needs an integer seriesOrder, slugs are unique, and only the directives listed in blog/blog.config.json are allowed. See the myworld-blog-post skill.',
      check(push) {
        const posts = ctx.files.filter((p) => p.startsWith('blog/posts/'));
        if (!posts.length) return;
        const config = ctx.exists('blog/blog.config.json') ? JSON.parse(ctx.read('blog/blog.config.json')) : null;
        if (!config) {
          push(posts[0], 1, 'blog/blog.config.json is missing');
          return;
        }
        const categories = new Set(config.categories.map((c) => c.code));
        const series = new Set(config.series.map((s) => s.code));
        const directives = new Set(config.directives);
        const calloutTypes = new Set(config.calloutTypes);
        const slugs = new Map();
        for (const f of posts.filter((p) => p.endsWith('.md'))) {
          const path = f.match(/^blog\/posts\/(\d{4})\/(\d{2})\/([a-z0-9]+(?:-[a-z0-9]+)*)\/index\.md$/);
          if (!path) {
            push(f, 1, 'path must be blog/posts/<YYYY>/<MM>/<kebab-slug>/index.md');
            continue;
          }
          const text = ctx.read(f).replace(/\r\n/g, '\n');
          const fm = text.match(/^---\n([\s\S]*?)\n---\n/);
          if (!fm) {
            push(f, 1, 'missing frontmatter');
            continue;
          }
          const meta = blogFrontmatter(fm[1]);
          for (const key of ['title', 'slug', 'date', 'category']) {
            if (!meta[key]) push(f, 1, `frontmatter needs ${key}`);
          }
          if (meta.slug && meta.slug !== path[3]) push(f, 1, `slug "${meta.slug}" must equal the folder name "${path[3]}"`);
          if (meta.date && !new RegExp(`^${path[1]}-${path[2]}-[0-9]{2}$`).test(meta.date)) push(f, 1, `date ${meta.date} must be YYYY-MM-DD in ${path[1]}-${path[2]}`);
          if (meta.category && !categories.has(meta.category)) push(f, 1, `unknown category "${meta.category}"`);
          if (meta.series && !series.has(meta.series)) push(f, 1, `unknown series "${meta.series}"`);
          if (meta.series && !/^\d+$/.test(meta.seriesOrder || '')) push(f, 1, 'series needs an integer seriesOrder');
          if (meta.slug) {
            if (slugs.has(meta.slug)) push(f, 1, `slug "${meta.slug}" is also used by ${slugs.get(meta.slug)}`);
            slugs.set(meta.slug, f);
          }
          let inFence = false;
          text.split('\n').forEach((line, idx) => {
            if (/^\s*(```|~~~)/.test(line)) inFence = !inFence;
            if (inFence) return;
            const block = line.match(/^:{3,}([a-z-]+)(\{[^}]*\})?/);
            if (block && !directives.has(block[1])) push(f, idx + 1, `unknown directive ":::${block[1]}"`);
            if (block && block[1] === 'callout') {
              const type = (block[2] || '').match(/type=["']?([a-z-]+)/);
              if (!type || !calloutTypes.has(type[1])) push(f, idx + 1, 'callout needs type= one of ' + [...calloutTypes].join(', '));
            }
            for (const m of line.replace(/`[^`]*`/g, '').matchAll(/(?<![:\w]):([a-z]+)\[/g)) {
              if (!directives.has(m[1])) push(f, idx + 1, `unknown inline directive ":${m[1]}[...]"`);
            }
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

  function blogFrontmatter(block) {
    const meta = {};
    for (const line of block.split(/\r?\n/)) {
      const m = line.match(/^([A-Za-z]+):\s*(.*)$/);
      if (m) meta[m[1]] = m[2].trim().replace(/^["']|["']$/g, '');
    }
    return meta;
  }
}
