package serve

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"reasonix/internal/base/testenv"
	"reasonix/internal/contract/config"
	"reasonix/internal/session/control"
)

// A page opened in the second pane of a window names that pane when it calls.
// The route keeps working through the runtime prefix, the call is answered by
// the runtime the pane named, and the call stays host-only under the prefix.
func TestPluginRPCIsAnsweredByTheRuntimeThePaneNamed(t *testing.T) {
	hub := NewHub(HubOptions{})
	adopt := func(answer string) string {
		t.Helper()
		root := testenv.TempDir(t)
		real := control.New(control.Options{WorkspaceRoot: root, SessionDir: SessionDirFor(root)})
		t.Cleanup(real.Close)
		// A real controller, so the hub can adopt the runtime; only the page's
		// call is answered from here, and it says which runtime answered.
		ctl := &rpcCtl{pluginCtl: pluginCtl{SessionAPI: real, root: root}, result: answer}
		bc := NewBroadcaster()
		rt, err := hub.Adopt(New(ctl, bc, config.ServeConfig{}), bc)
		if err != nil || rt == nil {
			t.Fatalf("adopt: %v", err)
		}
		return rt.ID
	}
	adopt("first")
	second := adopt("second")
	srv := httptest.NewServer(operatorHandler(hub))
	t.Cleanup(srv.Close)

	call := func(base string) string {
		t.Helper()
		resp, err := http.Post(base+"/plugins/tapd-board/rpc", "application/json", strings.NewReader(`{"method":"tapd.stories"}`))
		if err != nil {
			t.Fatalf("POST rpc: %v", err)
		}
		t.Cleanup(func() { _ = resp.Body.Close() })
		var body struct {
			Result string `json:"result"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatalf("decode: %v", err)
		}
		return body.Result
	}
	if got := call(srv.URL + "/rt/" + second); got != "second" {
		t.Fatalf("the second pane's page was answered by %q", got)
	}
	// A page that names no pane keeps the hub's default: the first runtime.
	if got := call(srv.URL); got != "first" {
		t.Fatalf("a page without a pane was answered by %q", got)
	}
	if !hostOnlyRoute(http.MethodPost, "/rt/"+second+"/plugins/tapd-board/rpc") {
		t.Fatal("a page's call under a runtime prefix is not host-only, so the proxy would forward it with the host's token")
	}
}
