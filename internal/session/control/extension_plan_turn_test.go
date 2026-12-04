package control

import (
	"context"
	"strings"
	"testing"

	"reasonix/internal/contract/event"
	"reasonix/internal/contract/planmode"
	"reasonix/internal/contract/provider"
	"reasonix/internal/contract/tool"
	"reasonix/internal/ext/extension/protocol"
	"reasonix/internal/runtime/agent"
	"reasonix/internal/state/sessioninbox"
	"reasonix/internal/state/sessionstore"
)

// A prompt an extension queues with the plan mode has to keep that intent across
// the durable queue: the item is dispatched into a turn long after the call that
// queued it, so the mode belongs to the item, not to the session setting.
func TestAnExtensionPromptWithPlanModeQueuesThePlanWorkflow(t *testing.T) {
	c, r := heldController(t)
	startTurn(t, c, r)

	if err := c.QueueExtensionPromptWithMode("mod-x", "plan this story", protocol.SubmitPlanMode); err != nil {
		t.Fatalf("QueueExtensionPromptWithMode: %v", err)
	}
	if err := c.QueueExtensionPrompt("mod-x", "just do it"); err != nil {
		t.Fatalf("QueueExtensionPrompt: %v", err)
	}

	var planMode, plain string
	for _, it := range c.InboxSnapshot().Items {
		if !strings.HasPrefix(it.Source, "extension:") {
			continue
		}
		_, env, err := c.ReadInboxItem(it.ID)
		if err != nil {
			t.Fatalf("ReadInboxItem(%s): %v", it.ID, err)
		}
		if strings.Contains(env.SubmitText, "plan this story") {
			planMode = env.WorkflowMode
		} else {
			plain = env.WorkflowMode
		}
	}
	if planMode != sessioninbox.WorkflowPlan {
		t.Fatalf("the plan-mode item carries WorkflowMode %q, want %q", planMode, sessioninbox.WorkflowPlan)
	}
	if plain != "" {
		t.Fatalf("the ordinary item carries WorkflowMode %q, want empty", plain)
	}
}

func TestWorkflowModeForNamesOnlyThePlanMode(t *testing.T) {
	if got := workflowModeFor(protocol.SubmitPlanMode); got != sessioninbox.WorkflowPlan {
		t.Fatalf("workflowModeFor(plan) = %q, want %q", got, sessioninbox.WorkflowPlan)
	}
	for _, mode := range []protocol.PromptSubmitMode{"", protocol.PromptSubmitMode("other")} {
		if got := workflowModeFor(mode); got != "" {
			t.Fatalf("workflowModeFor(%q) = %q, want empty", mode, got)
		}
	}
}

// A turn flagged to plan drives the shared lifecycle: the marker reaches the
// model, the plan is gated for approval, and once the turn returns the session is
// back outside the workflow — a plugin asking to plan cannot leave the user's
// setting flipped.
func TestATurnFlaggedPlanEntersAndLeavesTheSharedLifecycle(t *testing.T) {
	prov := &scriptedTurns{turns: [][]provider.Chunk{
		textTurn("Plan:\n1. Add the field\n2. Wire it\n3. Test it"),
		textTurn("Done — implemented the plan."),
	}}
	ag := agent.New(prov, tool.NewRegistry(), sessionstore.NewSession(""), agent.Options{}, event.Discard)

	approvalID := make(chan string, 1)
	var seeded bool
	c := New(Options{
		Runner:   ag,
		Executor: ag,
		Sink: event.FuncSink(func(e event.Event) {
			switch e.Kind {
			case event.ApprovalRequest:
				approvalID <- e.Approval.ID
			case event.ToolDispatch:
				if e.Tool.ID == "plan-seed" {
					seeded = true
				}
			}
		}),
	})
	t.Cleanup(c.Close)
	if c.PlanPhase() != planmode.Inactive {
		t.Fatalf("a fresh controller is %v, want inactive", c.PlanPhase())
	}

	go func() { c.Approve(<-approvalID, true, false, false) }()

	input := "implement the story"
	// Mirrors what prepareInboxRun does for a plan-mode item: the lifecycle is
	// entered around the turn and left when the turn returns.
	if err := func() error {
		defer c.enterPlanTurn(true)()
		return c.runOneTurn(context.Background(), orchestratedTurn{input: input, raw: input})
	}(); err != nil {
		t.Fatalf("runOneTurn: %v", err)
	}

	msgs := ag.Session().Messages
	if got := sessionstore.StripTransientUserBlocks(firstUserMessage(msgs)); !strings.HasPrefix(got, PlanModeMarker) {
		t.Fatalf("first model input = %q, want the plan marker prefixed", got)
	}
	if !seeded {
		t.Fatal("the approved plan should seed the task list")
	}
	if c.PlanPhase() != planmode.Inactive {
		t.Fatalf("plan phase after the turn = %v, want inactive", c.PlanPhase())
	}
	if c.PlanMode() {
		t.Fatal("plan mode is still on after a plugin-only planning turn")
	}
}

// The other button sends the same prompt with no mode: nothing about the plan
// workflow may engage, so the marker stays off and no approval card opens.
func TestATurnWithoutTheFlagNeverEntersPlanning(t *testing.T) {
	prov := &scriptedTurns{turns: [][]provider.Chunk{
		textTurn("Shipped it."),
	}}
	ag := agent.New(prov, tool.NewRegistry(), sessionstore.NewSession(""), agent.Options{}, event.Discard)

	var approval bool
	c := New(Options{
		Runner:   ag,
		Executor: ag,
		Sink: event.FuncSink(func(e event.Event) {
			if e.Kind == event.ApprovalRequest {
				approval = true
			}
		}),
	})
	t.Cleanup(c.Close)

	input := "just do it"
	if err := c.runOneTurn(context.Background(), orchestratedTurn{input: input, raw: input}); err != nil {
		t.Fatalf("runOneTurn: %v", err)
	}

	msgs := ag.Session().Messages
	if strings.Contains(firstUserMessage(msgs), PlanModeMarker) {
		t.Fatal("an unflagged turn carried the plan marker")
	}
	if approval {
		t.Fatal("an unflagged turn opened a plan approval card")
	}
	if c.PlanPhase() != planmode.Inactive {
		t.Fatalf("plan phase after an unflagged turn = %v, want inactive", c.PlanPhase())
	}
}
