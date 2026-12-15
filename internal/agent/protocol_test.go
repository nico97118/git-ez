// SPDX-License-Identifier: GPL-3.0-only
package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/nico97118/git-ez-go/internal/config"
)

func TestWireProtocolPreservesNumbersAndProviderIdentity(t *testing.T) {
	p := providerProtocol{provider: "openai", mission: "mission"}
	request, raw, err := p.prepare(context.Background(), strings.NewReader(`{"n":2,"seed":9007199254740993,"messages":[]}`))
	if err != nil || !strings.Contains(string(raw), "9007199254740993") || strings.Count(string(raw), "mission") != 1 {
		t.Fatal(string(raw), err)
	}
	reply, err := p.decode([]byte(`{"choices":[{"message":{"tool_calls":[{"function":{}}]}}],"usage":{"prompt_tokens":12,"completion_tokens":3}}`), request, 4)
	if err != nil || !reply.missingReference || reply.usage["number"] != 4 || reply.usage["candidate_count"] != 2 || reply.usage["input_tokens"] != 12 || reply.usage["output_tokens"] != 3 {
		t.Fatal(reply, err)
	}
	p = providerProtocol{provider: "ollama", native: map[string]any{"think": false}}
	reply, err = p.decode([]byte(`{"prompt_eval_count":5,"eval_count":2}`), nil, 1)
	if err != nil || reply.missingReference || reply.usage["input_tokens"] != 5 || reply.usage["output_tokens"] != 2 {
		t.Fatal(reply, err)
	}
}

func TestNativeOptionsKeepLocalAndUnknownNullsOffTheWire(t *testing.T) {
	c := config.Defaults()
	c.RequestOptions = map[string]any{"tags": nil, "temperature": nil, "keep_alive": nil}
	var local []string
	record := func(_ string, data any) error {
		local = append(local, data.(map[string]any)["name"].(string))
		return nil
	}
	wire, err := nativeOptions(c, record)
	if err != nil || len(local) != 1 || local[0] != "tags" || len(wire) != 1 || len(wire["options"].(map[string]any)) != 2 {
		t.Fatal(wire, local, err)
	}
	c.RequestOptions["unknown"] = nil
	if _, err := nativeOptions(c, record); err == nil {
		t.Fatal("unknown option accepted")
	}
}
