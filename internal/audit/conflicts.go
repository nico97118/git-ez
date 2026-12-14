// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package audit

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
)

type fields = map[string]any

func pick(m fields, names ...string) fields {
	out := fields{}
	for _, name := range names {
		if value, ok := m[name]; ok {
			out[name] = value
		}
	}
	return out
}

func proposalPatch(root *os.Root, directory string, patch fields) (string, bool) {
	name, _ := patch["file"].(string)
	if name == "" || filepath.Base(name) != name || filepath.Ext(name) != ".diff" {
		return "", false
	}
	switch patch["scope"] {
	case "proposal":
		name = directory + "/" + name
	case "run":
	default:
		return "", false
	}
	raw, err := read(root, name, 64<<20)
	if err != nil || patch["sha256"] != fmt.Sprintf("%x", sha256.Sum256(raw)) {
		return "", false
	}
	return string(raw), true
}
