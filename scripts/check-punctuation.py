#!/usr/bin/env python3
"""Fails when a typographic character CLAUDE.md forbids is in the tree.

Rule 6 of CLAUDE.md: no em dash, en dash, ellipsis character or curly quote in
code, comments, docs or UI copy. Two commits stripped them by hand and they
came back, 44 of them in the front end alone, so the rule is now checked. A raw
NUL byte is refused too: it made grep treat a source file as binary, which is
how a file escaped every check written as a grep.
"""

import pathlib
import sys

FORBIDDEN = {
    chr(0x2014): "em dash",
    chr(0x2013): "en dash",
    chr(0x2026): "ellipsis",
    chr(0x2018): "curly quote",
    chr(0x2019): "curly quote",
    chr(0x201C): "curly quote",
    chr(0x201D): "curly quote",
    chr(0): "NUL byte",
}
ROOTS = [
    "backend",
    "frontend/src",
    "frontend/public",
    "docs",
    ".github",
    "mongo-init",
    "scripts",
]
FILES = [
    "CLAUDE.md",
    "README.md",
    "BACKLOG.md",
    ".env.example",
    "docker-compose.yml",
    "Makefile",
]
SUFFIXES = {
    ".go",
    ".js",
    ".css",
    ".html",
    ".md",
    ".yml",
    ".yaml",
    ".json",
    ".sh",
    ".py",
    ".txt",
    ".xml",
}
SKIP = {"node_modules", "build", ".git"}


def candidates():
    for root in ROOTS:
        base = pathlib.Path(root)
        if not base.exists():
            continue
        for p in base.rglob("*"):
            if p.is_file() and p.suffix in SUFFIXES and not SKIP.intersection(p.parts):
                yield p
    for f in FILES:
        if pathlib.Path(f).is_file():
            yield pathlib.Path(f)


def main():
    found = 0
    for path in candidates():
        text = path.read_text(encoding="utf-8", errors="replace")
        for lineno, line in enumerate(text.splitlines(), 1):
            for char, name in FORBIDDEN.items():
                if char in line:
                    found += 1
                    print(f"{path}:{lineno}: {name}: {line.strip()[:100]}")
    if found:
        print(
            f"\n{found} forbidden character(s). Use plain ASCII punctuation (CLAUDE.md, rule 6)."
        )
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
