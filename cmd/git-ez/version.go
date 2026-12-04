// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"runtime/debug"
)

// version is set by the linker for release and qualification builds.
var version string

//go:embed release-version.json
var releaseManifest []byte

func currentVersion() (string, error) {
	info, _ := debug.ReadBuildInfo()
	return resolveVersion(version, releaseManifest, info)
}

func resolveVersion(injected string, manifest []byte, info *debug.BuildInfo) (string, error) {
	if injected != "" {
		return injected, nil
	}

	var versions map[string]string
	if err := json.Unmarshal(manifest, &versions); err != nil {
		return "", fmt.Errorf("read embedded release version: %w", err)
	}
	declared := versions["."]
	if declared == "" {
		return "", fmt.Errorf("embedded release manifest has no root version")
	}
	release := "v" + declared
	if info == nil {
		return release, nil
	}

	var revision string
	var dirty bool
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = setting.Value
		case "vcs.modified":
			dirty = setting.Value == "true"
		}
	}
	if revision == "" || (info.Main.Version == release && !dirty) {
		return release, nil
	}

	development := release + "+dev." + revision[:min(len(revision), 12)]
	if dirty {
		development += ".dirty"
	}
	return development, nil
}
