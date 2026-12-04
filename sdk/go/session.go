package extension

import (
	"context"
	"errors"
	"strings"
)

// HostSession queues work into the conversation the host started this runtime
// for. It needs the session.submit capability, and a context the SDK passed to
// a callback: the text reaches the model as this extension's own words, never
// as the user's, and under the session's own approvals.
type HostSession struct{}

// SubmitPrompt queues one prompt. refused names why the host declined it
// ("submit_per_turn", "submit_bytes", "no_session") and is empty once queued.
func (s HostSession) SubmitPrompt(ctx context.Context, text string) (refused string, err error) {
	return s.submit(ctx, text, "")
}

// SubmitWithMode queues one prompt under a workflow mode. PromptSubmitPlan
// runs that prompt as a planning turn whatever the session has set; an empty
// mode is SubmitPrompt.
func (s HostSession) SubmitWithMode(ctx context.Context, text string, mode PromptSubmitMode) (refused string, err error) {
	return s.submit(ctx, text, mode)
}

func (HostSession) submit(ctx context.Context, text string, mode PromptSubmitMode) (refused string, err error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", errors.New("extension: a prompt needs text")
	}
	raw, err := serverFrom(ctx).callHost(ctx, MethodHostPromptSubmit, PromptSubmitParams{Text: text, Mode: mode})
	if err != nil {
		return "", err
	}
	var result PromptSubmitResult
	if err := strictDecode(raw, &result); err != nil {
		return "", err
	}
	if !result.Queued && result.Refused == "" {
		return "refused", nil
	}
	return result.Refused, nil
}
