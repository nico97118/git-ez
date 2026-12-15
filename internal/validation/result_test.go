// SPDX-License-Identifier: GPL-3.0-only
package validation

import "testing"

func TestOnlyUnsuccessfulChecksRequireReview(t *testing.T) {
	var absent *Result
	if absent.Failed() {
		t.Fatal("missing check")
	}
	for _, status := range []Status{NotRequested, NotReached, Running, Passed, Failed, Interrupted, TimedOut, NotStarted} {
		result := Result{Status: status}
		want := status == Failed || status == Interrupted || status == TimedOut || status == NotStarted
		if result.Failed() != want {
			t.Fatal(status)
		}
	}
}
