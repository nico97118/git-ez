// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package journal

import (
	"bytes"
	"strings"
	"testing"
)

func TestFilteredMessageReferences(t *testing.T) {
	var write, read Messages
	var compact []byte
	for i := 1; i <= 40; i++ {
		raw, err := FilterJSON(map[string]any{"event": "model_request", "sequence": i, "data": map[string]any{"request": map[string]any{"messages": []any{map[string]any{"content": strings.Repeat("secret", 200)}, "ok"}}}}, "secret")
		if err != nil {
			t.Fatal(err)
		}
		compact, err = write.transform(raw, false)
		if err != nil || bytes.Contains(compact, []byte("secret")) || i > 1 && len(compact) >= len(raw) {
			t.Fatal(i, err)
		}
		expanded, err := read.Expand(compact)
		if err != nil || !bytes.Equal(expanded, raw) {
			t.Fatal(i, err, string(expanded))
		}
	}
	var missing Messages
	if _, err := missing.Expand(compact); err == nil {
		t.Fatal("missing source accepted")
	}
}
