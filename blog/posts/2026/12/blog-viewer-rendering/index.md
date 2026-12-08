---
title: "Markdown 하나로 읽기 좋은 화면 만들기: 블로그 뷰어의 렌더링 구조"
slug: blog-viewer-rendering
date: 2026-12-08
category: work-log
tags: [react, markdown, remark, mermaid, vite, pwa]
summary: "글은 평범한 .md 파일인데 화면에서는 콜아웃, 탭, 흐름도로 보인다. remark 지시문을 React 컴포넌트로 바꾸는 방법과 무거운 렌더러를 필요할 때만 불러오는 방법을 정리했다."
---

이 블로그의 글은 저장소의 `index.md` 파일이다. 사람이 GitHub에서 열어도 읽히고, LLM이 읽어도 읽혀야 한다. 그러면서 화면에서는 일반 Markdown보다 읽기 좋아야 한다. 이 세 가지를 같이 맞춘 방법을 적는다.

## 렌더링 파이프라인

```mermaid
flowchart LR
    md[index.md 원본] --> remark[remark<br/>GFM + 지시문 파싱]
    remark --> mine[remarkMyworldDirectives<br/>지시문 → md-* 태그]
    mine --> rehype[rehype<br/>제목 앵커 + 코드 강조]
    rehype --> react[react-markdown<br/>md-* 태그 → 컴포넌트]
```

`react-markdown`은 Markdown을 두 단계 나무(mdast → hast)로 바꾼 뒤 React 요소로 만든다. 각 단계에 플러그인을 끼울 수 있다.

- **remark 단계 (Markdown 나무)**: `remark-gfm`이 표와 체크리스트를, `remark-directive`가 `:::callout` 같은 지시문을 읽는다.
- **rehype 단계 (HTML 나무)**: `rehype-slug`가 제목에 `id`를 달고, `rehype-highlight`가 코드에 색을 입힌다.
- **마지막**: `components` 맵이 태그 이름을 React 컴포넌트로 바꾼다.

## 지시문을 컴포넌트로

`remark-directive`는 지시문을 읽기만 한다. 화면에 무엇으로 그릴지는 정하지 않는다. 그래서 작은 플러그인을 하나 만들었다.

```js
visit(tree, (node) => {
  if (node.type !== 'containerDirective') return;
  node.data = { hName: `md-${node.name}`, hProperties: node.attributes };
});
```

`hName`은 "HTML로 바꿀 때 이 태그 이름을 써라"라는 표시다. `:::callout{type=warn}`은 `<md-callout type="warn">`이 되고, `components` 맵에서 `'md-callout': Callout`으로 이어진다.

:::callout{type=tip}
`md-` 접두사를 붙인 이유: `tab`, `steps` 같은 이름은 나중에 진짜 HTML 태그와 겹칠 수 있다. 하이픈이 있는 이름은 HTML 표준이 사용자 정의 요소로 남겨 둔 형식이라 겹치지 않는다.
:::

모르는 지시문은 원래 글자로 되돌린다. 본문에 `시각 12:30`처럼 콜론이 들어가면 `remark-directive`가 `:30`을 지시문으로 읽을 수 있는데, 그냥 지우면 글자가 사라진다.

## 탭은 자식의 속성을 읽는다

```md
::::tabs
:::tab{label="Spring"}
...
:::
:::tab{label="Go"}
...
:::
::::
```

`Tabs` 컴포넌트는 `children`을 돌면서 각 자식의 `props.label`을 버튼 이름으로 쓴다. React에서 자식 요소의 속성을 읽는 것은 흔한 방법은 아니지만, 이 경우에는 구조가 Markdown에 이미 정해져 있어서 단순하다.

## 무거운 것은 나중에 불러온다

처음 빌드했을 때 첫 화면 JS가 539KB였다. 목록만 보는 사람도 Markdown 렌더러와 코드 강조 언어 묶음을 받고 있었다.

:::steps
1. **흐름도(mermaid)**: `import('mermaid')`로 흐름도가 있는 글을 열 때만 받는다. 이미 따로 떨어져 있었다.
2. **본문 렌더러**: `React.lazy(() => import('./Markdown.jsx'))`로 글 화면에서만 받는다.
3. **결과**: 첫 화면 JS가 159KB(gzip 52KB)로 줄었다. 본문 렌더러(380KB)는 글을 열 때 받는다.
:::

## 서버가 계산하고 화면은 그린다

목차, 날짜 문구(`2026년 12월 8일`), 읽는 시간은 Go 서버가 계산해서 준다. 화면은 받은 값을 그리기만 한다. 목차 앵커는 서버가 `github-slugger`와 같은 규칙으로 만들어서, 화면의 `rehype-slug`가 단 `id`와 맞는다. 화면이 하는 계산은 "지금 읽고 있는 제목" 강조 하나다(`IntersectionObserver`).

## 백엔드 없이 화면 확인하기

이번에는 로컬 PC에서 Docker가 뜨지 않아 Go 서버를 DB와 함께 띄울 수 없었다. 대신 Playwright의 `page.route`로 `/api/v1/blog/**` 응답을 가로채서, 실제 글 파일로 만든 데이터를 돌려줬다.

```js
await page.route('**/api/v1/blog/**', (route) =>
  route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data }) }));
```

화면이 쓰는 응답 형식(`{success, data}`)이 Java 서비스와 같아서, 테스트 데이터도 같은 모양으로 만들면 된다. 라이트, 다크, 휴대폰 폭으로 찍어 보고 두 가지를 고쳤다. 휴대폰에서 태그 상자가 목록 위를 가리던 것, 그리고 흐름도가 너무 작게 줄어들던 것이다.

## 정리

| 하고 싶은 것 | 방법 |
|---|---|
| 원본은 평범한 md | `remark-directive` 문법(`:::이름{속성}`)은 다른 뷰어에서도 글자로 읽힌다 |
| 화면에서는 컴포넌트 | 플러그인이 `hName`으로 `md-*` 태그를 달고, `components` 맵이 이어 준다 |
| LLM용 순수 md | 서버(`content.Plain`)가 같은 지시문을 인용문과 소제목으로 푼다 |
| 첫 화면은 가볍게 | mermaid와 본문 렌더러를 `import()`로 나눈다 |
