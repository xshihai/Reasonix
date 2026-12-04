package sidecar

import (
	"testing"

	"reasonix/internal/ext/pluginpkg"
)

func TestDeclaresRPCFollowsTheManifestList(t *testing.T) {
	rt := &pluginpkg.RuntimeSpec{Command: "./x", RPC: []string{"tasks.list", "tasks.update"}}
	if !declaresRPC(rt, "tasks.list") {
		t.Fatal("a declared method was refused")
	}
	if declaresRPC(rt, "tasks.delete") {
		t.Fatal("an undeclared method was admitted")
	}
	if declaresRPC(nil, "tasks.list") || declaresRPC(rt, "") {
		t.Fatal("a nil runtime or empty method was admitted")
	}
}
