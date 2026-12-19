"""에디터 본문의 컴포넌트 모양(종류, 문단 글자, 사진 수, 서식). 넣기 전후를 비교한다. 보고서에는 글자를 남기지 않는다."""

from __future__ import annotations

import re
from dataclasses import dataclass, field


@dataclass(frozen=True)
class Component:
    type: str
    paragraphs: tuple[str, ...] = ()
    images: int = 0
    formats: tuple[str, ...] = ()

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
            ))
        return Outline(tuple(items))

    def non_empty(self) -> list[Component]:
        return [c for c in self.components if not c.is_empty()]

    def count(self, kind: str) -> int:
        return sum(1 for c in self.components if c.type == kind)

    def loaded(self, kind: str) -> int:
        """그 종류 중 사진(img)이 실제로 든 컴포넌트 수. 올리는 중인 자리는 세지 않는다."""
        return sum(1 for c in self.components if c.type == kind and c.images > 0)

    def last_non_empty_type(self) -> str | None:
        items = self.non_empty()
        return items[-1].type if items else None

    def lines(self) -> list[str]:
        """글이 들어가는 컴포넌트의 줄을 순서대로. 사진·구분선·장소 안 글은 뺀다."""
        result = []
        for c in self.components:
            if c.type in ("image", "divider", "place"):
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

    def collapsed_types(self) -> list[str]:
        return collapse([c.type for c in self.non_empty()])


def collapse(types: list[str]) -> list[str]:
    """이어진 text는 하나로 접는다(에디터가 문단을 한 컴포넌트에 모으기도 해서)."""
    result: list[str] = []
    for t in types:
        if t == "text" and result and result[-1] == "text":
            continue
        result.append(t)
    return result
