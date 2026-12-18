package boot

import (
	"context"
	"errors"
	"strings"
	"testing"

	"reasonix/internal/ext/extension/protocol"
	"reasonix/internal/session/control"
)

// A submit the host cannot queue has to carry why: the page shows this sentence
// and nothing else, so a bare "could not be queued" leaves the operator with no
// next step and no way to report the failure.
func TestSubmitPromptSaysWhyTheQueueRefusedIt(t *testing.T) {
	isolateConfigHome(t)
	dir := robustTempDir(t)
	t.Chdir(dir)
	writeFile(t, dir, "reasonix.toml", `
default_model = "test-model"

[agent]
system_prompt = "BASE"

[[providers]]
name = "test-model"
kind = "openai"
base_url = "https://example.invalid"
model = "x"
api_key_env = "REASONIX_TEST_KEY_UNSET"
`)
	approveWorkspace(t, dir)
	ctrl, err := Build(context.Background(), Options{})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	defer ctrl.Close()
	ctrl.EnsureSessionPath()

	s := extensionSession{ctrl: func() *control.Controller { return ctrl }}
	_, err = s.SubmitPrompt(context.Background(), "tapd", protocol.PromptSubmitParams{Text: "   "})
	var protocolErr *protocol.ProtocolError
	if !errors.As(err, &protocolErr) {
		t.Fatalf("submit = %v, want a protocol error", err)
	}
	if !strings.Contains(protocolErr.Message, "must have text") {
		t.Fatalf("the refusal hides its cause: %q", protocolErr.Message)
	}
}
