package extension

import (
	"context"
	"encoding/json"
	"testing"
)

// A page's call reaches the method the runtime registered under the name its
// manifest declared, and the answer travels back as one JSON value.
func TestRPCAnswersAMethodTheRuntimeServes(t *testing.T) {
	rpc := map[string]RPCHandler{
		"tapd.stories": func(_ context.Context, args json.RawMessage) (any, error) {
			return map[string]any{"echo": string(args)}, nil
		},
		"tapd.nothing": nil,
	}
	host, _ := startFakeHost(t, basicHandler(), Options{RPC: rpc})
	host.handshake(t)
	resp := host.request(MethodExtensionRpcCall, RPCallParams{
		Method: "tapd.stories", Surface: "board", Args: json.RawMessage(`{"limit":5}`),
	})
	if resp.Err != nil {
		t.Fatalf("tapd.stories: %+v", resp.Err)
	}
	var out RPCallResult
	if err := json.Unmarshal(resp.Result, &out); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	var body struct {
		Echo string `json:"echo"`
	}
	if err := json.Unmarshal(out.Result, &body); err != nil || body.Echo != `{"limit":5}` {
		t.Fatalf("result = %s err=%v", out.Result, err)
	}
	// A method the manifest did not declare, or one registered as nil, is the
	// same refusal as a tool that does not exist.
	for _, method := range []string{"tapd.absent", "tapd.nothing"} {
		resp := host.request(MethodExtensionRpcCall, RPCallParams{Method: method})
		if resp.Err == nil || resp.Err.Code != CodeMethodNotFound {
			t.Fatalf("%s = %+v, want unknown_method", method, resp.Err)
		}
	}
	// A call with no method name is a malformed frame, not a missing method.
	resp = host.request(MethodExtensionRpcCall, RPCallParams{})
	if resp.Err == nil || resp.Err.Code != CodeInvalidParams {
		t.Fatalf("nameless call = %+v, want invalid params", resp.Err)
	}
}
