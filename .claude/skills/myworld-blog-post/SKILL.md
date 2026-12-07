---
name: myworld-blog-post
description: Write a myworld dev blog post about what a task taught (Go, Spring vs Go, decisions, fixes). Use when opening a PR or finishing a long task, and when the user asks to write up something as a blog post.
---

# myworld blog post

The owner is new to Go and studies from these posts. Posts are public, written by the agent, and read by people (rich viewer) and by LLMs (plain markdown the service derives). Design: [`docs/explanation/blog-service-design.md`](../../../docs/explanation/blog-service-design.md).

## When

- Opening a PR, or finishing a long task. One post per topic, not one per PR if the PR has no lesson.
- Skip trivial fixes, renames, and dependency bumps.
- Write it in Korean, like the other human docs.

## Where

`blog/posts/<YYYY>/<MM>/<slug>/index.md`, images next to it (`./flow.png`). Put the post in the same PR as the work. `blog-post-frontmatter` lint checks the path, frontmatter, and directives.

```markdown
---
title: "제목: 무엇을 했고 무엇을 배웠나"
slug: kebab-case-slug
date: 2026-12-08
category: go-study            # blog/blog.config.json categories
tags: [go, http]
series: go-intro              # optional, blog/blog.config.json series
seriesOrder: 1                # required with series
summary: "목록 카드와 상단 요약 박스에 나올 한두 문장"
pr: 31                        # optional, related PR number
---
```

Categories: `go-study` (Go syntax and tools), `work-log` (what a task did and why), `troubleshooting` (a problem and its fix), `architecture` (structure and decisions). Add a category or series to `blog/blog.config.json` first.

## Shape

1. Open with the summary in plain words: what the reader learns.
2. Short paragraphs (two to four sentences). A heading every few paragraphs. Tables for comparisons.
3. At least one Mermaid diagram (```` ```mermaid ````) for the flow.
4. For Go, show the Java or Spring equivalent next to it. The owner knows Spring well.
5. End with "정리" (three bullets at most) and, if useful, what to read next.

## Components

Only these. Each has a plain-markdown fallback, so the LLM copy stays readable.

| Write | Shows | Use for |
|---|---|---|
| `:::callout{type=note}` … `:::` | Colored box. Types: `note`, `tip`, `warn`, `danger`, `java-vs-go` | One point the reader must not miss |
| `::::tabs` / `:::tab{label="Java"}` … `:::` / `::::` | Tabs | The same code in Java and Go |
| `:::compare` + a table + `:::` | Comparison cards | Options side by side |
| `:badge[Go 1.25]{tone=info}` | Small badge | Versions, status |
| `:::steps` + a numbered list + `:::` | Vertical steps | A procedure |
| `![caption](./image.png)` | Image with caption and zoom | Screenshots, diagrams you drew |

Do not invent other directives. Lint rejects them.

## Checklist

- [ ] Facts match the code and PR. File paths and names are real.
- [ ] No secrets, hostnames, IP addresses, personal data, or internal URLs that are not already public.
- [ ] One topic, readable on a phone: short paragraphs, headings, at least one diagram.
- [ ] `npm run verify:lint` passes.
