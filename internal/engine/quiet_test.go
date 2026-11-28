// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package engine

import (
	"reflect"
	"testing"
)

func TestQuietFlagsRespectNativeGrammar(t *testing.T) {
	for _, tc := range []struct{ args, want []string }{
		{[]string{"merge", "target"}, []string{"merge", "--quiet", "target"}},
		{[]string{"commit", "--no-edit"}, []string{"commit", "--quiet", "--no-edit"}},
		{[]string{"-c", "rebase.instructionFormat=%s", "rebase", "--interactive", "target"}, []string{"-c", "rebase.instructionFormat=%s", "rebase", "--quiet", "--interactive", "target"}},
		{[]string{"merge", "--continue"}, []string{"merge", "--continue"}},
		{[]string{"rebase", "--continue"}, []string{"rebase", "--continue"}},
		{[]string{"cherry-pick", "target"}, []string{"cherry-pick", "target"}},
		{[]string{"cherry-pick", "--continue"}, []string{"cherry-pick", "--continue"}},
	} {
		before := append([]string{}, tc.args...)
		if got := (Request{Quiet: true}).quietArgs(tc.args); !reflect.DeepEqual(got, tc.want) {
			t.Fatal(got, tc.want)
		}
		if !reflect.DeepEqual(tc.args, before) {
			t.Fatal("input argv changed", tc.args)
		}
		if got := (Request{}).quietArgs(tc.args); !reflect.DeepEqual(got, before) {
			t.Fatal(got, before)
		}
	}
}
