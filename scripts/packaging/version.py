# SPDX-License-Identifier: GPL-3.0-only
"""Pure version and release channel rules for git-ez."""

import json
import re
from typing import NamedTuple

MANIFEST = "cmd/git-ez/release-version.json"
SHA = re.compile(r"[0-9a-f]{40}")
NUMBER = r"(?:0|[1-9][0-9]*)"
VERSION = re.compile(
    rf"({NUMBER})\.({NUMBER})\.({NUMBER})(?:-(alpha|beta|rc)\.([1-9][0-9]*))?"
)


class Version(NamedTuple):
    major: int
    minor: int
    patch: int
    channel: str
    number: int

    @property
    def core(self):
        return f"{self.major}.{self.minor}.{self.patch}"


def parse(version):
    """Packaging accepts only stable versions and numbered release channels."""
    match = VERSION.fullmatch(version)
    if not match:
        raise ValueError(f"Invalid release version {version!r}. Expected X.Y.Z with optional -alpha.N, -beta.N or -rc.N")
    major, minor, patch, channel, number = match.groups()
    return Version(int(major), int(minor), int(patch), channel or "stable", int(number or 0))


def manifest_version(text):
    """Read the single root package version from the release manifest."""
    manifest = json.loads(text)
    if not isinstance(manifest, dict) or manifest.keys() != {"."} or not isinstance(manifest["."], str):
        raise ValueError("Expected one root version in the release manifest")
    parse(manifest["."])
    return manifest["."]


def is_release_tag(tag, *, stable_only=False):
    if not isinstance(tag, str) or not tag.startswith("v"):
        return False
    return bool(VERSION.fullmatch(tag[1:])) and (not stable_only or "-" not in tag)
