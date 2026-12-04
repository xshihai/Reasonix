package sidecar

import (
	"testing"
	"time"
)

func TestRPCConcurrencyAndRateBound(t *testing.T) {
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	limiter := newRPCLimiter(func() time.Time { return now })

	// Four in flight is the ceiling; the fifth is asked to wait.
	releases := make([]func(), 0, rpcMaxConcurrent)
	for i := 0; i < rpcMaxConcurrent; i++ {
		release, busy, limited := limiter.enter()
		if release == nil || busy || limited {
			t.Fatalf("slot %d = %v/%v/%v", i, release == nil, busy, limited)
		}
		releases = append(releases, release)
	}
	if _, busy, _ := limiter.enter(); !busy {
		t.Fatal("a fifth concurrent call was admitted")
	}
	for _, release := range releases {
		release()
	}

	// The window allows rpcPerMinute calls, those four included.
	for i := rpcMaxConcurrent; i < rpcPerMinute; i++ {
		release, busy, limited := limiter.enter()
		if release == nil || busy || limited {
			t.Fatalf("call %d = %v/%v/%v", i, release == nil, busy, limited)
		}
		release()
	}
	if _, _, limited := limiter.enter(); !limited {
		t.Fatal("a call past the minute's allowance was admitted")
	}

	// A new minute starts a new allowance, not a longer one.
	now = now.Add(time.Minute)
	release, busy, limited := limiter.enter()
	if release == nil || busy || limited {
		t.Fatalf("first call of the next minute = %v/%v/%v", release == nil, busy, limited)
	}
	release()
}
