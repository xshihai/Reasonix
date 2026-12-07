package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"strings"

	extension "github.com/xshihai/Reasonix/sdk/go"
)

const (
	pluginName    = "tapd"
	pluginVersion = "0.1.0"
)

// promptSubmitter queues a prompt into the current conversation; it is what
// extension.HostSession does, behind an interface a test can answer.
type promptSubmitter interface {
	SubmitWithMode(ctx context.Context, text string, mode extension.PromptSubmitMode) (refused string, err error)
}

// app serves both doors to the same data: the tools the model calls and the
// RPC the workbench page calls. The page is declared in the manifest and opened
// from the workbench; this runtime only has to answer it.
type app struct {
	client  *client
	session promptSubmitter
}

// list answers from TAPD and reports missing credentials as an error.
func (a *app) list(ctx context.Context, in listArgs) (listResult, error) {
	if !a.client.configured() {
		return listResult{}, errors.New("请配置 TAPD_ACCESS_TOKEN，并重启插件")
	}
	return a.client.stories(ctx, in)
}

func (a *app) story(ctx context.Context, id, workspace string) (story, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return story{}, errors.New("a story id is required")
	}
	if !a.client.configured() {
		return story{}, errors.New("请配置 TAPD_ACCESS_TOKEN，并重启插件")
	}
	return a.client.story(ctx, id, workspace)
}

// send puts one story in front of the model of the conversation the host
// started this runtime for.
func (a *app) send(ctx context.Context, id, text string, mode extension.PromptSubmitMode) (map[string]any, error) {
	prompt := strings.TrimSpace(text)
	if prompt == "" {
		s, err := a.story(ctx, id, "")
		if err != nil {
			return nil, err
		}
		prompt = promptFor(s)
	}
	refused, err := a.session.SubmitWithMode(ctx, prompt, mode)
	if err != nil {
		return nil, err
	}
	return map[string]any{"queued": refused == "", "refused": refused, "prompt": prompt}, nil
}

// decode reads one page call's arguments. A frame that is not the object the
// method expects answers invalid_params with the parser's own words, so the
// page shows what was wrong rather than the SDK's frozen generic message.
func decode(args json.RawMessage, v any) error {
	if len(bytes.TrimSpace(args)) == 0 {
		return nil
	}
	if err := json.Unmarshal(args, v); err != nil {
		return &extension.ProtocolError{Reason: extension.ErrInvalidParams,
			Message: "arguments must be a JSON object: " + err.Error()}
	}
	return nil
}

// upstream marks a handler's own failure as the runtime's refusal for this one
// call. The SDK freezes an unwrapped error to the generic "internal" reason,
// which is how a page ended up showing a bare status instead of "please
// configure TAPD_*" — the real reason reached only this process's stderr.
// An error that already names a reason (a bad argument frame) is left alone.
func upstream(err error) error {
	var protocolErr *extension.ProtocolError
	if errors.As(err, &protocolErr) {
		return err
	}
	return &extension.ProtocolError{Reason: extension.ErrRpcUpstream, Message: err.Error()}
}

// upstreamRPC wraps every page-facing handler so its failure travels as a
// reason the page can read, not as the SDK's internal fallback.
func upstreamRPC(handlers map[string]extension.RPCHandler) map[string]extension.RPCHandler {
	out := make(map[string]extension.RPCHandler, len(handlers))
	for name, run := range handlers {
		out[name] = func(ctx context.Context, args json.RawMessage) (any, error) {
			result, err := run(ctx, args)
			if err != nil {
				return nil, upstream(err)
			}
			return result, nil
		}
	}
	return out
}

// decodeList is decode plus the clamps the TAPD endpoint documents.
func decodeList(args json.RawMessage) (listArgs, error) {
	var in listArgs
	err := decode(args, &in)
	return in, err
}

func (a *app) tools() map[string]extension.ToolFunc {
	return map[string]extension.ToolFunc{
		"tapd_query_stories": func(ctx context.Context, args json.RawMessage) (string, error) {
			in, err := decodeList(args)
			if err != nil {
				return "", err
			}
			out, err := a.list(ctx, in)
			if err != nil {
				return "", err
			}
			return encode(out), nil
		},
		"tapd_get_story": func(ctx context.Context, args json.RawMessage) (string, error) {
			var in struct {
				ID          string `json:"id"`
				WorkspaceID string `json:"workspaceId"`
			}
			if err := decode(args, &in); err != nil {
				return "", err
			}
			out, err := a.story(ctx, in.ID, in.WorkspaceID)
			if err != nil {
				return "", err
			}
			return encode(map[string]any{"source": a.source(), "story": out}), nil
		},
	}
}

