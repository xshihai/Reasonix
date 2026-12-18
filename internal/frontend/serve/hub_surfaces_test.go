package serve

import (
	"net/http/httptest"
	"testing"

	"reasonix/internal/base/testenv"
	"reasonix/internal/contract/config"
	"reasonix/internal/contract/event"
	"reasonix/internal/ext/extension/uihub"
	"reasonix/internal/session/control"
)

// The workbench count rides the runtime view, not whichever pane a window is
// looking at, so a background pane's row carries the same number its own tab
// would. A browser tab counts through the same field; only an extension page is
// opened here because a tab needs a live browser engine.
func TestHubRuntimeViewCountsWorkbenchSurfaces(t *testing.T) {
	t.Setenv("REASONIX_HOME", testenv.TempDir(t))
	root := testenv.TempDir(t)
	h := NewHub(HubOptions{})
	ctrl := control.New(control.Options{WorkspaceRoot: root, SessionDir: SessionDirFor(root)})
	t.Cleanup(ctrl.Close)
	ui := uihub.New(uihub.Options{SessionID: "sess-1", Generation: 1, Emit: func(event.Event) {}})
	for _, plugin := range []struct{ id, entry string }{{"alpha", "board"}, {"beta", "log"}} {
		err := ui.DeclarePages(plugin.id, []uihub.PageDecl{{ID: plugin.entry, Title: plugin.id, Entry: plugin.entry + ".js"}})
		if err != nil {
			t.Fatalf("DeclarePages %s: %v", plugin.id, err)
		}
	}
	ctrl.SetExtensionUI(ui)
	bc := NewBroadcaster()
	rt, err := h.Adopt(New(ctrl, bc, config.ServeConfig{}), bc)
	if err != nil {
		t.Fatalf("adopt: %v", err)
	}
	srv := httptest.NewServer(operatorHandler(h))
	defer srv.Close()

	count := func() any {
		t.Helper()
		rows := hubGet[[]map[string]any](t, srv, "/runtimes")
		if len(rows) != 1 || rows[0]["id"] != rt.ID {
			t.Fatalf("/runtimes = %+v, want the one runtime", rows)
		}
		return rows[0]["surfaces"]
	}
	// Absent, not zero: an older window reads a missing key as no badge, where a
	// literal 0 would be an answer it cannot tell from a kernel that never said.
	if got := count(); got != nil {
		t.Fatalf("surfaces = %v, want the key absent with nothing open", got)
	}
	if err := ui.OpenPage("alpha", "board", ""); err != nil {
		t.Fatalf("OpenPage alpha: %v", err)
	}
	if got := count(); got != float64(1) {
		t.Fatalf("surfaces = %v, want 1 after one page opened", got)
	}
	if err := ui.OpenPage("beta", "log", ""); err != nil {
		t.Fatalf("OpenPage beta: %v", err)
	}
	if got := count(); got != float64(2) {
		t.Fatalf("surfaces = %v, want 2 after a second page opened", got)
	}
	// Closing is subtracted by the same view, so the badge cannot outlive its tab.
	if err := ui.ClosePage("alpha", "board", ""); err != nil {
		t.Fatalf("ClosePage alpha: %v", err)
	}
	if got := count(); got != float64(1) {
		t.Fatalf("surfaces = %v, want 1 after one page closed", got)
	}
}

// Which requests rebuild the sidebar rows is a structural answer about the
// route, so the workbench's own open and close count as a tree write while the
// reads beside them — and a page's traffic — do not.
func TestTreeWriteCountsWorkbenchOpenAndClose(t *testing.T) {
	for _, path := range []string{
		"/browser/open", "/browser/close",
		"/extensions/pages/open", "/extensions/pages/close",
		"/rt/r7/browser/open", "/rt/r7/extensions/pages/close",
	} {
		if !treeWrite(path) {
			t.Fatalf("treeWrite(%q) = false, want a pane refresh", path)
		}
	}
	for _, path := range []string{
		"/browser/tabs", "/browser/screenshot", "/extensions/surfaces",
		"/extensions/pages", "/rt/r7/browser/tabs", "/rt/r7/read",
	} {
		if treeWrite(path) {
			t.Fatalf("treeWrite(%q) = true, want no refresh", path)
		}
	}
}
