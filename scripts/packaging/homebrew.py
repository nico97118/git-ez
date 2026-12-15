# SPDX-License-Identifier: GPL-3.0-only
"""Render the stable binary formula; source selection is verified by the caller."""
from .version import is_release_tag

def render(metadata, sums):
    tag = metadata["tag"]
    if not is_release_tag(tag, stable_only=True):
        raise ValueError("Homebrew accepts stable release tags only")
    lines = ['# SPDX-License-Identifier: GPL-3.0-only', 'class GitEz < Formula',
             '  desc "AI-assisted native Git integration"',
             '  homepage "https://github.com/nico97118/git-ez"',
             f'  version "{tag[1:]}"', '  license "GPL-3.0-only"',
             '  depends_on "git"', '  on_macos do', '    depends_on macos: :ventura', '  end', '']
    for system, block in [('darwin', 'on_macos'), ('linux', 'on_linux')]:
        lines.append('  ' + block + ' do')
        for arch, cpu in [('amd64', 'on_intel'), ('arm64', 'on_arm')]:
            name = f'git-ez_{tag}_{system}_{arch}.tar.gz'
            lines += [f'    {cpu} do',
                      f'      url "https://github.com/{metadata["repository"]}/releases/download/{tag}/{name}"',
                      f'      sha256 "{sums[name]}"', '    end']
        lines.append('  end')
    lines += ['', '  def install', '    bin.install "git-ez"',
              '    man1.install "docs/man/git-ez.1"',
              '    doc.install "README.md", "LICENSE", "NOTICE", "source.txt", "build.json", "dependencies.json", "sbom.cdx.json", "third_party"',
              '  end', '', '  test do',
              f'    assert_equal "git-ez {tag}", shell_output("#{{bin}}/git-ez --version").strip',
              '    assert_match "usage: git ez", shell_output("#{bin}/git-ez --help")',
              '    assert_path_exists man1/"git-ez.1"', '  end', 'end', '']
    return '\n'.join(lines)
