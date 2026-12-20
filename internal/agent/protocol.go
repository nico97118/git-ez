// SPDX-License-Identifier: GPL-3.0-only
package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"maps"

	"github.com/nico97118/git-ez-go/internal/config"
	"github.com/nico97118/git-ez-go/internal/journal"
)

type providerProtocol struct {
	provider, mission string
	native            map[string]any
}

func number(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case float64:
		return int(n), float64(int(n)) == n
	case json.Number:
		x, e := n.Int64()
		return int(x), e == nil
	}
	return 0, false
}

// providerMessages restores native provider fields and anchors the engine
// mission once, including after Genkit has compressed the conversation.
func providerMessages(ctx context.Context, provider, mission string, messages []any) ([]any, error) {
	if provider == "ollama" {
		if e := restoreOllamaThinking(ctx, messages); e != nil {
			return nil, e
		}
		var e error
		messages, e = restoreOllamaTools(ctx, messages)
		if e != nil {
			return nil, e
		}
	}
	if mission != "" {
		anchored := false
		if len(messages) > 0 {
			first, _ := messages[0].(map[string]any)
			anchored = first["role"] == "system" && first["content"] == mission
		}
		if !anchored {
			messages = append([]any{map[string]any{"role": "system", "content": mission}}, messages...)
		}
	}
	return messages, nil
}

func (p providerProtocol) prepare(ctx context.Context, body io.Reader) (map[string]any, []byte, error) {
	decoder := json.NewDecoder(body)
	decoder.UseNumber()
	var request map[string]any
	if e := decoder.Decode(&request); e != nil {
		return nil, nil, fail("Provider request encoding failed")
	}
	messages, ok := request["messages"].([]any)
	if !ok {
		return nil, nil, fail("Provider messages are required")
	}
	messages, err := providerMessages(ctx, p.provider, p.mission, messages)
	if err != nil {
		return nil, nil, err
	}
	request["messages"] = messages
	maps.Copy(request, p.native)
	raw, e := json.Marshal(request)
	if e != nil {
		return nil, nil, fail("Cannot encode provider request")
	}
	return request, raw, nil
}

type providerReply struct {
	value            any
	missingReference bool
	lengthLimited    bool
	usage            map[string]any
}

func (p providerProtocol) decode(data []byte, request map[string]any, index int) (providerReply, error) {
	var reply providerReply
	decode := json.NewDecoder(bytes.NewReader(data))
	decode.UseNumber()
	if e := decode.Decode(&reply.value); e != nil {
		return reply, journal.Attribute(fail("Malformed provider response"), "provider", "malformed_response", "resolution")
	}
	object, ok := reply.value.(map[string]any)
	if !ok {
		return reply, nil
	}
	// Preserve the provider's stop reason for incomplete replies. Genkit
	// reports a normal stop even when Ollama sends done_reason=length.
	if p.provider == "ollama" {
		reply.lengthLimited = object["done_reason"] == "length"
	}
	if p.provider == "openai" {
		choices, _ := object["choices"].([]any)
		for i, choice := range choices {
			item, _ := choice.(map[string]any)
			if i == 0 { // The adapter uses the first choice.
				reply.lengthLimited = item["finish_reason"] == "length"
			}
			// Genkit synthesizes absent refs. Probe checks the wire identity.
			message, _ := item["message"].(map[string]any)
			calls, _ := message["tool_calls"].([]any)
			for _, call := range calls {
				value, _ := call.(map[string]any)
				ref, _ := value["id"].(string)
				if ref == "" {
					reply.missingReference = true
				}
			}
		}
	}
	usage, reported := object["usage"].(map[string]any)
	input, output := "prompt_tokens", "completion_tokens"
	if p.native != nil {
		usage, input, output = object, "prompt_eval_count", "eval_count"
		_, reported = usage[input]
	}
	inTokens, _ := number(usage[input])
	outTokens, _ := number(usage[output])
	candidates, valid := number(request["n"])
	if !valid || candidates < 1 {
		candidates = 1
	}
	reply.usage = map[string]any{"number": index, "reported": reported, "input_tokens": inTokens, "output_tokens": outTokens, "candidate_count": candidates}
	return reply, nil
}

func nativeOptions(c config.Config, record func(string, any) error) (map[string]any, error) {
	values := map[string]any{"num_ctx": c.ModelContextTokens, "num_predict": c.ModelMaxOutputTokens}
	if nested, ok := c.RequestOptions["options"]; ok {
		m, ok := nested.(map[string]any)
		if !ok {
			return nil, fail("Ollama request_options.options must be an object")
		}
		maps.Copy(values, m)
	}
	for k, v := range c.RequestOptions {
		if k != "options" {
			values[k] = v
		}
	}
	if v, ok := values["think"]; ok {
		values["reasoning"] = v
		delete(values, "think")
	}
	opts, wire := map[string]any{}, map[string]any{}
	for key, raw := range values {
		value, err := nativeValue(key, raw)
		if err != nil {
			return nil, err
		}
		switch key {
		case "name", "cache", "verbose", "tags", "metadata", "custom_get_token_ids", "rate_limiter", "disable_streaming", "output_version":
			if err := record("provider_local_option", map[string]any{"name": key, "value": value}); err != nil {
				return nil, err
			}
		case "mirostat", "mirostat_eta", "mirostat_tau", "num_ctx", "num_gpu", "num_thread", "num_predict",
			"repeat_last_n", "repeat_penalty", "temperature", "seed", "stop", "tfs_z", "top_k", "top_p":
			if value != nil {
				opts[key] = value
			}
		case "reasoning":
			if value != nil {
				wire["think"] = value
			}
		case "keep_alive", "logprobs", "top_logprobs":
			if value != nil {
				wire[key] = value
			}
		default:
			return nil, fail("Unsupported Ollama generation option: " + key)
		}
	}
	if value, ok := wire["top_logprobs"]; ok {
		n, ok := number(value)
		if !ok || n < 1 {
			return nil, fail("top_logprobs must be positive")
		}
		if enabled, exists := wire["logprobs"]; exists && enabled == false {
			return nil, fail("top_logprobs conflicts with logprobs=false")
		}
		wire["logprobs"] = true
	}
	wire["options"] = opts
	return wire, nil
}
