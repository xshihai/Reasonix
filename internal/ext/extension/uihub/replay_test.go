package uihub

import (
	"context"
	"errors"
	"strings"
	"testing"

	"reasonix/internal/contract/event"
	"reasonix/internal/ext/extension/protocol"
)

func TestPublishedSurfacesReplayLatestRedactedState(t *testing.T) {
	h := newTestHub(&eventRecorder{})
	for _, text := range []string{"old", "api_key=sk-abcdef1234567890SECRETKEY"} {
		publishRaw(t, h, "alpha", protocol.UIPublishParams{SurfaceID: "view", SessionID: "sess-1", Generation: 7, Kind: protocol.UISurfaceView,
			Payload: mustRaw(t, map[string]any{"body": []map[string]any{{"kind": "text", "value": text}}})})
	}
	got := h.Surfaces()
	if len(got) != 1 || got[0].View == nil || strings.Contains(got[0].View.Body[0].Value, "SECRETKEY") {
		t.Fatalf("snapshot: %+v", got)
	}
	got[0].View.Body[0].Value = "mutated by reader"
	if h.Surfaces()[0].View.Body[0].Value == "mutated by reader" {
		t.Fatal("snapshot aliases live state")
	}
	h.BindGeneration("sess-1", 8)
	expired := h.Surfaces()
	if len(expired) != 1 || expired[0].Code != event.SurfaceExpired || expired[0].View != nil {
		t.Fatalf("old generation stays actionable: %+v", expired)
	}
	stale, err := h.HandlerFor("alpha").Publish(context.Background(), protocol.UIPublishParams{SurfaceID: "view", SessionID: "sess-1", Generation: 7, Kind: protocol.UISurfaceView, Payload: mustRaw(t, map[string]any{"body": []any{}})})
	if err != nil || stale.Accepted || h.Surfaces()[0].Code != event.SurfaceExpired {
		t.Fatalf("stale publication revived surface: %+v %v", stale, err)
	}
	h.BindGeneration("sess-2", 9)
	if len(h.Surfaces()) != 0 {
		t.Fatal("surface crossed into another session")
	}
}

func TestSurfaceReplayExcludesTransientNotifications(t *testing.T) {
	h := newTestHub(&eventRecorder{})
	publishRaw(t, h, "alpha", protocol.UIPublishParams{SurfaceID: "toast", SessionID: "sess-1", Generation: 7, Kind: protocol.UISurfaceNotification, Payload: mustRaw(t, map[string]any{"title": "once"})})
	if len(h.Surfaces()) != 0 {
		t.Fatal("notification replays")
	}
}

func TestDeclaredPageIsACatalogEntryNotASessionSurface(t *testing.T) {
	h := newTestHub(&eventRecorder{})
	h.HandlerFor("alpha")
	if err := h.DeclarePages("alpha", []PageDecl{{ID: "board", Title: "Board", Entry: "web/index.html", Icon: "plug"}}); err != nil {
		t.Fatalf("DeclarePages: %v", err)
	}
	if got := h.Surfaces(); len(got) != 0 {
		t.Fatalf("a declared page opened itself: %+v", got)
	}
	pages := h.Pages()
	if len(pages) != 1 || pages[0].PluginID != "alpha" || pages[0].SurfaceID != "board" || pages[0].Title != "Board" || pages[0].Entry != "web/index.html" || pages[0].Icon != "plug" {
		t.Fatalf("catalog: %+v", pages)
	}
}

func TestManuallyOpenedPageIsReplayableAndStaysInItsConversation(t *testing.T) {
	h := newTestHub(&eventRecorder{})
	h.HandlerFor("alpha")
	if err := h.DeclarePages("alpha", []PageDecl{{ID: "board", Title: "Board", Entry: "web/index.html", Icon: "plug"}}); err != nil {
		t.Fatalf("DeclarePages: %v", err)
	}
	if err := h.OpenPage("alpha", "board", "sess-1"); err != nil {
		t.Fatalf("OpenPage: %v", err)
	}
	page := func(t *testing.T) event.ExtensionSurfacePayload {
		t.Helper()
		got := h.Surfaces()
		if len(got) != 1 || got[0].PluginID != "alpha" || got[0].SurfaceID != "board" {
			t.Fatalf("snapshot: %+v", got)
		}
		return got[0]
	}
	if p := page(t); p.Code != "" || p.Kind != event.ExtensionSurfaceView || p.View == nil || p.View.Entry != "web/index.html" ||
		p.View.Slot != protocol.PageSlot || p.View.Title != "Board" || p.SessionID != "sess-1" || p.Generation != 7 {
		t.Fatalf("opened page: %+v", p)
	}
	// A host-owned open survives an extension generation; a conversation switch
	// takes it with the session, and does not reopen it in the next one.
	h.BindGeneration("sess-1", 8)
	if p := page(t); p.Code != "" || p.Generation != 8 {
		t.Fatalf("generation lost the open page: %+v", p)
	}
	h.BindGeneration("sess-2", 9)
	if got := h.Surfaces(); len(got) != 0 {
		t.Fatalf("open page crossed sessions: %+v", got)
	}
	if err := h.OpenPage("alpha", "board", "sess-1"); !errors.Is(err, ErrPageUnavailable) {
		t.Fatalf("open in an unbound session: %v", err)
	}
}

