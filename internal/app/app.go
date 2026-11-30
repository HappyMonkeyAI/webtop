// Package app wires config, hub and HTTP server into one runnable panel.
// cmd/webtop (headless) and cmd/webtop-tray (desktop launcher) both use it so
// the serving behaviour is defined exactly once.
package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/HappyMonkeyAI/webtop/internal/config"
	"github.com/HappyMonkeyAI/webtop/internal/hub"
	"github.com/HappyMonkeyAI/webtop/internal/server"
)

// Options configures one run of the panel.
type Options struct {
	// ConfigPath is the -config value; "" means webtop.json.
	ConfigPath string
	// Listen overrides config "listen" when non-empty (the -listen flag).
	Listen  string
	Version string
	// Logf receives startup and shutdown lines. Defaults to log.Printf.
	Logf func(string, ...any)
}

// Instance is a panel that is already accepting connections. The socket is
// bound synchronously so callers can report a bind failure before serving.
type Instance struct {
	cfg   config.Config
	addr  net.Addr
	hub   *hub.Hub
	srv   *http.Server
	logf  func(string, ...any)
	serve chan error
	once  sync.Once
}

// Start loads config, binds the listen address, and serves in the background.
func Start(opts Options) (*Instance, error) {
	logf := opts.Logf
	if logf == nil {
		logf = log.Printf
	}

	cfg, err := config.Load(opts.ConfigPath, opts.Listen)
	if err != nil {
		return nil, err
	}

	h := hub.New(hub.Options{
		Interval:    time.Duration(cfg.IntervalMS) * time.Millisecond,
		History:     cfg.History,
		Panels:      cfg.Panels,
		ProcessTop:  cfg.Processes.Top,
		GPUProvider: cfg.GPU.Provider,
		SensorsURL:  cfg.Sensors.URL,
		Logf:        logf,
	})

	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return nil, fmt.Errorf("listen %s: %w", cfg.Listen, err)
	}

	inst := &Instance{
		cfg:  cfg,
		addr: ln.Addr(),
		hub:  h,
		logf: logf,
		srv: &http.Server{
			Handler:           server.New(cfg, h).Handler(),
			ReadHeaderTimeout: 5 * time.Second,
			IdleTimeout:       90 * time.Second,
		},
		serve: make(chan error, 1),
	}

	logf("webtop %s listening on http://%s", opts.Version, inst.Addr())
	if cfg.Token != "" {
		logf("token auth enabled; open /?token=<token> once per browser")
	}

	go func() {
		err := inst.srv.Serve(ln)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		inst.serve <- err
	}()

	return inst, nil
}

// Addr is the bound address, useful when config listen used port 0.
func (i *Instance) Addr() string { return i.addr.String() }

// BaseURL is a browser URL for the panel on this machine. A wildcard bind is
// reported as 127.0.0.1 so the URL is always clickable.
func (i *Instance) BaseURL() string {
	host, port, err := net.SplitHostPort(i.addr.String())
	if err != nil {
		return "http://" + i.addr.String()
	}
	if host == "" || isWildcard(host) {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port)
}

// LoginURL adds ?token=… when a token is configured, mirroring the query-param
// login the server accepts on first visit.
func (i *Instance) LoginURL() string {
	if i.cfg.Token == "" {
		return i.BaseURL()
	}
	return i.BaseURL() + "/?token=" + url.QueryEscape(i.cfg.Token)
}

// Token is the configured shared token, or "" when auth is off.
func (i *Instance) Token() string { return i.cfg.Token }

// Wait blocks until the server stops and reports a non-nil error only when it
// failed unexpectedly. Call it at most once.
func (i *Instance) Wait() error { return <-i.serve }

// Close stops the HTTP server and every collector. It is safe to call twice.
func (i *Instance) Close() error {
	var err error
	i.once.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err = i.srv.Shutdown(ctx)
		i.hub.Close()
	})
	return err
}

// Run serves until ctx is cancelled or the server dies, then shuts down.
func Run(ctx context.Context, opts Options) error {
	inst, err := Start(opts)
	if err != nil {
		return err
	}
	defer inst.Close()

	select {
	case <-ctx.Done():
		opts.Logf("webtop stopping")
	case err := <-inst.serve:
		if err != nil {
			return err
		}
	}
	return nil
}

func isWildcard(host string) bool {
	if host == "0.0.0.0" || host == "::" {
		return true
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsUnspecified()
}
