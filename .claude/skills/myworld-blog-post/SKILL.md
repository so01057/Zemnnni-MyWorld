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

Posts are not committed to the repository. The worker that did the work leaves the post (frontmatter + body) as a comment on its PR: the first line is `<!-- myworld-blog-draft -->`, and below it one ```` ```markdown ```` block. Use a four-backtick fence (```` ````markdown ````) when the body has code blocks of its own. That comment is the draft that always stays.

- When the PR is merged, myworld-blog saves the draft to `/manage` as a DRAFT by itself, within about an hour (package `draftimport`, which reads the public GitHub API). Nobody registers it by hand, and it is never published on its own. Publishing is the owner's, in `/manage`.
- Only comments by the repository owner's account count (`author_association` `OWNER`). Post the comment with the `gh` signed in to this repository. A draft comment by anyone else is skipped.
- If a PR has several draft comments, the last one posted wins. Fix a draft before the merge by editing the comment. After the draft is saved, editing the comment changes nothing; the owner edits the post in `/manage`.
- A draft that fails the checks (unknown category, bad slug, missing block) is recorded with its reason in `bl_draft_import` and tried again only when the comment is edited. A post with the same slug or PR number that already exists is not created again.
- Fallback when the automatic save did not happen: in the owner's session, `node e2e/blog-draft.mjs --prod --pr <number>` (the owner logs in in the window it opens), or the owner pastes the comment into `/manage/posts/new`. Workers and the verifier never use `--prod`; to try a post, run `--local` against the local stack. Prepare once per checkout before the first script run: `cd e2e && npm ci && npx playwright install chromium` (`@playwright/test` is only in `e2e/package.json`).
- Pick the category and series from the `/manage` editor lists (`GET /api/v1/blog/admin/categories`, `GET /api/v1/blog/admin/series`). If the post needs a new category or series, ask the owner before the merge. Neither the service nor the script creates them.

```markdown
---
title: "제목: 무엇을 했고 무엇을 배웠나"
slug: kebab-case-slug
category: go-study            # a category code from the /manage editor list
tags: [go, http]
series: go-intro              # optional, a series code from the /manage editor list
seriesOrder: 1                # required with series
summary: "목록 카드와 상단 요약 박스에 나올 한두 문장"
pr: 31                        # optional, related PR number
---
```

No `date`: the publish date is set when the owner publishes. Categories today: `go-study` (Go syntax and tools), `work-log` (what a task did and why), `troubleshooting` (a problem and its fix), `architecture` (structure and decisions).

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
| `![caption](https://…/image.png)` | Image with caption and zoom | Screenshots, diagrams you drew. There is no upload: only absolute https addresses show |

Do not invent other directives. Neither the server nor the screen knows them, so they show up as plain text.

## Checklist

- [ ] Facts match the code and PR. File paths and names are real.
- [ ] No secrets, hostnames, IP addresses, personal data, or internal URLs that are not already public.
- [ ] One topic, readable on a phone: short paragraphs, headings, at least one diagram.
- [ ] Registered once with `--local`, or the server's 400 `errors` are fixed.
