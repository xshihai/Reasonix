package dispatch

import (
	"context"
	"errors"

	"reasonix/internal/ext/extension/protocol"
)

// ErrNoBroker means no live runtime is serving the plugin named in the call:
// the package is not installed, not enabled, or its process is not up yet.
var ErrNoBroker = errors.New("no runtime is serving this plugin")

// RPCClient is the part of a live sidecar a page's broker call needs. A
// dispatcher client is only asked to intercept and to take notifications, so
// the RPC half is reached by assertion: a client that cannot answer a call has
// no broker.
type RPCClient interface {
	CallRPC(ctx context.Context, params protocol.RPCallParams) (protocol.RPCallResult, error)
}

// CallRPC routes one page call to the plugin's runtime. The runtime decides
// whether the method exists — it refuses one its manifest did not declare — so
// this only has to find the process.
func (d *Dispatcher) CallRPC(ctx context.Context, plugin string, params protocol.RPCallParams) (protocol.RPCallResult, error) {
	if d == nil || d.clients == nil || plugin == "" {
		return protocol.RPCallResult{}, ErrNoBroker
	}
	c := d.clients(plugin)
	if c == nil {
		return protocol.RPCallResult{}, ErrNoBroker
	}
	rc, ok := c.(RPCClient)
	if !ok {
		return protocol.RPCallResult{}, ErrNoBroker
	}
	if err := ctx.Err(); err != nil {
		return protocol.RPCallResult{}, err
	}
	return rc.CallRPC(ctx, params)
}
