package boot

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"reasonix/internal/contract/event"
	"reasonix/internal/contract/provider"
)

// An extension's prompt to a fresh pane opens a turn of its own. A client that
// watches it needs the same identity a real turn carries — which message it is
// about and what was said — or the conversation shows answer text with nothing
// above it, and a new pane stays on its empty start state while it waits.
func TestEffectAnExtensionTurnAnnouncesTheMessageItIsAbout(t *testing.T) {
	isolateConfigHome(t)
	dir := robustTempDir(t)
	t.Chdir(dir)
	kind := uniqueKind("extension-turn-start")
	rec := &effectRecordingProvider{}
	provider.Register(kind, func(provider.Config) (provider.Provider, error) { return rec, nil })
	writeFile(t, dir, "reasonix.toml", "default_model = \"test-model\"\n[agent]\nsystem_prompt = \"BASE\"\n[[providers]]\nname = \"test-model\"\nkind = \""+kind+"\"\nmodel = \"x\"\n")
	approveWorkspace(t, dir)
	var mu sync.Mutex
	var start *event.Event
	done := make(chan struct{})
	var once sync.Once
	sink := event.FuncSink(func(e event.Event) {
		if e.Kind == event.TurnStarted {
			mu.Lock()
			if start == nil {
				cp := e
				start = &cp
			}
			mu.Unlock()
		}
		if e.Kind == event.TurnDone {
			once.Do(func() { close(done) })
		}
	})
	ctrl, err := Build(context.Background(), Options{Sink: sink})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	defer ctrl.Close()
	ctrl.EnsureSessionPath()
	if err := ctrl.QueueExtensionPrompt("tapd", "story #42: ship it"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("the extension turn never finished")
	}
	mu.Lock()
	defer mu.Unlock()
	if start == nil {
		t.Fatal("the extension turn announced no start")
	}
	if start.MsgIndex == nil || start.AuthoredTurn == nil {
		t.Fatalf("the extension turn's start named no message: %+v", start)
	}
	if !strings.Contains(start.Text, "ship it") {
		t.Fatalf("the extension turn's start carried no text to draw: %q", start.Text)
	}
}
