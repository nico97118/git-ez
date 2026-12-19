# SPDX-License-Identifier: GPL-3.0-only
"""Render the stable binary formula; source selection is verified by the caller."""
import re

from .version import is_release_tag


def formula_tag(text):
    """Read the common stable tag from the four platform archives without running Ruby."""
    tags = re.findall(
        r'^      url "https://github\.com/nico97118/git-ez/releases/download/([^/]+)/'
        r'git-ez_\1_(?:darwin|linux)_(?:amd64|arm64)\.tar\.gz"$', text, re.M
    )
    if len(tags) != 4 or len(set(tags)) != 1 or not is_release_tag(tags[0], stable_only=True):
        raise ValueError("Expected four git-ez archives for the same stable tag")
    return tags[0]


def render(metadata, sums):
    tag = metadata["tag"]
    if not is_release_tag(tag, stable_only=True):
        raise ValueError("Homebrew accepts stable release tags only")
    lines = ['# SPDX-License-Identifier: GPL-3.0-only', 'class GitEz < Formula',
             '  desc "AI-assisted native Git integration"',
             '  homepage "https://github.com/nico97118/git-ez"',
             '  license "GPL-3.0-only"',
             '  depends_on "git"', '']
    for system, block in [('darwin', 'on_macos'), ('linux', 'on_linux')]:
        lines.append('  ' + block + ' do')
        if system == 'darwin':
            lines.append('    depends_on macos: :ventura')
        for arch, cpu in [('amd64', 'on_intel'), ('arm64', 'on_arm')]:
            name = f'git-ez_{tag}_{system}_{arch}.tar.gz'
            lines += [f'    {cpu} do',
                      f'      url "https://github.com/{metadata["repository"]}/releases/download/{tag}/{name}"',
                      f'      sha256 "{sums[name]}"', '    end']
        lines.append('  end')
    lines += ['', '  def install', '    bin.install "git-ez"',
              '    man1.install "docs/man/git-ez.1"',
              '    doc.install "README.md", "LICENSE", "NOTICE", "source.txt", "build.json",',
              '                "dependencies.json", "sbom.cdx.json", "third_party"',
              '  end', '', '  test do',
              f'    assert_equal "git-ez {tag}", shell_output("#{{bin}}/git-ez --version").strip',
              '    assert_match "usage: git ez", shell_output("#{bin}/git-ez --help")',
              '    assert_path_exists man1/"git-ez.1"', '  end', 'end', '']
    return '\n'.join(lines)
