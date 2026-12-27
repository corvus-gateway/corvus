"""Check that English, Korean and Chinese docs have the same pages and nav order.

The docs site assumes website/en/, website/ko/ and website/zh/ contain the same pages (the
language switcher and hreflang tags link to the same path in all languages).
Run by website/build.sh before the MkDocs builds so a missing translation or
diverged nav fails early with a clear message. Standard library only.
"""

from __future__ import annotations

import os
import re
import sys

WEBSITE = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
NAV_PAGE_RE = re.compile(r":\s*([A-Za-z0-9_./-]+\.md)\s*(?:#.*)?$")


def list_markdown_pages(lang_dir: str) -> set[str]:
    """Return relative POSIX paths of all .md files under lang_dir."""
    found: set[str] = set()
    for root, _dirs, files in os.walk(lang_dir):
        for name in files:
            if name.endswith(".md"):
                rel = os.path.relpath(os.path.join(root, name), lang_dir).replace(os.sep, "/")
                found.add(rel)
    return found


def extract_nav_pages(config_path: str) -> list[str]:
    """Extract *.md page paths in order from the nav: block as plain text.

    Avoids yaml.safe_load because mkdocs.yml uses !!python/name: tags.
    """
    pages: list[str] = []
    in_nav = False
    with open(config_path, encoding="utf-8") as f:
        for raw_line in f:
            line = raw_line.rstrip("\r\n")
            if not in_nav:
                if line.startswith("nav:"):
                    in_nav = True
                continue
            # Stop if another top-level YAML key starts after nav:.
            if line and not line[0].isspace() and not line.lstrip().startswith("#"):
                break
            stripped = line.lstrip()
            if not stripped or stripped.startswith("#"):
                continue
            m = NAV_PAGE_RE.search(line)
            if m:
                pages.append(m.group(1))
    return pages


def main() -> int:
    en_dir = os.path.join(WEBSITE, "en")
    ko_dir = os.path.join(WEBSITE, "ko")
    en_cfg = os.path.join(WEBSITE, "mkdocs.yml")
    ko_cfg = os.path.join(WEBSITE, "mkdocs.ko.yml")

    errors: list[str] = []

    en_pages = list_markdown_pages(en_dir)
    ko_pages = list_markdown_pages(ko_dir)

    missing_in_ko = sorted(en_pages - ko_pages)
    missing_in_en = sorted(ko_pages - en_pages)

    if missing_in_ko:
        errors.append("Pages present in website/en/ but missing from website/ko/:")
        for p in missing_in_ko:
            errors.append(f"  - {p}")

    if missing_in_en:
        errors.append("Pages present in website/ko/ but missing from website/en/:")
        for p in missing_in_en:
            errors.append(f"  - {p}")

    en_nav = extract_nav_pages(en_cfg)
    ko_nav = extract_nav_pages(ko_cfg)

    en_nav_set = set(en_nav)
    ko_nav_set = set(ko_nav)

    nav_missing_in_ko = [p for p in en_nav if p not in ko_nav_set]
    nav_missing_in_en = [p for p in ko_nav if p not in en_nav_set]

    if nav_missing_in_ko:
        errors.append("Pages in the nav of website/mkdocs.yml but not of website/mkdocs.ko.yml:")
        for p in nav_missing_in_ko:
            errors.append(f"  - {p}")

    if nav_missing_in_en:
        errors.append("Pages in the nav of website/mkdocs.ko.yml but not of website/mkdocs.yml:")
        for p in nav_missing_in_en:
            errors.append(f"  - {p}")

    if not nav_missing_in_ko and not nav_missing_in_en and en_nav != ko_nav:
        errors.append("Nav order differs between website/mkdocs.yml and website/mkdocs.ko.yml:")
        for idx, (en_p, ko_p) in enumerate(zip(en_nav, ko_nav), start=1):
            if en_p != ko_p:
                errors.append(f"  - position {idx}: mkdocs.yml has {en_p}, mkdocs.ko.yml has {ko_p}")
        if len(en_nav) != len(ko_nav):
            errors.append(
                f"  - nav entry counts differ: mkdocs.yml has {len(en_nav)}, mkdocs.ko.yml has {len(ko_nav)}"
            )

    zh_pages = list_markdown_pages(os.path.join(WEBSITE, "zh"))
    zh_nav = extract_nav_pages(os.path.join(WEBSITE, "mkdocs.zh.yml"))
    if zh_pages != en_pages:
        errors.append(f"Chinese page mismatch: {sorted(zh_pages ^ en_pages)}")
    if zh_nav != en_nav:
        errors.append("Chinese navigation must match the English page order.")

    if errors:
        print("check_pages: EN/KO/ZH documentation mismatch:", file=sys.stderr)
        for line in errors:
            print(line, file=sys.stderr)
        print(
            "\nSee Documentation under Translating in website/en/contributing.md — "
            "if you can only write one language, say so in the pull request.",
            file=sys.stderr,
        )
        return 1

    print(f"check_pages: ok ({len(en_pages)} pages and {len(en_nav)} nav entries match in en/, ko/ and zh/)")
    return 0


if __name__ == "__main__":
    sys.exit(main())
