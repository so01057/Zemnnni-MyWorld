/*
 * 웹앱 전체(apps/, 공통 UI 포함)의 훅 순서 검사. bash scripts/verify.sh lint 가 scripts/lint-hooks.mjs 로 돌린다.
 * 규칙은 react-hooks/rules-of-hooks 하나다. 이른 return 뒤나 조건 안에서 훅을 부르면 화면이 바뀌는 순간 React 가 예외를 던져 빈 화면이 된다.
 * 다른 규칙(exhaustive-deps 등)은 켜지 않고, 예외 목록도 두지 않는다. lint-hooks.mjs 는 eslint-disable 주석도 듣지 않는다.
 * 훅이 아닌 함수의 이름은 use 로 시작하지 않는다(규칙이 이름으로 훅을 가린다).
 */
import reactHooks from 'eslint-plugin-react-hooks';

export default [
  { ignores: ['apps/*/dist/**'] },
  {
    files: ['apps/**/*.{js,jsx,mjs,cjs}'],
    languageOptions: { ecmaVersion: 'latest', sourceType: 'module', parserOptions: { ecmaFeatures: { jsx: true } } },
    plugins: { 'react-hooks': reactHooks },
    rules: { 'react-hooks/rules-of-hooks': 'error' },
  },
];
