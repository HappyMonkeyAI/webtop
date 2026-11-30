package app

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeConfig(t *testing.T, cfg map[string]any) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "webtop.json")
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// jarClient mirrors a browser: it keeps the auth cookie and follows redirects.
func jarClient(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{Jar: jar}
}

func get(t *testing.T, c *http.Client, url string) (int, string) {
	t.Helper()
	resp, err := c.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(body)
}

func TestStartServesHealthzOnLoopback(t *testing.T) {
	inst, err := Start(Options{
		ConfigPath: filepath.Join(t.TempDir(), "absent.json"),
		Listen:     "127.0.0.1:0",
		Version:    "test",
		Logf:       t.Logf,
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = inst.Close() })

	if got := inst.BaseURL(); !strings.HasPrefix(got, "http://127.0.0.1:") {
		t.Fatalf("BaseURL = %q, want a 127.0.0.1 URL", got)
	}
	code, body := get(t, jarClient(t), inst.BaseURL()+"/healthz")
	if code != http.StatusOK || !strings.Contains(body, `"ok"`) {
		t.Fatalf("healthz = %d %q", code, body)
	}
}

func TestTokenFromConfigGatesAPIAndLogin(t *testing.T) {
	path := writeConfig(t, map[string]any{
		"listen":      "127.0.0.1:0",
		"token":       "s3cret-token",
		"interval_ms": 250,
		"history":     30,
	})

	inst, err := Start(Options{ConfigPath: path, Version: "test", Logf: t.Logf})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = inst.Close() })

	if inst.Token() != "s3cret-token" {
		t.Fatalf("Token = %q", inst.Token())
	}
	login := inst.LoginURL()
	if !strings.Contains(login, "token=s3cret-token") {
		t.Fatalf("LoginURL = %q, want the token query parameter", login)
	}

	anon := jarClient(t)
	if code, _ := get(t, anon, inst.BaseURL()+"/api/config"); code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated /api/config = %d, want 401", code)
	}

	// First visit with ?token=… sets the cookie and redirects to /, which then
	// serves the dashboard from the same jar.
	browser := jarClient(t)
	if code, body := get(t, browser, login); code != http.StatusOK || !strings.Contains(body, "<html") {
		t.Fatalf("login redirect = %d, body starts %q", code, firstLine(body))
	}
	if code, body := get(t, browser, inst.BaseURL()+"/api/config"); code != http.StatusOK {
		t.Fatalf("cookie-authenticated /api/config = %d %q", code, body)
	}
}

func TestListenOverrideBeatsConfig(t *testing.T) {
	path := writeConfig(t, map[string]any{
		"listen":      "127.0.0.1:1", // would fail to bind if it were used
		"interval_ms": 250,
		"history":     30,
	})

	inst, err := Start(Options{ConfigPath: path, Listen: "127.0.0.1:0", Version: "test", Logf: t.Logf})
	if err != nil {
		t.Fatalf("Start with -listen override: %v", err)
	}
	defer inst.Close()

	_, port, splitErr := net.SplitHostPort(inst.Addr())
	if splitErr != nil || port == "1" {
		t.Fatalf("Addr = %q, want the override port to be used", inst.Addr())
	}
}

func TestCloseIsIdempotentAndWaitReportsCleanStop(t *testing.T) {
	inst, err := Start(Options{
		ConfigPath: filepath.Join(t.TempDir(), "absent.json"),
		Listen:     "127.0.0.1:0",
		Logf:       t.Logf,
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := inst.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if err := inst.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if err := inst.Wait(); err != nil {
		t.Fatalf("Wait after Close = %v, want nil", err)
	}
}

func TestStartRejectsUnbindableAddress(t *testing.T) {
	path := writeConfig(t, map[string]any{
		"listen":      "256.0.0.1:8787",
		"interval_ms": 250,
		"history":     30,
	})
	if _, err := Start(Options{ConfigPath: path, Logf: t.Logf}); err == nil {
		t.Fatal("Start accepted an unbindable listen address")
	}
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
