package store

import (
	"reflect"
	"strings"
	"testing"
)

func TestResolveLaunchAgyDefaultsAndLegacy(t *testing.T) {
	cmd, env := ResolveLaunch("antigravity-cli", AppMeta{})
	if cmd != "agy" {
		t.Fatalf("expected agy for empty antigravity-cli meta, got %q", cmd)
	}
	if len(env) != 0 {
		t.Fatalf("expected no env overrides, got %v", env)
	}

	cmd, _ = ResolveLaunch("antigravity-cli", AppMeta{Cmd: "antigravity-cli"})
	if cmd != "agy" {
		t.Fatalf("expected agy for legacy cmd, got %q", cmd)
	}
}

func TestResolveLaunchAgyOptions(t *testing.T) {
	meta := AppMeta{
		Cmd: "agy --continue",
		Options: &AppOptions{
			DangerouslySkipPermissions: true,
			RemoteControl:              true,
			ToolPermission:             "always-proceed",
			AllowNonWorkspaceAccess:    "true",
			ArtifactReviewPolicy:       "always-proceed",
			ExtraArgs:                  "--effort high",
			EnvVars: []EnvVar{
				{Key: "FOO", Value: "bar"},
				{Key: " ", Value: "skip"},
				{Key: "BAD=KEY", Value: "skip"},
			},
		},
	}
	cmd, env := ResolveLaunch("antigravity-cli", meta)
	wantParts := []string{
		"agy --continue",
		"--dangerously-skip-permissions",
		"--remote-control",
		`--settings '{"allowNonWorkspaceAccess":true,"artifactReviewPolicy":"always-proceed","toolPermission":"always-proceed"}'`,
		"--effort high",
	}
	for _, part := range wantParts {
		if !strings.Contains(cmd, part) {
			t.Fatalf("expected cmd %q to contain %q", cmd, part)
		}
	}
	if !reflect.DeepEqual(env, []string{"FOO=bar"}) {
		t.Fatalf("unexpected env overrides: %v", env)
	}
}

func TestResolveLaunchAgyNoDuplicateFlags(t *testing.T) {
	meta := AppMeta{
		Cmd: `agy --dangerously-skip-permissions --remote-control --settings '{"toolPermission":"strict"}'`,
		Options: &AppOptions{
			DangerouslySkipPermissions: true,
			RemoteControl:              true,
			ToolPermission:             "always-proceed",
		},
	}
	cmd, _ := ResolveLaunch("antigravity-cli", meta)
	if strings.Count(cmd, "--dangerously-skip-permissions") != 1 {
		t.Fatalf("duplicate skip flag in %q", cmd)
	}
	if strings.Count(cmd, "--remote-control") != 1 {
		t.Fatalf("duplicate remote-control flag in %q", cmd)
	}
	if strings.Count(cmd, "--settings") != 1 {
		t.Fatalf("duplicate --settings flag in %q", cmd)
	}
}

func TestResolveLaunchNonAgyIgnoresAgyFlags(t *testing.T) {
	meta := AppMeta{
		Cmd: "nvim",
		Options: &AppOptions{
			DangerouslySkipPermissions: true,
			RemoteControl:              true,
			ToolPermission:             "always-proceed",
			ExtraArgs:                  "-u NONE",
			EnvVars:                    []EnvVar{{Key: "EDITOR", Value: "nvim"}},
		},
	}
	cmd, env := ResolveLaunch("neovim", meta)
	if cmd != "nvim -u NONE" {
		t.Fatalf("expected 'nvim -u NONE', got %q", cmd)
	}
	if !reflect.DeepEqual(env, []string{"EDITOR=nvim"}) {
		t.Fatalf("unexpected env: %v", env)
	}
}

func TestMergeEnv(t *testing.T) {
	got := MergeEnv([]string{"A=1", "PORT=7690", "B=2"}, []string{"PORT=8080", "C=3"})
	want := []string{"A=1", "B=2", "PORT=8080", "C=3"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
