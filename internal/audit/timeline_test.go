// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package audit

import (
	"os"
	"testing"
)

func TestTimelineScopesAndMissingEnd(t *testing.T) {
	r, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err = r.Mkdir("agent", 0700); err != nil {
		t.Fatal(err)
	}
	raw := `{"sequence":1,"event":"tool_started","data":{"action_id":1,"name":"read_file","input":{"filePath":"/x"}}}
{"sequence":2,"event":"tool_started","data":{"action_id":2,"name":"finish"}}
{"sequence":3,"event":"tool_result","data":{"action_id":2,"name":"finish","failed":false}}
`
	if err = r.WriteFile("agent/events.jsonl", []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	actions, err := timeline(r, map[string]any{"artifacts": "agent"}, "x")
	if err == nil || len(actions) != 2 || actions[0].Scope != "direct" || actions[0].Status != "incomplete" || actions[1].Scope != "shared" || actions[1].End != 3 {
		t.Fatal(actions, err)
	}
}
