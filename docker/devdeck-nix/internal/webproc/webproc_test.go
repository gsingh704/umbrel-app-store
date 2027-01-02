package webproc

import (
	"net/http"
	"net/url"
	"testing"
)

func TestShouldKeepPrefix(t *testing.T) {
	cases := []struct {
		name string
		cmd  string
		want bool
	}{
		{"filebrowser", "filebrowser -a 127.0.0.1 -p 8082 -b /web/filebrowser", true},
		{"dufs", "dufs -b 127.0.0.1 -p 8083 --path-prefix /web/dufs", true},
		{"jupyter", "jupyter lab --ServerApp.base_url=/web/jupyter/", true},
		{"custom-app", "mytool --base-path=/web/custom-app", true},
		{"code-server", "code-server --bind-addr 127.0.0.1:8080 --auth none /home/coder", false},
		{"opencode", "opencode web --hostname 127.0.0.1 --port 4096", false},
	}
	for _, tc := range cases {
		if got := shouldKeepPrefix(tc.name, tc.cmd); got != tc.want {
			t.Fatalf("shouldKeepPrefix(%q, %q) = %v, want %v", tc.name, tc.cmd, got, tc.want)
		}
	}
}

func TestMakeProxyDirectorAndRedirect(t *testing.T) {
	target, _ := url.Parse("http://127.0.0.1:8080")
	rp := makeProxy(target, "code-server", "code-server --bind-addr 127.0.0.1:8080 --auth none /home/coder")

	req, _ := http.NewRequest("GET", "http://192.168.1.146:7691/web/code-server/stable-abc", nil)
	req.Host = "192.168.1.146:7691"
	req.Header.Set("Origin", "http://192.168.1.146:7691")
	rp.Director(req)

	if req.URL.Path != "/stable-abc" {
		t.Fatalf("expected stripped path /stable-abc, got %q", req.URL.Path)
	}
	if req.Host != "127.0.0.1:8080" {
		t.Fatalf("expected Host 127.0.0.1:8080, got %q", req.Host)
	}
	if req.Header.Get("Origin") != "http://127.0.0.1:8080" {
		t.Fatalf("expected rewritten Origin, got %q", req.Header.Get("Origin"))
	}
	if req.Header.Get("X-Forwarded-Host") != "192.168.1.146:7691" {
		t.Fatalf("expected X-Forwarded-Host preserved, got %q", req.Header.Get("X-Forwarded-Host"))
	}

	resp := &http.Response{Header: http.Header{"Location": []string{"/login"}}}
	if err := rp.ModifyResponse(resp); err != nil {
		t.Fatal(err)
	}
	if got := resp.Header.Get("Location"); got != "/web/code-server/login" {
		t.Fatalf("expected rewritten Location /web/code-server/login, got %q", got)
	}
}
