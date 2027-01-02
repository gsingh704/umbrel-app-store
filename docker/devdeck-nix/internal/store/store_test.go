package store

import (
	"strings"
	"testing"
)

func TestRenderFlakeAndDockerfile(t *testing.T) {
	cfg := DefaultConfig()
	cfg.NixPackages = []string{"neovim", "lazygit", "ripgrep"}
	flake := RenderFlakeNix(cfg)
	for _, want := range []string{"nixpkgs.url =", "allowUnfree = true", "neovim", "lazygit", "ripgrep"} {
		if !strings.Contains(flake, want) {
			t.Fatalf("flake.nix missing %q:\n%s", want, flake)
		}
	}
	df := RenderDockerfile(cfg)
	for _, want := range []string{"FROM debian:bookworm-slim", "nixos.org/nix/install", "COPY --chown=1000:1000 flake.nix /data/flake.nix", "EXPOSE 7691"} {
		if !strings.Contains(df, want) {
			t.Fatalf("exported Dockerfile missing %q:\n%s", want, df)
		}
	}
}

func TestResolveLaunchAgyOptions(t *testing.T) {
	meta := AppMeta{
		Mode: "terminal",
		Cmd:  "agy",
		Options: &AppOptions{
			DangerouslySkipPermissions: true,
			RemoteControl:              true,
			ToolPermission:             "always-proceed",
			ExtraArgs:                  "--continue",
			EnvVars:                    []EnvVar{{Key: "FOO", Value: "bar"}},
		},
	}
	cmd, env := ResolveLaunch("antigravity-cli", meta)
	if !strings.Contains(cmd, "--dangerously-skip-permissions") || !strings.Contains(cmd, "--remote-control") || !strings.Contains(cmd, "--continue") {
		t.Fatalf("unexpected cmd: %s", cmd)
	}
	if len(env) != 1 || env[0] != "FOO=bar" {
		t.Fatalf("unexpected env: %v", env)
	}
}

func TestCodeServerUsesCachedStableInput(t *testing.T) {
	cfg := DefaultConfig()
	cfg.NixPackages = []string{"neovim", "code-server"}
	flake := RenderFlakeNix(cfg)
	for _, want := range []string{
		`nixpkgs-stable.url = "github:NixOS/nixpkgs/nixos-26.05";`,
		"pkgsStable.code-server",
		"neovim",
	} {
		if !strings.Contains(flake, want) {
			t.Fatalf("flake.nix missing %q:\n%s", want, flake)
		}
	}

	cmd, _ := ResolveLaunch("code-server", AppMeta{Mode: "web", Port: 8080, Cmd: "code-server"})
	if !strings.Contains(cmd, "--bind-addr 127.0.0.1:8080") || !strings.Contains(cmd, "--disable-telemetry") {
		t.Fatalf("unexpected code-server cmd: %s", cmd)
	}
}
