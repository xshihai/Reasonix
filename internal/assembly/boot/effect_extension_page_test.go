package boot

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"reasonix/internal/contract/event"
	"reasonix/internal/ext/extension/protocol"
	"reasonix/internal/ext/extension/uihub"
)

func mustUIRaw(t *testing.T, v any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return raw
}

// A declared page is a catalog entry: it becomes a session surface only when
// the user opens it, and then replays with that conversation.
func TestEffectDeclaredPageOpensOnDemand(t *testing.T) {
	rec := &uiSinkRecorder{}
	res := bootWithFakeUIPlugin(t, "declared-page", map[string]any{
		"capabilities": []string{"ui"},
		"env":          map[string]string{bootFakeEnvInitResult: `{"protocolVersion":"2","name":"declared-page","version":"1.0.0","stateSchemaVersion":0}`},
		"ui": map[string]any{"surfaces": []map[string]any{
			{"id": "board", "title": "Declared board", "placement": "workbench", "render": "web", "entry": "web/index.html"},
		}},
	}, event.FuncSink(rec.emit))

	catalog := res.Controller.ExtensionPages()
	if len(catalog) != 1 || catalog[0].PluginID != "declared-page" || catalog[0].SurfaceID != "board" || catalog[0].Entry != "web/index.html" {
		t.Fatalf("catalog: %+v", catalog)
	}
	if snapshot := res.Controller.ExtensionSurfaces(); len(snapshot) != 0 {
		t.Fatalf("declaration opened itself: %+v", snapshot)
	}

	rec.mu.Lock()
	before := len(rec.events)
	rec.mu.Unlock()
	if err := res.Controller.OpenExtensionPage("declared-page", "board"); err != nil {
		t.Fatalf("OpenExtensionPage: %v", err)
	}
	page := func(t *testing.T) event.ExtensionSurfacePayload {
		t.Helper()
		snapshot := res.Controller.ExtensionSurfaces()
		if len(snapshot) != 1 || snapshot[0].PluginID != "declared-page" || snapshot[0].SurfaceID != "board" {
			t.Fatalf("controller snapshot: %+v", snapshot)
		}
		return snapshot[0]
	}
	if p := page(t); p.Code != "" || p.View == nil || p.View.Entry != "web/index.html" || p.View.Title != "Declared board" {
		t.Fatalf("opened page did not replay: %+v", p)
	}

	rec.mu.Lock()
	published := len(rec.events) - before
	rec.mu.Unlock()
	if published != 1 {
		t.Fatalf("opening emitted %d live extension events, want 1", published)
	}

	h := res.ExtensionUI
	if result, err := h.HandlerFor("declared-page").Publish(context.Background(), protocol.UIPublishParams{
		SessionID: h.SessionID(), Generation: h.Generation(), SurfaceID: "board", Kind: protocol.UISurfaceView,
		Payload: mustUIRaw(t, protocol.UIViewPayload{Slot: protocol.PageSlot, Entry: "web/index.html", Title: "Published board", Body: []protocol.UINode{}}),
	}); err != nil || !result.Accepted {
		t.Fatalf("publication: %+v %v", result, err)
	}
	if p := page(t); p.View.Title != "Published board" {
		t.Fatalf("publication did not take the tab: %+v", p)
	}

	// Leaving the conversation drops the published page. The catalog remains,
	// so the user can open it again in the next conversation.
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	res.Controller.SetSessionPath(filepath.Join(dir, "another-session.jsonl"))
	if snapshot := res.Controller.ExtensionSurfaces(); len(snapshot) != 0 {
		t.Fatalf("open page crossed conversations: %+v", snapshot)
	}
	if err := res.Controller.CloseExtensionPage("declared-page", "board"); err != nil && err != uihub.ErrPageUnavailable {
		t.Fatalf("close in a new conversation: %v", err)
	}
	if err := res.Controller.OpenExtensionPage("declared-page", "board"); err != nil {
		t.Fatalf("reopen in the new conversation: %v", err)
	}
	if p := page(t); p.Code != "" || p.View.Title != "Declared board" {
		t.Fatalf("reopened page: %+v", p)
	}
}
