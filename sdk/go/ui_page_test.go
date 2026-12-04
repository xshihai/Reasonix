package extension

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// A page is published as a view that names an entry and no body: the desktop
// serves the file from the plugin's own origin and shows it as a workbench tab.
func TestPublishPageCarriesTheEntryAndNoBody(t *testing.T) {
	host, err := uiCall(t, func(ctx context.Context) error {
		_, pubErr := HostUI{}.PublishPage(ctx, "s1", 3, "board", "TAPD 看板", "web/index.html")
		return pubErr
	})
	if err != nil {
		t.Fatalf("PublishPage: %v", err)
	}
	var params struct {
		SurfaceID  string          `json:"surfaceId"`
		SessionID  string          `json:"sessionId"`
		Generation uint64          `json:"generation"`
		Kind       string          `json:"kind"`
		Payload    json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal(lastRawParams(t, host, MethodHostUIPublish), &params); err != nil {
		t.Fatalf("decode publish params: %v", err)
	}
	if params.Kind != string(UISurfaceView) || params.SurfaceID != "board" || params.SessionID != "s1" || params.Generation != 3 {
		t.Fatalf("publish envelope = %+v", params)
	}
	var view UIViewPayload
	if err := json.Unmarshal(params.Payload, &view); err != nil {
		t.Fatalf("decode view payload: %v", err)
	}
	if view.Slot != UISlotWorkbench || view.Entry != "web/index.html" || view.Title != "TAPD 看板" || len(view.Body) != 0 {
		t.Fatalf("view = %+v", view)
	}
}

// The plugin cannot name a page outside itself: the entry is the one thing the
// host later resolves against the plugin root, so it is held here too.
func TestPublishPageRefusesAnEntryThatCouldClimbOut(t *testing.T) {
	for _, entry := range []string{"", "../secrets.json", "/etc/passwd", "web\\index.html", "https://example.com/x"} {
		_, err := HostUI{}.PublishPage(context.Background(), "s1", 1, "board", "x", entry)
		if err == nil {
			t.Errorf("entry %q was accepted", entry)
		} else if !strings.Contains(err.Error(), "entry") {
			t.Errorf("entry %q failed for the wrong reason: %v", entry, err)
		}
	}
}

// A tree and a page are different jobs; a view claiming both has no single
// answer to "what draws this".
func TestPublishViewRefusesABodyAndAnEntry(t *testing.T) {
	err := HostUI{}.PublishView(context.Background(), "s1", 1, "board", UIViewPayload{
		Slot: UISlotWorkbench, Entry: "web/index.html", Body: []UINode{{Kind: "divider"}},
	})
	if err == nil {
		t.Fatal("a view carried both a body and an entry")
	}
}
