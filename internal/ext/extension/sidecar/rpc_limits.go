package sidecar

import (
	"errors"
	"sync"
	"time"
)

// The broker's own refusals, answered to the page as rpc.busy and rpc.busy's
// rate variant. They are not protocol reasons: nothing was sent to the runtime.
var (
	ErrBrokerBusy        = errors.New("sidecar: broker concurrency limit reached")
	ErrBrokerRateLimited = errors.New("sidecar: broker rate limit reached")
)

// Broker quotas, one set per plugin connection. They bound what one surface can
// cost the kernel: a page that polls in a loop, or a runtime that never answers,
// must not turn into a stalled host.
const (
	rpcMaxConcurrent  = 4
	rpcPerMinute      = 60
	rpcCallTimeout    = 30 * time.Second
	rpcMinuteWindowMS = int64(time.Minute / time.Millisecond)
)

// rpcLimiter is the concurrency and rate bound of one plugin. Time is injected
// so a test can move the window instead of sleeping through it.
type rpcLimiter struct {
	mu     sync.Mutex
	slots  chan struct{}
	now    func() time.Time
	window time.Time
	used   int
}

func newRPCLimiter(now func() time.Time) *rpcLimiter {
	if now == nil {
		now = time.Now
	}
	return &rpcLimiter{slots: make(chan struct{}, rpcMaxConcurrent), now: now}
}

// enter takes a concurrency slot and one unit of the minute's allowance. The
// two failures answer different codes because they ask the page for different
// things: one wait and retry, the other stop and slow down.
func (l *rpcLimiter) enter() (release func(), busy bool, limited bool) {
	select {
	case l.slots <- struct{}{}:
	default:
		return nil, true, false
	}
	l.mu.Lock()
	at := l.now()
	if l.window.IsZero() || at.Sub(l.window) >= time.Minute {
		l.window, l.used = at, 0
	}
	if l.used >= rpcPerMinute {
		l.mu.Unlock()
		<-l.slots
		return nil, false, true
	}
	l.used++
	l.mu.Unlock()
	return func() { <-l.slots }, false, false
}
