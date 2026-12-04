// rpc.go — the runtime's half of the broker: a page calls a method by name and
// gets one JSON value back.
package extension

import (
	"context"
	"encoding/json"
	"strings"
)

// RPCHandler answers one page call. It receives the arguments the page sent and
// returns any JSON-marshalable value. An error is reported to the page as the
// call's failure, with the handler's own words.
type RPCHandler func(ctx context.Context, args json.RawMessage) (any, error)

// handleRPCCall serves extension/rpc/call. A method the runtime did not
// register is answered with the frozen unknown_method, the same refusal the host
// gives for a method the manifest never declared.
func (s *server) handleRPCCall(ctx context.Context, raw json.RawMessage) (any, error) {
	var p RPCallParams
	if err := strictDecode(raw, &p); err != nil || strings.TrimSpace(p.Method) == "" {
		return nil, MustProtocolError(ErrInvalidParams)
	}
	run, ok := s.opts.RPC[p.Method]
	if !ok || run == nil {
		return nil, MustProtocolError(ErrUnknownMethod)
	}
	args := p.Args
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}
	result, err := run(ctx, args)
	if err != nil {
		return nil, err
	}
	if result == nil {
		return RPCallResult{Result: json.RawMessage(`null`)}, nil
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}
	return RPCallResult{Result: encoded}, nil
}
