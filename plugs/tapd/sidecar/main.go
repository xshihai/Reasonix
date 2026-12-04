package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

// list answers from TAPD, or from the sample when the install has no credentials.
func (a *app) list(ctx context.Context, in listArgs) (listResult, error) {
	if !a.client.configured() {
		return sampleList(in), nil
	}
	return a.client.stories(ctx, in)
}

func (a *app) story(ctx context.Context, id string) (story, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return story{}, errors.New("a story id is required")
	}
	if !a.client.configured() {
		for _, s := range sampleStories() {
			if s.ID == id {
				return s, nil
			}
		}
		return story{}, fmt.Errorf("story %s is not in the sample data", id)
	}
	return a.client.story(ctx, id)
}

// send puts one story in front of the model of the conversation the host
// started this runtime for.
func (a *app) send(ctx context.Context, id, text string, mode extension.PromptSubmitMode) (map[string]any, error) {
	prompt := strings.TrimSpace(text)
	if prompt == "" {
		s, err := a.story(ctx, id)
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

func decode(args json.RawMessage, v any) error {
	if len(bytes.TrimSpace(args)) == 0 {
		return nil
	}
	if err := json.Unmarshal(args, v); err != nil {
		return fmt.Errorf("arguments must be a JSON object: %w", err)
	}
	return nil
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
				ID string `json:"id"`
			}
			if err := decode(args, &in); err != nil {
				return "", err
			}
			out, err := a.story(ctx, in.ID)
			if err != nil {
				return "", err
			}
			return encode(map[string]any{"source": a.source(), "story": out}), nil
		},
	}
}

func (a *app) rpc() map[string]extension.RPCHandler {
	return map[string]extension.RPCHandler{
		"tapd.stories": func(ctx context.Context, args json.RawMessage) (any, error) {
			in, err := decodeList(args)
			if err != nil {
				return nil, err
			}
			return a.list(ctx, in)
		},
		"tapd.story": func(ctx context.Context, args json.RawMessage) (any, error) {
			var in struct {
				ID string `json:"id"`
			}
			if err := decode(args, &in); err != nil {
				return nil, err
			}
			return a.story(ctx, in.ID)
		},
		"tapd.send": func(ctx context.Context, args json.RawMessage) (any, error) {
			var in struct {
				ID   string `json:"id"`
				Text string `json:"text"`
				Mode string `json:"mode"`
			}
			if err := decode(args, &in); err != nil {
				return nil, err
			}
			return a.send(ctx, in.ID, in.Text, extension.PromptSubmitMode(in.Mode))
		},
		"tapd.config": func(context.Context, json.RawMessage) (any, error) {
			return map[string]any{"source": a.source(), "workspaceId": a.workspace()}, nil
		},
	}
}

func (a *app) source() string {
	if a.client.configured() {
		return "tapd"
	}
	return "sample"
}

func (a *app) workspace() string {
	if a.client.configured() {
		return a.client.workspace
	}
	return ""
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
