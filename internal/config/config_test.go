package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultValid(t *testing.T) {
	if err := Default().Validate(); err != nil {
		t.Fatalf("default invalid: %v", err)
	}
}

func TestNonLoopbackNeedsToken(t *testing.T) {
	c := Default()
	c.Listen = "0.0.0.0:8787"
	if err := c.Validate(); err == nil {
		t.Fatal("expected token error for non-loopback listen")
	}
	c.Token = "secret"
	if err := c.Validate(); err != nil {
		t.Fatalf("unexpected error with token: %v", err)
	}
}

func TestExampleTokenRejectedOnLAN(t *testing.T) {
	c := Default()
	c.Listen = "0.0.0.0:8787"
	c.Token = "change-me"
	if err := c.Validate(); err == nil {
		t.Fatal("expected example token to be rejected on a LAN bind")
	}
}

func TestLoopbackWithoutToken(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:8787", "localhost:8787", "[::1]:8787"} {
		c := Default()
		c.Listen = addr
		if err := c.Validate(); err != nil {
			t.Errorf("%s: %v", addr, err)
		}
	}
}

func TestLoadFileAndEnv(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "webtop.json")
	data := `{"listen":"127.0.0.1:9999","interval_ms":500,"history":120,"panels":{"gpu":false,"battery":true}}`
	if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WEBTOP_TOKEN", "envtok")
	c, err := Load(p, "")
	if err != nil {
		t.Fatal(err)
	}
	if c.Listen != "127.0.0.1:9999" || c.IntervalMS != 500 || c.History != 120 {
		t.Fatalf("unexpected config: %+v", c)
	}
	if c.Token != "envtok" {
		t.Fatalf("token env not applied: %q", c.Token)
	}
	// Panels merge with defaults: unspecified keys keep their default value.
	if !c.Panels.CPU || c.Panels.GPU || !c.Panels.Battery {
		t.Fatalf("panels did not merge as expected: %+v", c.Panels)
	}
}

func TestMissingFileUsesDefaults(t *testing.T) {
	c, err := Load(filepath.Join(t.TempDir(), "nope.json"), "")
	if err != nil {
		t.Fatal(err)
	}
	if c.Listen != Default().Listen || c.IntervalMS != 1000 {
		t.Fatalf("unexpected defaults: %+v", c)
	}
}

func TestListenFlagOverridesFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "webtop.json")
	data := `{"listen":"0.0.0.0:8787","token":"change-me"}`
	if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(p, ""); err == nil {
		t.Fatal("expected example token to be rejected without an override")
	}
	c, err := Load(p, "127.0.0.1:8799")
	if err != nil {
		t.Fatalf("override should allow a loopback bind: %v", err)
	}
	if c.Listen != "127.0.0.1:8799" {
		t.Fatalf("listen override not applied: %q", c.Listen)
	}
}

func TestIntervalBounds(t *testing.T) {
	c := Default()
	c.IntervalMS = 100
	if err := c.Validate(); err == nil {
		t.Fatal("expected interval error")
	}
	c.IntervalMS = 1000
	c.History = 10
	if err := c.Validate(); err == nil {
		t.Fatal("expected history error")
	}
}
