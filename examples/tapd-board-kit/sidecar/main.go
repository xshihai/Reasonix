package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"sync"

	extension "github.com/xshihai/Reasonix/sdk/go"
)

// A TAPD board published as a workbench page. The page itself is a file
// (web/index.html) served from the plugin's own origin; this sidecar only has
// to put it on the workbench and can republish it whenever the data changes.
type board struct {
	mu         sync.Mutex
	sessionID  string
	generation uint64
}

// The page's surface id, and the same id the manifest declares.
const surfaceID = "board"

// Initialize remembers the session the host started this runtime for: a view
// is published into one session, and the page belongs to the workbench there.
func (b *board) Initialize(_ context.Context, p extension.InitializeParams) (*extension.InitializeResult, error) {
	b.mu.Lock()
	b.sessionID = p.Session.SessionID
	b.generation = p.Session.Generation
	b.mu.Unlock()
	return &extension.InitializeResult{Subscriptions: []string{"session.start"}}, nil
}

// sessionStarted publishes the page. A failure is logged, not fatal: a missing
// page leaves the plugin without its tab, which the user can see, while
// crashing would take the runtime down for good.
func (b *board) sessionStarted(ctx context.Context, _ json.RawMessage) error {
	b.mu.Lock()
	sessionID, generation := b.sessionID, b.generation
	b.mu.Unlock()
	if sessionID == "" {
		return errors.New("no session to publish into")
	}
	accepted, err := extension.HostUI{}.PublishPage(ctx, sessionID, generation, surfaceID, "TAPD 看板", "web/index.html")
	if err != nil {
		return err
	}
	if !accepted {
		return errors.New("host refused the page")
	}
	return nil
}

// token reports whether a TAPD token reached this process. Secrets are folded
// into the environment at launch, so the page can be honest about what it can
// reach without ever seeing the value itself.
func tokenConfigured() bool {
	return os.Getenv("REASONIX_SECRET_TAPD_TOKEN") != ""
}

func main() {
	b := &board{}
	interceptors := map[string]extension.InterceptorFunc{
		"session.start": func(ctx context.Context, _ string, payload json.RawMessage) (*extension.InterceptResult, error) {
			if err := b.sessionStarted(ctx, payload); err != nil {
				log.Printf("tapd-board: publish page: %v", err)
			}
			log.Printf("tapd-board: token configured = %v", tokenConfigured())
			return extension.Continue(), nil
		},
	}
	// The page's data path: it calls tapd.stories and gets this back, without
	// ever holding the token or knowing which process answered.
	rpc := map[string]extension.RPCHandler{
		"tapd.stories": func(ctx context.Context, args json.RawMessage) (any, error) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			return stories(), nil
		},
	}
	if err := extension.Serve(context.Background(), b, extension.Options{
		Name:         "tapd-board",
		Version:      "0.1.0",
		Interceptors: interceptors,
		RPC:          rpc,
	}); err != nil {
		log.Printf("tapd-board: serve: %v", err)
		os.Exit(1)
	}
}

// stories is what the board shows. A real plugin would call TAPD here with the
// token from REASONIX_SECRET_TAPD_TOKEN; the shape is the part this kit teaches.
func stories() []map[string]any {
	return []map[string]any{
		{"id": "1137", "title": "登录态过期后跳到空白页", "owner": "林可", "status": "in_progress", "priority": "高", "updated": "3 小时前"},
		{"id": "1142", "title": "看板列宽在窄屏下塌陷", "owner": "周野", "status": "open", "priority": "中", "updated": "昨天"},
		{"id": "1149", "title": "导出 CSV 缺少负责人列", "owner": "林可", "status": "open", "priority": "中", "updated": "昨天"},
		{"id": "1151", "title": "按迭代过滤时不刷新计数", "owner": "陈一", "status": "resolved", "priority": "低", "updated": "2 天前"},
		{"id": "1156", "title": "需求详情页图片懒加载失败", "owner": "周野", "status": "in_progress", "priority": "高", "updated": "4 天前"},
	}
}
