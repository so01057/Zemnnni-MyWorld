/*
 * zstack language pack: Java and Spring lint rules. Run through the zstack lint engine.
 * Projects keep a vendored copy at scripts/lint/packs/spring.mjs. Do not edit the copy.
 * Update it with /zstack:sync, which compares VERSION below with the installed plugin.
 */
import { basename } from 'node:path';

export const VERSION = '1.0.1';

/*
 * One pass over a Java source: block comments blanked out (newlines kept) and the
 * line numbers of `//` comments. `//` inside strings, chars, and text blocks is not a comment.
 */
function scanJava(src, lineOf) {
  const out = src.split('');
  const lineComments = [];
  const blank = (from, to) => {
    for (let k = from; k < to; k++) if (out[k] !== '\n') out[k] = ' ';
  };
  let i = 0;
  while (i < src.length) {
    const c = src[i];
    const n = src[i + 1];
    if (c === '/' && n === '*') {
      const end = src.indexOf('*/', i + 2);
      const stop = end === -1 ? src.length : end + 2;
      blank(i, stop);
      i = stop;
    } else if (c === '/' && n === '/') {
      const end = src.indexOf('\n', i);
      const stop = end === -1 ? src.length : end;
      lineComments.push(lineOf(src, i));
      blank(i, stop);
      i = stop;
    } else if (src.startsWith('"""', i)) {
      const end = src.indexOf('"""', i + 3);
      i = end === -1 ? src.length : end + 3;
    } else if (c === '"' || c === "'") {
      i++;
      while (i < src.length && src[i] !== c && src[i] !== '\n') i += src[i] === '\\' ? 2 : 1;
      i++;
    } else {
      i++;
    }
  }
  return { code: out.join(''), lineComments };
}

export default function springRules(ctx) {
  const javaFiles = ctx.files.filter((f) => f.endsWith('.java'));
  const mainJava = javaFiles.filter((f) => f.includes('/src/main/'));
  const cache = new Map();
  const java = (f) => {
    if (!cache.has(f)) cache.set(f, scanJava(ctx.read(f), ctx.lineOf));
    return cache.get(f);
  };

  return [
    {
      id: 'java-no-line-comment',
      message: 'No `//` line comments in Java. Use a block comment `/* */`.',
      check(push) {
        for (const f of javaFiles) for (const line of java(f).lineComments) push(f, line);
      },
    },
    {
      id: 'java-no-required-args-constructor',
      message: 'No Lombok @RequiredArgsConstructor. Write the constructor by hand.',
      check(push) {
        for (const f of javaFiles) {
          const { code } = java(f);
          for (const m of code.matchAll(/\bRequiredArgsConstructor\b/g)) push(f, ctx.lineOf(code, m.index));
        }
      },
    },
    {
      id: 'java-no-autowired-in-main',
      message: 'No @Autowired in src/main. Use constructor injection.',
      check(push) {
        for (const f of mainJava) {
          const { code } = java(f);
          for (const m of code.matchAll(/@(?:[\w.]+\.)?Autowired\b/g)) push(f, ctx.lineOf(code, m.index));
        }
      },
    },
    {
      id: 'java-log-class-prefix',
      message: 'Log messages start with "[ClassName] ". Example: log.info("[AuthService] 로그인 성공 - {}", id)',
      check(push) {
        for (const f of mainJava) {
          const { code } = java(f);
          const expected = `[${basename(f, '.java')}]`;
          for (const m of code.matchAll(/\blog\.(?:trace|debug|info|warn|error)\(\s*"((?:[^"\\\n]|\\.)*)"/g)) {
            if (!m[1].startsWith(expected)) push(f, ctx.lineOf(code, m.index), `"${m[1].slice(0, 40)}" must start with ${expected}`);
          }
        }
      },
    },
    {
      id: 'java-controller-no-dao',
      message: 'A controller never uses a DAO directly (Controller → Service → DAO). Move the logic into a service.',
      check(push) {
        for (const f of javaFiles.filter((p) => /\/controller\//.test(p))) {
          const { code } = java(f);
          for (const m of code.matchAll(/^import\s+[\w.]+\.\w+Dao\s*;/gm)) push(f, ctx.lineOf(code, m.index));
        }
      },
    },
    {
      id: 'sql-no-boolean',
      message: "No BOOLEAN columns. Use VARCHAR(1) holding uppercase 'Y' or 'N'.",
      check(push) {
        for (const f of ctx.files.filter((p) => p.endsWith('.sql'))) {
          ctx.read(f).split('\n').forEach((text, idx) => {
            if (/\bBOOLEAN\b/i.test(text.replace(/--.*$/, ''))) push(f, idx + 1);
          });
        }
      },
    },
  ];
}
