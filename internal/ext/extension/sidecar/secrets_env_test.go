package sidecar

import (
	"strings"
	"testing"

	"reasonix/internal/base/testenv"
	"reasonix/internal/ext/pluginpkg"
)

func TestSecretEnvOnlyForADeclaredCapability(t *testing.T) {
	home := testenv.TempDir(t)
	if err := pluginpkg.SetSecret(home, "pm-tapd", "TAPD_TOKEN", "tok"); err != nil {
		t.Fatal(err)
	}
	SetSecretsHome(home)
	t.Cleanup(func() { SetSecretsHome("") })

	declared := &pluginpkg.RuntimeSpec{Command: "./x", Capabilities: []string{"ui", "secrets"}}
	env := secretEnv("pm-tapd", declared)
	if len(env) != 1 || env[0] != "REASONIX_SECRET_TAPD_TOKEN=tok" {
		t.Fatalf("env = %v", env)
	}

	// The file exists, but this manifest never claimed the capability: a stale
	// file must not hand a narrowed runtime a credential.
	narrowed := &pluginpkg.RuntimeSpec{Command: "./x", Capabilities: []string{"ui"}}
	if env := secretEnv("pm-tapd", narrowed); env != nil {
		t.Fatalf("undeclared capability injected %v", env)
	}

	SetSecretsHome("")
	if env := secretEnv("pm-tapd", declared); env != nil {
		t.Fatalf("no home injected %v", env)
	}
}

func TestSecretFileIsInjectedOnlyForLiveRuntimes(t *testing.T) {
	home := testenv.TempDir(t)
	SetSecretsHome(home)
	t.Cleanup(func() { SetSecretsHome("") })
	live := &pluginpkg.RuntimeSpec{Command: "./x", Capabilities: []string{"secrets", pluginpkg.CapabilitySecretsLive}}
	env := strings.Join(secretEnv("pm-tapd", live), "\n")
	want := secretsFileEnv + "=" + pluginpkg.SecretsPath(home, "pm-tapd")
	if !strings.Contains(env, want) {
		t.Fatalf("env = %q, want %q", env, want)
	}
	launchOnly := &pluginpkg.RuntimeSpec{Command: "./x", Capabilities: []string{"secrets"}}
	if env := strings.Join(secretEnv("pm-tapd", launchOnly), "\n"); strings.Contains(env, secretsFileEnv) {
		t.Fatalf("launch-only runtime got a live secret path: %q", env)
	}
}

func TestRuntimeEnvPassesSecretsThroughWithTheIdentityBlock(t *testing.T) {
	home := testenv.TempDir(t)
	if err := pluginpkg.SetSecret(home, "pm-tapd", "TOKEN", "tok"); err != nil {
		t.Fatal(err)
	}
	SetSecretsHome(home)
	t.Cleanup(func() { SetSecretsHome("") })

	rt := &pluginpkg.RuntimeSpec{Command: "./x", Capabilities: []string{"secrets"}}
	env := runtimeEnv(rt, pluginpkg.Package{Root: "/opt/pm"}, pluginpkg.InstalledPlugin{Name: "pm-tapd", Version: "0.3.0"})
	joined := strings.Join(env, "\n")
	for _, want := range []string{"REASONIX_SECRET_TOKEN=tok", "REASONIX_PLUGIN_NAME=pm-tapd", "REASONIX_PLUGIN_VERSION=0.3.0"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("env missing %q", want)
		}
	}
}
