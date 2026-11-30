package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"time"

	"github.com/HappyMonkeyAI/webtop/internal/config"
	"github.com/HappyMonkeyAI/webtop/internal/hub"
	"github.com/HappyMonkeyAI/webtop/internal/server"
)

var version = "dev"

func main() {
	cfgPath := flag.String("config", "webtop.json", "config file (missing file uses defaults)")
	listen := flag.String("listen", "", "override listen address, e.g. 127.0.0.1:8787")
	flag.Parse()

	cfg, err := config.Load(*cfgPath, *listen)
	if err != nil {
		log.Fatalf("webtop: %v", err)
	}

	h := hub.New(hub.Options{
		Interval:    time.Duration(cfg.IntervalMS) * time.Millisecond,
		History:     cfg.History,
		Panels:      cfg.Panels,
		ProcessTop:  cfg.Processes.Top,
		GPUProvider: cfg.GPU.Provider,
		SensorsURL:  cfg.Sensors.URL,
	})
	srv := server.New(cfg, h)

	httpSrv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       90 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("webtop %s listening on http://%s", version, cfg.Listen)
		if cfg.Token != "" {
			log.Print("token auth enabled; open /?token=<token> once per browser")
		}
		errCh <- httpSrv.ListenAndServe()
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	select {
	case <-ctx.Done():
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("webtop: %v", err)
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(shutdownCtx)
	h.Close()
	log.Print("webtop stopped")
}
