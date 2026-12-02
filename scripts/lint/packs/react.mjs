/*
 * zstack language pack: React and Vite lint rules for an npm-workspaces monorepo with apps under apps/.
 * Run through the zstack lint engine.
 * Projects keep a vendored copy at scripts/lint/packs/react.mjs. Do not edit the copy.
 * Update it with /zstack:sync, which compares VERSION below with the installed plugin.
 */
import { dirname } from 'node:path';

export const VERSION = '1.0.1';

export default function reactRules(ctx) {
  const viteApps = ctx.files
    .filter((f) => /^apps\/[^/]+\/package\.json$/.test(f))
    .map((f) => ({ dir: dirname(f), pkg: JSON.parse(ctx.read(f)) }))
    .filter(({ pkg }) => ({ ...pkg.dependencies, ...pkg.devDependencies }).vite);

  return [
    {
      id: 'docker-no-npx-vite',
      message: 'No `npx vite` in an app Dockerfile (it downloads the latest Vite at build time). Run `npm ci` from the app lockfile, then `npm run build`.',
      check(push) {
        for (const f of ctx.files.filter((p) => /^apps\/[^/]+\/Dockerfile$/.test(p))) {
          ctx.read(f).split('\n').forEach((text, idx) => {
            if (/\bnpx\s+vite\b/.test(text)) push(f, idx + 1);
          });
        }
      },
    },
    {
      id: 'web-workspace-registered',
      message: 'Every Vite app is listed in the root package.json `workspaces`.',
      check(push) {
        if (!ctx.exists('package.json')) return;
        const workspaces = JSON.parse(ctx.read('package.json')).workspaces ?? [];
        for (const { dir } of viteApps) if (!workspaces.includes(dir)) push(`${dir}/package.json`, 1);
      },
    },
    {
      id: 'web-pwa-files',
      message: 'Every Vite app ships public/manifest.json and public/sw.js. Copy them from an existing app and change the name, colors, and cache name.',
      check(push) {
        for (const { dir } of viteApps) {
          for (const file of ['public/manifest.json', 'public/sw.js']) {
            if (!ctx.exists(`${dir}/${file}`)) push(`${dir}/package.json`, 1, `${file} missing`);
          }
        }
      },
    },
  ];
}
