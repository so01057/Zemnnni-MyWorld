"""배포 zip 만들기. zip 안 경로는 어느 압축 도구로 풀어도 폴더가 맞도록 '/'로 나눈다.

쓰는 법: python make_zip.py <묶을 폴더> <zip 경로>  (zip 안 맨 위 폴더 이름은 묶을 폴더 이름)
"""

from __future__ import annotations

import sys
import zipfile
from pathlib import Path


def make_zip(folder: Path, zip_path: Path) -> list[str]:
    """folder를 그 이름의 맨 위 폴더 아래로 묶고, 넣은 이름 목록을 돌려준다."""
    folder = Path(folder)
    if not folder.is_dir():
        raise SystemExit(f"폴더가 없습니다: {folder}")
    names = []
    with zipfile.ZipFile(zip_path, "w", compression=zipfile.ZIP_DEFLATED) as zf:
        for path in sorted(folder.rglob("*")):
            name = "/".join((folder.name, *path.relative_to(folder).parts))
            if path.is_dir():
                name += "/"
            zf.write(path, name)
            names.append(name)
    bad = [n for n in names if "\\" in n]
    if bad:
        raise SystemExit(f"zip 안 경로에 '\\'가 있습니다: {bad[0]}")
    return names


def main(argv: list[str]) -> int:
    if len(argv) != 2:
        print(__doc__.strip(), file=sys.stderr)
        return 64
    names = make_zip(Path(argv[0]), Path(argv[1]))
    print(f"zip 항목 {len(names)}개")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
