// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package audit

import (
	"context"
	"io"
	"strings"

	"github.com/nico97118/git-ez-go/internal/git"
	"github.com/nico97118/git-ez-go/internal/pager"
)

func Display(ctx context.Context, g git.Client, text string, out, diagnostics io.Writer) error {
	return DisplayReader(ctx, g, strings.NewReader(text), out, diagnostics)
}

func DisplayReader(ctx context.Context, g git.Client, input io.Reader, out, diagnostics io.Writer) error {
	return pager.DisplayReader(ctx, g, input, out, diagnostics)
}
