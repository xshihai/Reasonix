package boot

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"reasonix/internal/contract/event"
	"reasonix/internal/contract/planmode"
	"reasonix/internal/contract/provider"
	"reasonix/internal/ext/extension/protocol"
)

// A plugin that queues one story to plan has to reach the model as a planning
// turn through the whole assembly: the marker is what tells the model the host
// will refuse writes until the user approves, and only the real boot.Build path
// proves the submit mode survives the durable queue into that turn.
func TestEffectAnExtensionPlanTurnReachesTheModelWithTheMarker(t *testing.T) {
	isolateConfigHome(t)
	dir := robustTempDir(t)
	t.Chdir(dir)
	kind := uniqueKind("extension-plan-turn")
	rec := &effectRecordingProvider{}
	provider.Register(kind, func(provider.Config) (provider.Provider, error) { return rec, nil })
	writeFile(t, dir, "reasonix.toml", "default_model = \"test-model\"\n[agent]\nsystem_prompt = \"BASE\"\n[[providers]]\nname = \"test-model\"\nkind = \""+kind+"\"\nmodel = \"x\"\n")
	approveWorkspace(t, dir)

	approval := make(chan string, 1)
	done := make(chan struct{})
	var once sync.Once
	sink := event.FuncSink(func(e event.Event) {
		switch e.Kind {
		case event.ApprovalRequest:
			approval <- e.Approval.ID
		case event.TurnDone:
			once.Do(func() { close(done) })
		}
	})
	ctrl, err := Build(context.Background(), Options{Sink: sink})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	defer ctrl.Close()
	ctrl.EnsureSessionPath()
	// Approving hands the plan to the executor, which ends the turn and fires TurnDone.
	go func() {
		if id := <-approval; id != "" {
			ctrl.Approve(id, true, false, false)
		}
	}()

	if err := ctrl.QueueExtensionPromptWithMode("tapd", "story #42: plan this", protocol.SubmitPlanMode); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("the extension planning turn never finished")
	}

	reqs := rec.requests()
	if len(reqs) == 0 {
		t.Fatal("no provider request reached the runner")
	}
	// The planning round is the first request; its user turn carries the marker.
	if !requestMessageContains(reqs[0].Messages, provider.RoleUser, planmode.Marker) {
		var user strings.Builder
		for _, m := range reqs[0].Messages {
			if m.Role == provider.RoleUser {
				user.WriteString(m.Content)
			}
		}
		t.Fatalf("the extension plan turn reached the model without the plan marker:\n%s", user.String())
	}
}
