// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

// Package manual embeds the git-ez manual page. The embedded page is the same
// file the installer and packages install, so the executable always carries
// its manual regardless of installation prefix or platform man-search rules.
package manual

import (
	_ "embed"
)

//go:embed git-ez.1
var page []byte

// Page returns the roff source of the git-ez manual page.
func Page() []byte {
	return page
}
