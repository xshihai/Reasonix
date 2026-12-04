package protocol

import "encoding/json"

// RPC DTOs: one data request from a plugin surface, carried to the runtime that
// declared the method. The host owns the caller's identity (a page never proves
// it), the method whitelist and the quotas; the runtime only answers.

// RPCallParams is one brokered call. Method must appear in the manifest's
// runtime.rpc list, Surface is the surface id the caller was bound to, and
// RequestID lets a write method tell a retry from a second intent.
type RPCallParams struct {
	Method    string          `json:"method" validate:"nonempty"`
	Surface   string          `json:"surface"`
	Args      json.RawMessage `json:"args,omitempty"`
	RequestID string          `json:"requestId,omitempty"`
}

// RPCallResult carries what the page reads. The runtime's own failure travels as
// a protocol error with reason rpc.upstream and its message, so the broker can
// answer the six codes without inventing a seventh.
type RPCallResult struct {
	Result json.RawMessage `json:"result"`
}
