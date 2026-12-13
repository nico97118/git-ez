#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 git-ez contributors
# SPDX-License-Identifier: GPL-3.0-only

"""Check local documentation destinations and static site resources offline."""

from html.parser import HTMLParser
from pathlib import Path
import re
import subprocess
from urllib.parse import unquote, urljoin, urlsplit

ROOT = Path(__file__).resolve().parents[1]
PAGES_PREFIX = "/git-ez/"
REPO_FILES = "https://github.com/nico97118/git-ez/blob/main/"
MARKDOWN_LINKS = re.compile(r"\]\(([^ )]+)\)|^\[[^]]+\]:\s+(\S+)", re.M)


class HTMLLinks(HTMLParser):
    def __init__(self, path: Path):
        super().__init__()
        self.fragment_ids = set()
        self.references = []
        self.feed(path.read_text(encoding="utf-8"))

    def handle_starttag(self, tag, attributes):
        for key, value in attributes:
            if key == "id":
                self.fragment_ids.add(value)
            if value and key in {"href", "src"}:
                self.references.append(value)


def main() -> None:
    failures = []
    markdown = sorted(ROOT.glob("*.md")) + sorted((ROOT / "docs").rglob("*.md"))
    for source in markdown:
        content = re.sub(
            r"^`{3}[^\n]*\n.*?^`{3}[^\n]*$",
            "",
            source.read_text(encoding="utf-8"),
            flags=re.M | re.S,
        )
        for link, definition in MARKDOWN_LINKS.findall(content):
            reference = link or definition
            destination = urlsplit(reference)
            if destination.path and not (destination.scheme or destination.netloc):
                target = source.parent / unquote(destination.path)
                if not target.exists():
                    failures.append(f"{source.relative_to(ROOT)}: missing {reference}")

    for source in (ROOT / "docs/index.html", ROOT / "docs/presentation/index.html"):
        page = HTMLLinks(source)
        base = PAGES_PREFIX + source.relative_to(ROOT / "docs").as_posix()
        for reference in page.references:
            destination = urlsplit(reference)
            if reference.startswith(REPO_FILES):
                target = ROOT / unquote(urlsplit(reference.removeprefix(REPO_FILES)).path)
                if not target.is_file():
                    failures.append(f"{source.relative_to(ROOT)}: missing {reference}")
            elif not (destination.scheme or destination.netloc):
                if not destination.path and destination.fragment:
                    if unquote(destination.fragment) not in page.fragment_ids:
                        failures.append(f"{source.relative_to(ROOT)}: missing {reference}")
                    continue
                route = unquote(urlsplit(urljoin(base, reference)).path)
                target = ROOT / "docs" / route.removeprefix(PAGES_PREFIX)
                if not route.startswith(PAGES_PREFIX) or not target.exists():
                    failures.append(f"{source.relative_to(ROOT)}: unreachable at {reference}")

    if failures:
        raise SystemExit("\n".join(failures))
    for script in ("app.js", "assets/casts.js", "assets/terminal-player.js", "presentation/app.js"):
        subprocess.run(["node", "--check", str(ROOT / "docs" / script)], check=True)
    player = ROOT / "docs/assets/terminal-player.js"
    subprocess.run(
        ["node", "-e", r"""
const assert = require("node:assert/strict");
const vm = require("node:vm");
const fs = require("node:fs");
const { renderCast } = vm.runInNewContext(
  fs.readFileSync(process.argv[1], "utf8") + "\n({ renderCast })"
);
const output = "Accept  Revise\r\n› Files\r\x1b[A\x1b[2C\nX\x1b]11;?\x07";
const text = renderCast([[0, "o", output]], 0, 0, {}).replace(/<[^>]+>/g, "");
assert.equal(text, "Accept  Revise\n› Xiles");
""", str(player)],
        check=True,
    )
    print("Documentation links, website paths, JavaScript syntax and terminal playback passed.")


if __name__ == "__main__":
    main()
