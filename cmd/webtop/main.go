package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"

	"github.com/HappyMonkeyAI/webtop/internal/app"
)

var version = "dev"

func main() {
	cfgPath := flag.String("config", "webtop.json", "config file (missing file uses defaults)")
	listen := flag.String("listen", "", "override listen address, e.g. 127.0.0.1:8787")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if err := app.Run(ctx, app.Options{
		ConfigPath: *cfgPath,
		Listen:     *listen,
		Version:    version,
	}); err != nil {
		log.Fatalf("webtop: %v", err)
	}
	log.Print("webtop stopped")
}
