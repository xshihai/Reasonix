// plugins_rpc.go — the one route a plugin page calls: its own runtime's broker.
package serve

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"reasonix/internal/base/secrets"
	"reasonix/internal/ext/extension/dispatch"
	"reasonix/internal/ext/extension/sidecar"
)

// A page's call is small by design: the runtime gets a method name and one
// argument object. The cap is the same order as the protocol's own frame limit
// so a page cannot use the route to smuggle a payload the wire would refuse.
const (
	maxPluginRPCBody   = 256 << 10
	maxPluginRPCMethod = 200
	pluginRPCTimeout   = 40 * time.Second
)

// The broker's refusals, named as EXTENSION_UI.md's error table names them so
// the page can say which one happened. A bare status is what left a page
// showing "call refused (502)" with nothing to act on.
const (
	codePluginNotInstalled = "plugin.not_installed"
	codePluginBadName      = "plugin.bad_name"
	// codePluginRPCTooLarge is the request cap (256 KiB), not the response one.
	codePluginRPCTooLarge = "rpc.too_large"
	// rpc.rate_limited is separate from rpc.busy because they ask the page for
	// different things: slow down, versus wait and retry.
	codePluginRPCRateLimit = "rpc.rate_limited"
	codePluginRPCBusy      = "rpc.busy"
	codePluginRPCTimeout   = "rpc.timeout"
	// codePluginRPCUpstream is the runtime's own refusal; its detail is the
	// extension's words, redacted before they leave the host.
	codePluginRPCUpstream = "rpc.upstream"
)

var pluginNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

// pluginRPCSource is the controller half of the broker. It is asked for by
// assertion so a serve built around a controller that has no extensions keeps
// compiling and answers 404 rather than pretending a runtime exists.
type pluginRPCSource interface {
	ExtensionRPC(ctx context.Context, plugin, surface, method string, args json.RawMessage) (json.RawMessage, error)
}

type pluginRPCRequest struct {
	Method  string          `json:"method"`
	Surface string          `json:"surface,omitempty"`
	Args    json.RawMessage `json:"args,omitempty"`
}

type pluginRPCResponse struct {
	Result json.RawMessage `json:"result"`
}

// pluginRPC is POST /plugins/{name}/rpc: one page, one call, its own plugin.
// Every refusal here carries a dotted code, because the page has nothing else
// to say: a bare status is what left it showing "call refused (502)".
func (s *Server) pluginRPC(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !pluginNamePattern.MatchString(name) {
		refuse(w, http.StatusBadRequest, codePluginBadName, "that is not a plugin name", nil)
		return
	}
	source, ok := s.ctrl.(pluginRPCSource)
	if !ok {
		refuse(w, http.StatusNotFound, codePluginNotInstalled, dispatch.ErrNoBroker.Error(), nil)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxPluginRPCBody+1))
	if err != nil {
		badBody(w)
		return
	}
	if len(body) > maxPluginRPCBody {
		refuse(w, http.StatusRequestEntityTooLarge, codePluginRPCTooLarge, "call is too large",
			map[string]any{"limit": maxPluginRPCBody})
		return
	}
	var req pluginRPCRequest
	if err := json.Unmarshal(body, &req); err != nil {
		badBody(w)
		return
	}
	req.Method = strings.TrimSpace(req.Method)
	if req.Method == "" {
		missingField(w, "method")
		return
	}
	if len(req.Method) > maxPluginRPCMethod {
		refuse(w, http.StatusBadRequest, codeBadValue, "method is longer than this build accepts",
			map[string]any{"field": "method", "max": maxPluginRPCMethod})
		return
	}
	args := req.Args
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}
	ctx, cancel := context.WithTimeout(r.Context(), pluginRPCTimeout)
	defer cancel()
	result, err := source.ExtensionRPC(ctx, name, req.Surface, req.Method, args)
	if err != nil {
		writePluginRPCError(w, err)
		return
	}
	if len(result) == 0 {
		result = json.RawMessage(`null`)
	}
	writeJSON(w, pluginRPCResponse{Result: result})
}

// writePluginRPCError turns a broker failure into the refusal a page can act
// on: 404 nothing serving it, 429 too many calls, 503 busy or down, 504 no
// answer in time, 502 the runtime's own refusal. The 502 carries the runtime's
// words — credential-redacted, since they come from a process the host does
// not trust — so the page shows the reason, not a bare status.
func writePluginRPCError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, dispatch.ErrNoBroker):
		refuse(w, http.StatusNotFound, codePluginNotInstalled, dispatch.ErrNoBroker.Error(), nil)
	case errors.Is(err, sidecar.ErrBrokerRateLimited):
		refuse(w, http.StatusTooManyRequests, codePluginRPCRateLimit, "too many calls; wait a moment", nil)
	case errors.Is(err, sidecar.ErrBrokerBusy):
		refuse(w, http.StatusServiceUnavailable, codePluginRPCBusy, "the runtime is busy; retry shortly", nil)
	case errors.Is(err, context.DeadlineExceeded):
		refuse(w, http.StatusGatewayTimeout, codePluginRPCTimeout, "the runtime did not answer in time", nil)
	default:
		detail := secrets.RedactCredentials(err.Error())
		refuse(w, http.StatusBadGateway, codePluginRPCUpstream, detail, map[string]any{"detail": detail})
	}
}
