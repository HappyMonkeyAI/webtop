package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"os"
	"strings"
)

type Panels struct {
	CPU       bool `json:"cpu"`
	Memory    bool `json:"memory"`
	Disk      bool `json:"disk"`
	Network   bool `json:"network"`
	GPU       bool `json:"gpu"`
	Processes bool `json:"processes"`
	Sensors   bool `json:"sensors"`
	Battery   bool `json:"battery"`
	Clock     bool `json:"clock"`
	System    bool `json:"system"`
}

type Processes struct {
	Top int `json:"top"`
}

type GPU struct {
	Provider string `json:"provider"`
}

type Sensors struct {
	URL string `json:"url"`
}

type Config struct {
	Listen     string    `json:"listen"`
	Token      string    `json:"token"`
	IntervalMS int       `json:"interval_ms"`
	History    int       `json:"history"`
	Panels     Panels    `json:"panels"`
	Processes  Processes `json:"processes"`
	GPU        GPU       `json:"gpu"`
	Sensors    Sensors   `json:"sensors"`
}

func Default() Config {
	return Config{
		Listen:     "127.0.0.1:8787",
		IntervalMS: 1000,
		History:    300,
		Panels: Panels{
			CPU:     true,
			Memory:  true,
			Disk:    true,
			Network: true,
			GPU:     true,
			Clock:   true,
			System:  true,
		},
		Processes: Processes{Top: 8},
		GPU:       GPU{Provider: "nvidia-smi"},
		Sensors:   Sensors{URL: "http://127.0.0.1:8085/data.json"},
	}
}

// Load reads path, applies environment overrides, then the optional listen
// override (from the -listen flag), and validates. A missing file is not an
// error: defaults are used so the binary can start instantly.
func Load(path, listenOverride string) (Config, error) {
	cfg := Default()
	if path == "" {
		path = "webtop.json"
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return cfg, err
		}
		return cfg, cfg.finalize(listenOverride)
	}

	warnUnknownKeys(data)
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, cfg.finalize(listenOverride)
}

func (c *Config) finalize(listenOverride string) error {
	c.applyEnv()
	if listenOverride != "" {
		c.Listen = listenOverride
	}
	return c.Validate()
}

var knownKeys = map[string]bool{
	"listen": true, "token": true, "interval_ms": true, "history": true,
	"panels": true, "processes": true, "gpu": true, "sensors": true,
}

func warnUnknownKeys(data []byte) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return
	}
	for k := range raw {
		if !knownKeys[k] {
			log.Printf("config: ignoring unknown key %q", k)
		}
	}
}

func (c *Config) applyEnv() {
	if v := os.Getenv("WEBTOP_LISTEN"); v != "" {
		c.Listen = v
	}
	if v, ok := os.LookupEnv("WEBTOP_TOKEN"); ok {
		c.Token = v
	}
}

func (c Config) Validate() error {
	if _, _, err := net.SplitHostPort(c.Listen); err != nil {
		return fmt.Errorf("listen %q: %w", c.Listen, err)
	}
	if c.IntervalMS < 250 || c.IntervalMS > 10000 {
		return errors.New("interval_ms must be between 250 and 10000")
	}
	if c.History < 30 || c.History > 3600 {
		return errors.New("history must be between 30 and 3600")
	}
	if c.Token == "" && !isLoopback(c.Listen) {
		return errors.New("token required when listen is not loopback (set \"token\" or WEBTOP_TOKEN)")
	}
	if c.Token == "change-me" && !isLoopback(c.Listen) {
		return errors.New("replace the example token before binding a non-loopback address")
	}
	return nil
}

func isLoopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	switch strings.ToLower(host) {
	case "localhost", "127.0.0.1", "::1", "[::1]":
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

type Public struct {
	IntervalMS int    `json:"interval_ms"`
	History    int    `json:"history"`
	Panels     Panels `json:"panels"`
}

func (c Config) PublicJSON() []byte {
	b, _ := json.Marshal(Public{
		IntervalMS: c.IntervalMS,
		History:    c.History,
		Panels:     c.Panels,
	})
	return b
}
