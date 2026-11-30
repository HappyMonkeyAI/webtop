package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/HappyMonkeyAI/webtop/internal/collect"
	"github.com/HappyMonkeyAI/webtop/internal/config"
)

type stubSource struct{}

func (stubSource) ConfigJSON() []byte        { return []byte(`{"interval_ms":1000}`) }
func (stubSource) Snapshot() *collect.Sample { return nil }
func (stubSource) Subscribe() (<-chan []byte, []byte, func()) {
	ch := make(chan []byte)
	return ch, []byte(`{"type":"hello"}`), func() {}
}

func newTestServer() *Server {
	cfg := config.Default()
	cfg.Token = "secret"
	return New(cfg, stubSource{})
}

func do(h http.Handler, req *http.Request) *httptest.ResponseRecorder {
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func TestHealthzOpen(t *testing.T) {
	rr := do(newTestServer().Handler(), httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("healthz code %d", rr.Code)
	}
}

func TestConfigRequiresToken(t *testing.T) {
	h := newTestServer().Handler()
	if rr := do(h, httptest.NewRequest(http.MethodGet, "/api/config", nil)); rr.Code != http.StatusUnauthorized {
		t.Fatalf("no token: code %d", rr.Code)
	}
	if rr := do(h, httptest.NewRequest(http.MethodGet, "/api/config?token=wrong", nil)); rr.Code != http.StatusUnauthorized {
		t.Fatalf("wrong token: code %d", rr.Code)
	}
	if rr := do(h, httptest.NewRequest(http.MethodGet, "/api/config?token=secret", nil)); rr.Code != http.StatusOK {
		t.Fatalf("query token: code %d", rr.Code)
	}
}

func TestIndexRequiresToken(t *testing.T) {
	if rr := do(newTestServer().Handler(), httptest.NewRequest(http.MethodGet, "/", nil)); rr.Code != http.StatusUnauthorized {
		t.Fatalf("index code %d", rr.Code)
	}
}

func TestCookieFlow(t *testing.T) {
	h := newTestServer().Handler()
	rr := do(h, httptest.NewRequest(http.MethodGet, "/?token=secret", nil))
	if rr.Code != http.StatusFound {
		t.Fatalf("code %d, want 302", rr.Code)
	}
	cookies := rr.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("no cookie set")
	}
	req := httptest.NewRequest(http.MethodGet, "/api/config", nil)
	req.AddCookie(cookies[0])
	if rr := do(h, req); rr.Code != http.StatusOK {
		t.Fatalf("cookie auth code %d", rr.Code)
	}
}

func TestHeaderToken(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/config", nil)
	req.Header.Set("X-Webtop-Token", "secret")
	if rr := do(newTestServer().Handler(), req); rr.Code != http.StatusOK {
		t.Fatalf("header token code %d", rr.Code)
	}
}

func TestNoTokenConfiguredIsOpen(t *testing.T) {
	cfg := config.Default()
	if rr := do(New(cfg, stubSource{}).Handler(), httptest.NewRequest(http.MethodGet, "/api/config", nil)); rr.Code != http.StatusOK {
		t.Fatalf("code %d", rr.Code)
	}
}
