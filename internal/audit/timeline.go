// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package audit

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

// Sequence numbers are session-local. A missing end is evidence of an
// incomplete trace, never a successful edit.
type action struct {
	Session       string `json:"session"`
	Phase         string `json:"phase"`
	ReviewID      string `json:"review_id,omitempty"`
	Start         int    `json:"start"`
	End           int    `json:"end,omitempty"`
	At            string `json:"at"`
	Name          string `json:"name"`
	Scope         string `json:"scope"`
	Path          string `json:"path,omitempty"`
	CommandResult fields `json:"command_result,omitempty"`
	Command       string `json:"command,omitempty"`
	Status        string `json:"status"`
}

func scanRecords(root *os.Root, name string, visit func(map[string]any)) error {
	source, err := openArtifact(root, name)
	if err != nil {
		return err
	}
	defer source.Close()
	return parseRecords(source, visit)
}

func parseRecords(source io.Reader, visit func(fields)) error {
	in := bufio.NewReader(source)
	for {
		var line bytes.Buffer
		for {
			part, e := in.ReadSlice('\n')
			if line.Len()+len(part) > int(metadataLimit) {
				return fmt.Errorf("oversized record")
			}
			line.Write(part)
			if e == bufio.ErrBufferFull {
				continue
			}
			if e == io.EOF && line.Len() == 0 {
				return nil
			}
			if e != nil {
				return e
			}
			break
		}
		var v map[string]any
		if json.Unmarshal(line.Bytes(), &v) != nil || v == nil {
			return fmt.Errorf("invalid record")
		}
		visit(v)
	}
}

func timeline(root *os.Root, session map[string]any, path string) ([]action, error) {
	name := text(session["artifacts"])
	actions := []action{}
	pending := map[string]int{}
	commands := map[string]fields{}
	var incomplete bool
	err := group(root, session, "sessions.jsonl").events(func(event map[string]any) {
		kind := event["event"]
		d := object(event["data"])
		id := text(d["action_id"])
		seq, _ := event["sequence"].(float64)
		tool, _ := d["name"].(string)
		// Legacy sequential sessions can only be paired unambiguously by name.
		if d["action_id"] == nil {
			id = "legacy:" + tool
		}
		switch kind {
		case "command_finished":
			commands[text(d["command_id"])] = pick(d, "command_id", "exit_code", "timed_out", "cleanup_uncertain", "duration_seconds")
		case "tool_started":
			if _, exists := pending[id]; exists {
				incomplete = true
				pending[id] = -1
				return
			}
			a := action{Session: name, Phase: text(session["phase"]), Start: int(seq), At: text(event["at"]), Name: tool, Scope: "unknown", Status: "incomplete"}
			a.ReviewID, _ = session["review_id"].(string)
			input := object(d["input"])
			for _, key := range []string{"filePath", "path"} {
				if p, ok := input[key].(string); ok {
					a.Path = strings.TrimPrefix(p, "/")
					break
				}
			}
			if a.Path == path {
				a.Scope = "direct"
			} else if a.Path != "" || tool == "finish" || tool == "submit_analysis" {
				a.Scope = "shared"
			}
			if tool == "execute" {
				a.Command, _ = input["command"].(string)
			}
			pending[id] = len(actions)
			actions = append(actions, a)
		case "tool_result":
			i, ok := pending[id]
			failed, valid := d["failed"].(bool)
			if !ok || i < 0 || actions[i].Name != tool || !valid || int(seq) <= actions[i].Start {
				incomplete = true
				return
			}
			delete(pending, id)
			actions[i].End = int(seq)
			actions[i].Status = "completed"
			if tool == "execute" {
				result := commands[text(d["command_id"])]
				actions[i].CommandResult = result
				if result == nil {
					incomplete = true
					actions[i].Status = "incomplete"
				} else if result["exit_code"] != float64(0) {
					failed = true
				}
			}
			if failed {
				actions[i].Status = "failed"
			}
		}
	})
	if err == nil && (incomplete || len(pending) > 0) {
		err = fmt.Errorf("incomplete tool events")
	}
	return actions, err
}
