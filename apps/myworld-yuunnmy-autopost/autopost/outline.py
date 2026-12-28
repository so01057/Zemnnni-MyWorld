"""에디터 본문의 컴포넌트 모양(종류, 문단 글자, 사진 수, 서식). 넣기 전후를 비교한다. 보고서에는 글자를 남기지 않는다."""

from __future__ import annotations

import re
from dataclasses import dataclass, field

# 인라인 서식 이름. 문단마다 그 서식이 걸린 글자 수(공백 빼고)를 센다. baseBold는 굵은 글자 가운데 굵게 태그(b·strong)나
# 인라인 font-weight 없이 에디터 스타일로 굵은 글자 수다(소제목 기본 굵기, T-40bn).
MARKS = ("bold", "italic", "underline", "strike", "color", "background", "baseBold")

# 글이 아닌 컴포넌트(사진·묶음 사진·구분선·장소). 글 줄과 서식을 셀 때 뺀다.
MEDIA_TYPES = ("image", "collage", "slide", "divider", "place")


@dataclass(frozen=True)
class Component:
    type: str
    paragraphs: tuple[str, ...] = ()
    images: int = 0
    formats: tuple[str, ...] = ()
    marks: tuple[dict[str, int], ...] = ()
    texts: tuple[str, ...] = ()

    def is_empty(self) -> bool:
        if self.images > 0 or self.type not in ("text", "other"):
            return False
        return all(not p.strip() for p in self.paragraphs)


@dataclass(frozen=True)
class Outline:
    components: tuple[Component, ...] = field(default_factory=tuple)

    @staticmethod
    def from_raw(raw) -> "Outline":
        items = []
        for item in raw or []:
            items.append(Component(
                type=str(item.get("type")),
                paragraphs=tuple(str(p) for p in item.get("paragraphs") or []),
                images=int(item.get("images") or 0),
                formats=tuple(str(f) for f in item.get("formats") or []),
                marks=tuple(_marks(m) for m in item.get("marks") or []),
                texts=tuple(str(t) for t in item.get("texts") or []),
            ))
        return Outline(tuple(items))

    def non_empty(self) -> list[Component]:
        return [c for c in self.components if not c.is_empty()]

    def count(self, kind: str) -> int:
        return sum(1 for c in self.components if c.type == kind)

    def loaded(self, kind: str) -> int:
        """그 종류 중 사진(img)이 실제로 든 컴포넌트 수. 올리는 중인 자리는 세지 않는다."""
        return sum(1 for c in self.components if c.type == kind and c.images > 0)

    def last_of(self, kind: str) -> Component | None:
        found = [c for c in self.components if c.type == kind]
        return found[-1] if found else None

    def image_total(self) -> int:
        """본문 전체 사진(img) 수. 묶음 사진을 넣다 낱장으로 들어갔어도 늘어난다."""
        return sum(c.images for c in self.components)

    def last_non_empty_type(self) -> str | None:
        items = self.non_empty()
        return items[-1].type if items else None

    def lines(self) -> list[str]:
        """글이 들어가는 컴포넌트의 줄을 순서대로. 사진·구분선·장소 안 글은 뺀다."""
        result = []
        for c in self.components:
            if c.type in MEDIA_TYPES:
                continue
            for paragraph in c.paragraphs:
                for line in paragraph.split("\n"):
                    trimmed = re.sub(r"\s+", " ", line).strip()
                    if trimmed:
                        result.append(trimmed)
        return result

    def formats_from(self, start: int) -> set[str]:
        found: set[str] = set()
        for c in self.components[max(0, start):]:
            found.update(c.formats)
        return found

    def trailing_marks(self, line_count: int) -> dict[str, int]:
        """끝에서부터 글이 든 문단을 줄 수가 line_count에 이를 때까지 모아 서식마다 글자 수를 더한다.
        글 블록은 문서 끝에 붙으므로 그 블록이 들어간 문단들이다. 문단 서식 수를 모르는 문단은 0으로 친다."""
        total = dict.fromkeys(MARKS, 0)
        lines = 0
        for c in reversed(self.components):
            if c.type in MEDIA_TYPES:
                continue
            for i in range(len(c.paragraphs) - 1, -1, -1):
                if lines >= line_count:
                    return total
                count = sum(1 for line in c.paragraphs[i].split("\n") if line.strip())
                if not count:
                    continue
                lines += count
                marks = c.marks[i] if i < len(c.marks) else {}
                for name in MARKS:
                    total[name] += marks.get(name, 0)
        return total

    def collapsed_types(self) -> list[str]:
        return collapse([c.type for c in self.non_empty()])


def _marks(raw) -> dict[str, int]:
    raw = raw if isinstance(raw, dict) else {}
    return {name: int(raw.get(name) or 0) for name in MARKS}


def collapse(types: list[str]) -> list[str]:
    """이어진 text는 하나로 접는다(에디터가 문단을 한 컴포넌트에 모으기도 해서)."""
    result: list[str] = []
    for t in types:
        if t == "text" and result and result[-1] == "text":
            continue
        result.append(t)
    return result
