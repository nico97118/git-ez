// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"runtime/debug"
	"strconv"
	"testing"
)

func TestResolveVersion(t *testing.T) {
	const revision = "a1b2c3d4e5f67890123456789012345678901234"
	manifest := []byte(`{".":"0.1.0-alpha.3"}`)

	for _, test := range []struct {
		name, moduleVersion, injected, want string
		dirty                               bool
	}{
		{name: "archive", moduleVersion: "(devel)", want: "v0.1.0-alpha.3"},
		{name: "clean release tag", moduleVersion: "v0.1.0-alpha.3", want: "v0.1.0-alpha.3"},
		{name: "untagged commit", moduleVersion: "v0.1.0-alpha.3.0.20261204120000-a1b2c3d4e5f6", want: "v0.1.0-alpha.3+dev.a1b2c3d4e5f6"},
		{name: "modified release tag", moduleVersion: "v0.1.0-alpha.3+dirty", dirty: true, want: "v0.1.0-alpha.3+dev.a1b2c3d4e5f6.dirty"},
		{name: "linker override", moduleVersion: "v0.1.0-alpha.3+dirty", injected: "v0.1.0-alpha.4", dirty: true, want: "v0.1.0-alpha.4"},
	} {
		t.Run(test.name, func(t *testing.T) {
			info := &debug.BuildInfo{Main: debug.Module{Version: test.moduleVersion}}
			if test.moduleVersion != "(devel)" {
				info.Settings = []debug.BuildSetting{
					{Key: "vcs.revision", Value: revision},
					{Key: "vcs.modified", Value: strconv.FormatBool(test.dirty)},
				}
			}
			got, err := resolveVersion(test.injected, manifest, info)
			if err != nil || got != test.want {
				t.Fatalf("resolveVersion() = %q, %v; want %q", got, err, test.want)
			}
		})
	}
}

func TestResolveVersionRejectsInvalidManifest(t *testing.T) {
	for _, manifest := range []string{"{", `{"other":"0.1.0"}`, `{".":""}`} {
		if _, err := resolveVersion("", []byte(manifest), nil); err == nil {
			t.Errorf("resolveVersion() accepted manifest %q", manifest)
		}
	}
}
