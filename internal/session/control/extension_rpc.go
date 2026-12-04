package control

import (
	"context"
	"encoding/json"

	"reasonix/internal/ext/extension/dispatch"
	"reasonix/internal/ext/extension/protocol"
)

// ExtensionRPC carries one page call to the runtime that serves the plugin.
// Pages reach it through the host's own route, never through the renderer's
// session, so a page can only ever reach its own plugin's methods.
func (c *Controller) ExtensionRPC(ctx context.Context, plugin, surface, method string, args json.RawMessage) (json.RawMessage, error) {
	d := c.loadExtensions()
	if d == nil {
		return nil, dispatch.ErrNoBroker
	}
	res, err := d.CallRPC(ctx, plugin, protocol.RPCallParams{
		Method: method, Surface: surface, Args: args,
	})
	if err != nil {
		return nil, err
	}
	return res.Result, nil
}
