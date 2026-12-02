/* npm run build가 먼저 도는 lint 설정(Vite React 기본 구성). 배포 Dockerfile은 vite build만 쓴다 */
module.exports = {
  root: true,
  env: { browser: true, es2022: true },
  extends: [
    'eslint:recommended',
    'plugin:react/recommended',
    'plugin:react/jsx-runtime',
    'plugin:react-hooks/recommended',
  ],
  ignorePatterns: ['dist', '.eslintrc.cjs'],
  parserOptions: { ecmaVersion: 'latest', sourceType: 'module' },
  settings: { react: { version: '18.2' } },
  plugins: ['react-refresh'],
  rules: {
    'react/prop-types': 'off',
    'react-refresh/only-export-components': ['warn', { allowConstantExport: true }],
  },
  overrides: [
    { files: ['public/sw.js'], env: { browser: false, serviceworker: true } },
    { files: ['vite.config.js'], env: { node: true } },
  ],
};
