package extension

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

// A runtime that declares session.submit hands a task to the conversation the
// host started it for, with the context of a callback it is serving.
func TestHostSessionSubmitPromptQueuesTheExtensionsOwnWords(t *testing.T) {
	var sent string
	done := make(chan error, 1)
	rpc := map[string]RPCHandler{
		"tapd.ask": func(ctx context.Context, _ json.RawMessage) (any, error) {
			refused, err := HostSession{}.SubmitPrompt(ctx, "  handle TAPD story #1137  ")
			if err == nil && refused != "" {
				err = errors.New("refused: " + refused)
			}
			done <- err
			return map[string]any{"ok": err == nil}, nil
		},
	}
	host, _ := startFakeHost(t, basicHandler(), Options{RPC: rpc})
	host.handshake(t)
	host.onRequest(MethodHostPromptSubmit, func(raw json.RawMessage) (any, *hostError) {
		var p PromptSubmitParams
		if err := json.Unmarshal(raw, &p); err != nil {
			t.Fatalf("decode: %v", err)
		}
		sent = p.Text
		return PromptSubmitResult{Queued: true}, nil
	})
	resp := host.request(MethodExtensionRpcCall, RPCallParams{Method: "tapd.ask"})
	if resp.Err != nil {
		t.Fatalf("tapd.ask: %+v", resp.Err)
	}
	if err := <-done; err != nil {
		t.Fatalf("submit: %v", err)
	}
	if sent != "handle TAPD story #1137" {
		t.Fatalf("the host received %q", sent)
	}
}

// A refusal and an empty prompt are different failures: one is the host's
// answer and reaches the caller as its reason, the other never leaves.
func TestHostSessionSubmitPromptNamesTheHostsRefusal(t *testing.T) {
	calls := make(chan string, 4)
	rpc := map[string]RPCHandler{
		"probe": func(ctx context.Context, _ json.RawMessage) (any, error) {
			refused, err := HostSession{}.SubmitPrompt(ctx, "go")
			if err != nil || refused != "submit_per_turn" {
				return nil, errors.New("want the host's reason")
			}
			if _, err = (HostSession{}).SubmitPrompt(ctx, "   "); err == nil {
				return nil, errors.New("an empty prompt was sent")
			}
			return "ok", nil
		},
	}
	host, _ := startFakeHost(t, basicHandler(), Options{RPC: rpc})
	host.handshake(t)
	host.onRequest(MethodHostPromptSubmit, func(_ json.RawMessage) (any, *hostError) {
		calls <- "asked"
		return PromptSubmitResult{Queued: false, Refused: "submit_per_turn"}, nil
	})
	resp := host.request(MethodExtensionRpcCall, RPCallParams{Method: "probe"})
	if resp.Err != nil {
		t.Fatalf("probe: %+v", resp.Err)
	}
	if <-calls != "asked" {
		t.Fatal("the host was not asked")
	}
	select {
	case <-calls:
		t.Fatal("an empty prompt reached the host")
	default:
	}
}

// A submit with a mode is the same words plus that mode: the host reads the
// workflow to run the turn under off the params, so the mode has to cross.
func TestHostSessionSubmitWithModeCarriesTheMode(t *testing.T) {
	got := make(chan PromptSubmitParams, 2)
	rpc := map[string]RPCHandler{
		"tapd.plan": func(ctx context.Context, _ json.RawMessage) (any, error) {
			if _, err := (HostSession{}).SubmitWithMode(ctx, "plan this", PromptSubmitPlan); err != nil {
				return nil, err
			}
			if _, err := (HostSession{}).SubmitPrompt(ctx, "just do it"); err != nil {
				return nil, err
			}
			return "ok", nil
		},
	}
	host, _ := startFakeHost(t, basicHandler(), Options{RPC: rpc})
	host.handshake(t)
	host.onRequest(MethodHostPromptSubmit, func(raw json.RawMessage) (any, *hostError) {
		var p PromptSubmitParams
		if err := json.Unmarshal(raw, &p); err != nil {
			t.Fatalf("decode: %v", err)
		}
		got <- p
		return PromptSubmitResult{Queued: true}, nil
	})
	resp := host.request(MethodExtensionRpcCall, RPCallParams{Method: "tapd.plan"})
	if resp.Err != nil {
		t.Fatalf("tapd.plan: %+v", resp.Err)
	}
	if planned := <-got; planned.Text != "plan this" || planned.Mode != PromptSubmitPlan {
		t.Fatalf("the host received %+v, want text %q with mode %q", planned, "plan this", PromptSubmitPlan)
	}
	if plain := <-got; plain.Text != "just do it" || plain.Mode != "" {
		t.Fatalf("the host received %+v, want an ordinary submit with no mode", plain)
	}
}