func TestClosingAPageRemovesItsReplayRecord(t *testing.T) {
	h := newTestHub(&eventRecorder{})
	h.HandlerFor("alpha")
	if err := h.DeclarePages("alpha", []PageDecl{{ID: "board", Title: "Board", Entry: "web/index.html", Icon: "plug"}}); err != nil {
		t.Fatalf("DeclarePages: %v", err)
	}
	if err := h.OpenPage("alpha", "board", "sess-1"); err != nil {
		t.Fatalf("OpenPage: %v", err)
	}
	publishRaw(t, h, "alpha", protocol.UIPublishParams{SurfaceID: "board", SessionID: "sess-1", Generation: 7, Kind: protocol.UISurfaceView,
		Payload: mustRaw(t, protocol.UIViewPayload{Slot: protocol.PageSlot, Entry: "web/index.html", Title: "Published title", Body: []protocol.UINode{}})})
	if got := h.Surfaces(); len(got) != 1 || got[0].View == nil || got[0].View.Title != "Published title" {
		t.Fatalf("publication did not replace the open record: %+v", got)
	}
	if err := h.ClosePage("alpha", "board", "sess-1"); err != nil {
		t.Fatalf("ClosePage: %v", err)
	}
	if got := h.Surfaces(); len(got) != 0 {
		t.Fatalf("closed page replayed: %+v", got)
	}
}

func TestAPublishedPageExpiresWithoutADeclaredFallback(t *testing.T) {
	h := newTestHub(&eventRecorder{})
	h.HandlerFor("alpha")
	if err := h.DeclarePages("alpha", []PageDecl{{ID: "board", Title: "Board", Entry: "web/index.html", Icon: "plug"}}); err != nil {
		t.Fatalf("DeclarePages: %v", err)
	}
	publishRaw(t, h, "alpha", protocol.UIPublishParams{SurfaceID: "board", SessionID: "sess-1", Generation: 7, Kind: protocol.UISurfaceView,
		Payload: mustRaw(t, protocol.UIViewPayload{Slot: protocol.PageSlot, Entry: "web/index.html", Title: "Published title", Body: []protocol.UINode{}})})
	h.ClientCrashed("alpha")
	got := h.Surfaces()
	if len(got) != 1 || got[0].Code != event.SurfaceExpired || got[0].View != nil {
		t.Fatalf("crash did not retire the publication: %+v", got)
	}
	h.RetainPages(nil)
	if got := h.Surfaces(); len(got) != 1 || got[0].Code != event.SurfaceExpired {
		t.Fatalf("a plugin without a sidecar kept its page: %+v", got)
	}
}

func TestForgetSurfacesDropsTheConversationLeftBehind(t *testing.T) {
	h := newTestHub(&eventRecorder{})
	publishRaw(t, h, "alpha", protocol.UIPublishParams{SurfaceID: "view", SessionID: "sess-1", Generation: 7, Kind: protocol.UISurfaceView,
		Payload: mustRaw(t, map[string]any{"body": []map[string]any{{"kind": "text", "value": "once"}}})})
	h.ForgetSurfaces()
	if got := h.Surfaces(); len(got) != 0 {
		t.Fatalf("surface outlived its conversation: %+v", got)
	}
	if stale := h.HandlerFor("alpha"); stale == nil {
		t.Fatal("forgetting surfaces unbound the client")
	}
}

func TestCrashedSurfaceNeedsRepublishingBeforeItCanRevive(t *testing.T) {
	h := newTestHub(&eventRecorder{})
	params := protocol.UIPublishParams{SurfaceID: "view", SessionID: "sess-1", Generation: 7, Kind: protocol.UISurfaceView, Payload: mustRaw(t, map[string]any{"body": []map[string]any{{"kind": "text", "value": "once"}}})}
	publishRaw(t, h, "alpha", params)
	h.ClientCrashed("alpha")
	h.HandlerFor("alpha")
	if h.Surfaces()[0].Code != event.SurfaceExpired {
		t.Fatal("reconnecting revived an old publication")
	}
	publishRaw(t, h, "alpha", params)
	if h.Surfaces()[0].Code != "" {
		t.Fatal("a new accepted publication did not replace expiry")
	}
}

func TestADeclaredPageStillOpensAfterItsSidecarCrashes(t *testing.T) {
	h := newTestHub(&eventRecorder{})
	h.HandlerFor("alpha")
	if err := h.DeclarePages("alpha", []PageDecl{{ID: "board", Title: "Board", Entry: "web/index.html"}}); err != nil {
		t.Fatalf("DeclarePages: %v", err)
	}
	h.ClientCrashed("alpha")
	if err := h.OpenPage("alpha", "board", ""); err != nil {
		t.Fatalf("a static page should still open: %v", err)
	}
	if got := h.Surfaces(); len(got) != 1 || got[0].View == nil {
		t.Fatalf("open page after crash: %+v", got)
	}
}
