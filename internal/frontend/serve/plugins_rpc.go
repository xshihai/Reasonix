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
func (s *Server) pluginRPC(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !pluginNamePattern.MatchString(name) {
		writeErr(w, http.StatusBadRequest, errors.New("invalid plugin name"))
		return
	}
	source, ok := s.ctrl.(pluginRPCSource)
	if !ok {
		writeErr(w, http.StatusNotFound, errors.New(dispatch.ErrNoBroker.Error()))
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxPluginRPCBody+1))
	if err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("unreadable body"))
		return
	}
	if len(body) > maxPluginRPCBody {
		writeErr(w, http.StatusRequestEntityTooLarge, errors.New("call is too large"))
		return
	}
	var req pluginRPCRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("body must be a JSON object"))
		return
	}
	req.Method = strings.TrimSpace(req.Method)
	if req.Method == "" || len(req.Method) > maxPluginRPCMethod {
		writeErr(w, http.StatusBadRequest, errors.New("method is required"))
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

// writePluginRPCError turns a broker failure into the status a page can act on:
// 404 nothing is serving it, 429 it asked too often, 503 busy or down, 504 the
// runtime did not answer in time, 502 the runtime answered with a refusal.
func writePluginRPCError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, dispatch.ErrNoBroker):
		writeErr(w, http.StatusNotFound, errors.New(err.Error()))
	case errors.Is(err, sidecar.ErrBrokerRateLimited):
		writeErr(w, http.StatusTooManyRequests, errors.New("too many calls; wait a moment"))
	case errors.Is(err, sidecar.ErrBrokerBusy):
		writeErr(w, http.StatusServiceUnavailable, errors.New("the runtime is busy; retry shortly"))
	case errors.Is(err, context.DeadlineExceeded):
		writeErr(w, http.StatusGatewayTimeout, errors.New("the runtime did not answer in time"))
	default:
		writeErr(w, http.StatusBadGateway, errors.New(err.Error()))
	}
}
