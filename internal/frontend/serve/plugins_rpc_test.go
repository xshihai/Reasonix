package serve

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"reasonix/internal/base/testenv"
	"reasonix/internal/contract/config"
	"reasonix/internal/ext/extension/dispatch"
	"reasonix/internal/ext/extension/sidecar"
)

// rpcCtl is a controller that can answer a page's call: the route's job is to
// frame the call and translate the failure, not to know the protocol.
type rpcCtl struct {
	pluginCtl
	calls    int
	lastName string
	lastArgs json.RawMessage
	result   any
	err      error
}

func (c *rpcCtl) ExtensionRPC(_ context.Context, plugin, _, _ string, args json.RawMessage) (json.RawMessage, error) {
	c.calls++
	c.lastName = plugin
	c.lastArgs = args
	if c.err != nil {
		return nil, c.err
	}
	raw, err := json.Marshal(c.result)
	return raw, err
}

func rpcServer(t *testing.T, ctl *rpcCtl) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(operatorHandler(New(ctl, NewBroadcaster(), config.ServeConfig{})))
	t.Cleanup(srv.Close)
	return srv
}

func postRPC(t *testing.T, base, name, body string) *http.Response {
	t.Helper()
	resp, err := http.Post(base+"/plugins/"+name+"/rpc", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST rpc: %v", err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func TestPluginRPCAnswersWithTheRuntimesResult(t *testing.T) {
	ctl := &rpcCtl{pluginCtl: pluginCtl{root: testenv.TempDir(t)}, result: []map[string]any{{"id": "1137"}}}
	srv := rpcServer(t, ctl)
	resp := postRPC(t, srv.URL, "tapd-board", `{"method":"tapd.stories","surface":"board","args":{"limit":5}}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	var body struct {
		Result []map[string]any `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.Result) != 1 || body.Result[0]["id"] != "1137" {
		t.Fatalf("result = %+v", body.Result)
	}
	// The plugin name comes from the path, never from the body, so a page cannot
	// reach another plugin's runtime by asking.
	if ctl.lastName != "tapd-board" || string(ctl.lastArgs) != `{"limit":5}` {
		t.Fatalf("call = %q %s", ctl.lastName, ctl.lastArgs)
	}
}

func TestPluginRPCRefusesAMalformedCall(t *testing.T) {
	ctl := &rpcCtl{pluginCtl: pluginCtl{root: testenv.TempDir(t)}, result: "ok"}
	srv := rpcServer(t, ctl)
	for _, tc := range []struct {
		name string
		path string
		body string
	}{
		{"no method", "tapd-board", `{"args":{}}`},
		{"not an object", "tapd-board", `[]`},
		{"unnamed plugin", "Bad_Name", `{"method":"x"}`},
	} {
		resp := postRPC(t, srv.URL, tc.path, tc.body)
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", tc.name, resp.StatusCode)
		}
	}
	if ctl.calls != 0 {
		t.Fatalf("a malformed call reached the runtime %d times", ctl.calls)
	}
}

// A kernel whose controller has no extensions, and a broker that is busy or
// rate limited, are three different answers: each one tells the page what to do
// next. Every one of them is a coded refusal, because a bare status is what
// left a page showing "call refused (502)" with nothing to act on.
func TestPluginRPCMapsTheBrokersRefusals(t *testing.T) {
	plain := &pluginCtl{root: testenv.TempDir(t)}
	plainSrv := httptest.NewServer(operatorHandler(New(plain, NewBroadcaster(), config.ServeConfig{})))
	t.Cleanup(plainSrv.Close)
	if resp := postRPC(t, plainSrv.URL, "tapd-board", `{"method":"x"}`); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("no extensions: status = %d, want 404", resp.StatusCode)
	}

	for _, tc := range []struct {
		err  error
		want int
		code string
	}{
		{dispatch.ErrNoBroker, http.StatusNotFound, codePluginNotInstalled},
		{sidecar.ErrBrokerRateLimited, http.StatusTooManyRequests, codePluginRPCRateLimit},
		{sidecar.ErrBrokerBusy, http.StatusServiceUnavailable, codePluginRPCBusy},
		{context.DeadlineExceeded, http.StatusGatewayTimeout, codePluginRPCTimeout},
		{errors.New("the runtime says no"), http.StatusBadGateway, codePluginRPCUpstream},
	} {
		ctl := &rpcCtl{pluginCtl: pluginCtl{root: testenv.TempDir(t)}, err: tc.err}
		srv := rpcServer(t, ctl)
		resp := postRPC(t, srv.URL, "tapd-board", `{"method":"x"}`)
		if resp.StatusCode != tc.want {
			t.Errorf("%v: status = %d, want %d", tc.err, resp.StatusCode, tc.want)
			continue
		}
		var reason struct {
			Code    string         `json:"code"`
			Message string         `json:"error"`
			Params  map[string]any `json:"params"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&reason); err != nil {
			t.Errorf("%v: a refusal without a code is one the page cannot say: %v", tc.err, err)
			continue
		}
		if reason.Code != tc.code {
			t.Errorf("%v: code = %q, want %q", tc.err, reason.Code, tc.code)
		}
	}
}

// The runtime's own words reach the page — redacted, because they come from a
// process the host does not trust — and a credential in them never does.
// Without this the page showed a status code and the reason lived only in the
// sidecar's stderr.
func TestPluginRPCUpstreamRefusalCarriesTheRedactedDetail(t *testing.T) {
	ctl := &rpcCtl{pluginCtl: pluginCtl{root: testenv.TempDir(t)}, err: errors.New("the runtime refused: sk-secretcredential0000000000000000000000")}
	srv := rpcServer(t, ctl)
	resp := postRPC(t, srv.URL, "tapd-board", `{"method":"x"}`)
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502", resp.StatusCode)
	}
	var body struct {
		Code   string         `json:"code"`
		Error  string         `json:"error"`
		Params map[string]any `json:"params"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Code != codePluginRPCUpstream {
		t.Fatalf("code = %q, want %q", body.Code, codePluginRPCUpstream)
	}
	if strings.Contains(body.Params["detail"].(string), "sk-secretcredential") || strings.Contains(body.Error, "sk-secretcredential") {
		t.Fatalf("a credential reached the page: error=%q params=%v", body.Error, body.Params)
	}
	if !strings.Contains(body.Params["detail"].(string), "the runtime refused") {
		t.Fatalf("the runtime's own words were dropped: %v", body.Params)
	}
}
