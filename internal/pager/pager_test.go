// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package pager

import (
	"context"

	"github.com/nico97118/git-ez-go/internal/testutil"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRedirectedOutputNeverLaunchesPager(t *testing.T) {
	g := testutil.Repo(t)
	marker := filepath.Join(t.TempDir(), "pager-ran")
	g.Env = testutil.SetEnv(g.Env, "GIT_PAGER", "printf bad > '"+marker+"'")
	var out strings.Builder
	if e := DisplayReader(context.Background(), g, strings.NewReader("saved report\n"), &out, io.Discard); e != nil || out.String() != "saved report\n" {
		t.Fatal(out.String(), e)
	}
	if _, e := os.Stat(marker); !os.IsNotExist(e) {
		t.Fatal("pager ran for redirected output")
	}
}