func (a *app) rpc() map[string]extension.RPCHandler {
	return upstreamRPC(map[string]extension.RPCHandler{
		"tapd.projects": func(ctx context.Context, args json.RawMessage) (any, error) {
			if err := decode(args, &struct{}{}); err != nil {
				return nil, err
			}
			if !a.client.configured() {
				return nil, errors.New("请配置 TAPD_ACCESS_TOKEN，并重启插件")
			}
			projects, err := a.client.projects(ctx)
			if err != nil {
				return nil, err
			}
			return map[string]any{"projects": projects}, nil
		},
		"tapd.work": func(ctx context.Context, args json.RawMessage) (any, error) {
			var in struct {
				Page          int    `json:"page"`
				Limit         int    `json:"limit"`
				WorkspaceID   string `json:"workspaceId"`
				Status        string `json:"status"`
				PriorityLabel string `json:"priorityLabel"`
			}
			if err := decode(args, &in); err != nil {
				return nil, err
			}
			return a.work(ctx, in.Page, in.Limit, in.WorkspaceID, workFilter{Status: in.Status, PriorityLabel: in.PriorityLabel})
		},
		"tapd.item": func(ctx context.Context, args json.RawMessage) (any, error) {
			var in struct {
				Type        string `json:"type"`
				ID          string `json:"id"`
				WorkspaceID string `json:"workspaceId"`
			}
			if err := decode(args, &in); err != nil {
				return nil, err
			}
			return a.item(ctx, in.Type, in.ID, in.WorkspaceID)
		},
		"tapd.stories": func(ctx context.Context, args json.RawMessage) (any, error) {
			in, err := decodeList(args)
			if err != nil {
				return nil, err
			}
			return a.list(ctx, in)
		},
		"tapd.story": func(ctx context.Context, args json.RawMessage) (any, error) {
			var in struct {
				ID          string `json:"id"`
				WorkspaceID string `json:"workspaceId"`
			}
			if err := decode(args, &in); err != nil {
				return nil, err
			}
			return a.story(ctx, in.ID, in.WorkspaceID)
		},
		"tapd.send": func(ctx context.Context, args json.RawMessage) (any, error) {
			var in struct {
				ID          string `json:"id"`
				Text        string `json:"text"`
				Mode        string `json:"mode"`
				Type        string `json:"type"`
				WorkspaceID string `json:"workspaceId"`
			}
			if err := decode(args, &in); err != nil {
				return nil, err
			}
			if in.Type != "" {
				return a.sendWork(ctx, in.Type, in.ID, in.WorkspaceID, in.Mode)
			}
			return a.send(ctx, in.ID, in.Text, extension.PromptSubmitMode(in.Mode))
		},
		"tapd.attachment_url": func(ctx context.Context, args json.RawMessage) (any, error) {
			var in struct {
				ID          string `json:"id"`
				WorkspaceID string `json:"workspaceId"`
			}
			if err := decode(args, &in); err != nil {
				return nil, err
			}
			return a.client.attachmentURL(ctx, in.WorkspaceID, in.ID)
		},
		"tapd.config": func(context.Context, json.RawMessage) (any, error) {
			return map[string]any{"source": a.source()}, nil
		},
	})
}

func (a *app) source() string {
	if a.client.configured() {
		return "tapd"
	}
	return "unconfigured"
}

func main() {
	a := newApp()
	if err := extension.Serve(context.Background(), a, extension.Options{
		Name:    pluginName,
		Version: pluginVersion,
		Tools:   a.tools(),
		RPC:     a.rpc(),
		Logger:  log.New(os.Stderr, "tapd: ", log.LstdFlags),
	}); err != nil {
		log.Printf("tapd: serve: %v", err)
		os.Exit(1)
	}
}

func newApp() *app {
	return &app{client: clientFromEnv(), session: extension.HostSession{}}
}

// Initialize: the manifest declares the page and the tools, so there is
// nothing to register or publish while starting.
func (a *app) Initialize(context.Context, extension.InitializeParams) (*extension.InitializeResult, error) {
	return &extension.InitializeResult{}, nil
}
