// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package journal

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
)

// One dictionary per session. References always point to earlier, literal
// messages. Only filtered JSON enters this dictionary.
type Messages struct {
	originals map[string]message
	size      int
}
type message struct {
	seq, index int
	raw        json.RawMessage
}
type reference struct {
	Sequence int    `json:"sequence"`
	Index    int    `json:"index"`
	SHA      string `json:"sha256"`
}

const eventLimit = 16 << 20

// Transform only the audit copy of wire requests. Keep the dictionary bounded
// and skip oversized events in both directions. References live outside the
// untrusted wire payload, never inferred from provider-controlled keys.
func (m *Messages) transform(line []byte, expand bool) ([]byte, error) {
	if len(line) > eventLimit || !bytes.Contains(line, []byte(`"model_request"`)) {
		return line, nil
	}
	var event, data, request map[string]json.RawMessage
	var list []json.RawMessage
	var seq int
	if json.Unmarshal(line, &event) != nil || string(event["event"]) != `"model_request"` || json.Unmarshal(event["sequence"], &seq) != nil || json.Unmarshal(event["data"], &data) != nil || json.Unmarshal(data["request"], &request) != nil || json.Unmarshal(request["messages"], &list) != nil {
		return line, nil
	}
	if m.originals == nil {
		m.originals = make(map[string]message)
	}
	refs := map[int]reference{}
	if expand && data["message_refs_v1"] != nil {
		if err := json.Unmarshal(data["message_refs_v1"], &refs); err != nil {
			return nil, err
		}
	}
	expanded := len(line) - len(data["message_refs_v1"])
	for i, raw := range list {
		if ref, ok := refs[i]; ok {
			source, exists := m.originals[ref.SHA]
			expanded += len(source.raw)
			if !exists || source.seq != ref.Sequence || source.seq >= seq || source.index != ref.Index || string(raw) != "null" || expanded > eventLimit {
				return nil, fmt.Errorf("invalid audit message reference")
			}
			list[i] = source.raw
			delete(refs, i)
			continue
		}
		if len(raw) < 256 {
			continue
		}
		key := fmt.Sprintf("%x", sha256.Sum256(raw))
		if old, ok := m.originals[key]; ok {
			if !expand && old.seq < seq {
				refs[i] = reference{old.seq, old.index, key}
				list[i] = json.RawMessage("null")
			}
		} else if m.size+len(raw) <= 8<<20 {
			m.originals[key] = message{seq, i, raw}
			m.size += len(raw)
		}
	}
	if expand {
		if len(refs) > 0 {
			return nil, fmt.Errorf("unknown message position")
		}
		if data["message_refs_v1"] == nil {
			return line, nil
		}
		delete(data, "message_refs_v1")
	} else {
		if len(refs) == 0 {
			return line, nil
		}
		data["message_refs_v1"], _ = json.Marshal(refs)
	}
	request["messages"], _ = json.Marshal(list)
	data["request"], _ = json.Marshal(request)
	event["data"], _ = json.Marshal(data)
	return json.Marshal(event)
}

func (m *Messages) Expand(line []byte) ([]byte, error) { return m.transform(line, true) }
