package hub

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	"github.com/HappyMonkeyAI/webtop/internal/collect"
	"github.com/HappyMonkeyAI/webtop/internal/config"
)

type Options struct {
	Interval    time.Duration
	History     int
	Panels      config.Panels
	ProcessTop  int
	GPUProvider string
	SensorsURL  string
	Logf        func(string, ...any)
}

// Hub samples only while at least one viewer is subscribed. History is kept in
// memory; nothing is written to disk.
type Hub struct {
	opts    Options
	cfgJSON []byte

	mu      sync.Mutex
	subs    map[chan []byte]struct{}
	samples []collect.Sample
	cancel  context.CancelFunc
}

func New(opts Options) *Hub {
	if opts.Interval <= 0 {
		opts.Interval = time.Second
	}
	if opts.History <= 0 {
		opts.History = 300
	}
	if opts.Logf == nil {
		opts.Logf = log.Printf
	}
	cfgJSON, _ := json.Marshal(config.Public{
		IntervalMS: int(opts.Interval / time.Millisecond),
		History:    opts.History,
		Panels:     opts.Panels,
	})
	return &Hub{
		opts:    opts,
		cfgJSON: cfgJSON,
		subs:    make(map[chan []byte]struct{}),
	}
}

func (h *Hub) ConfigJSON() []byte { return h.cfgJSON }

func (h *Hub) Snapshot() *collect.Sample {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.samples) == 0 {
		return nil
	}
	s := h.samples[len(h.samples)-1]
	return &s
}

// Subscribe registers a viewer, starts sampling on the first one, and returns
// the initial hello payload. The cancel function must be called on disconnect.
func (h *Hub) Subscribe() (<-chan []byte, []byte, func()) {
	h.mu.Lock()
	ch := make(chan []byte, 8)
	h.subs[ch] = struct{}{}
	if len(h.subs) == 1 {
		h.startLocked()
	}
	hello := h.helloLocked()
	h.mu.Unlock()

	var once sync.Once
	cancel := func() {
		once.Do(func() { h.unsubscribe(ch) })
	}
	return ch, hello, cancel
}

func (h *Hub) unsubscribe(ch chan []byte) {
	h.mu.Lock()
	if _, ok := h.subs[ch]; ok {
		delete(h.subs, ch)
		close(ch)
	}
	if len(h.subs) == 0 {
		h.stopLocked()
	}
	h.mu.Unlock()
}

func (h *Hub) startLocked() {
	ctx, cancel := context.WithCancel(context.Background())
	h.cancel = cancel
	go h.run(ctx)
}

func (h *Hub) stopLocked() {
	if h.cancel != nil {
		h.cancel()
		h.cancel = nil
	}
}

func (h *Hub) Close() {
	h.mu.Lock()
	h.stopLocked()
	for ch := range h.subs {
		close(ch)
		delete(h.subs, ch)
	}
	h.mu.Unlock()
}

func (h *Hub) run(ctx context.Context) {
	core := collect.NewCore()

	var gpu *collect.GPUCollector
	if h.opts.Panels.GPU {
		provider := h.opts.GPUProvider
		if provider == "" {
			provider = "nvidia-smi"
		}
		if g, ok := collect.NewGPU(ctx, provider); ok {
			gpu = g
		} else {
			h.opts.Logf("gpu: %q not found; GPU panel will show unavailable", provider)
		}
	}

	var procs *collect.ProcCollector
	if h.opts.Panels.Processes {
		procs = collect.NewProc(h.opts.ProcessTop)
	}
	var sensors *collect.SensorCollector
	if h.opts.Panels.Sensors {
		sensors = collect.NewSensors(h.opts.SensorsURL)
	}

	var lastProcs *collect.ProcList
	var lastProcsAt time.Time
	var lastBattery *collect.Battery
	var lastBatteryAt time.Time
	var lastSensorsAt time.Time

	ticker := time.NewTicker(h.opts.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			s := collect.Sample{T: now.Unix()}
			core.Fill(&s, h.opts.Panels)
			if gpu != nil {
				if list := gpu.Latest(); len(list) > 0 {
					s.GPU = &list[0]
					if len(list) > 1 {
						s.GPUs = list
					}
				}
			}
			// Processes are rescanned every 5 s; keep the last set on the
			// intervening ticks so snapshots and new viewers always have it.
			if procs != nil && (lastProcsAt.IsZero() || now.Sub(lastProcsAt) >= 5*time.Second) {
				lastProcs = procs.Sample()
				lastProcsAt = now
			}
			s.Procs = lastProcs
			if h.opts.Panels.Battery && (lastBatteryAt.IsZero() || now.Sub(lastBatteryAt) >= 10*time.Second) {
				lastBattery = collect.ReadBattery()
				lastBatteryAt = now
			}
			s.Battery = lastBattery
			// The full LHM tree can be tens of KB, so it rides only on the
			// tick that refreshed it; viewers keep the last one they saw. A
			// failed read sends an empty set so stale values are cleared.
			if sensors != nil && (lastSensorsAt.IsZero() || now.Sub(lastSensorsAt) >= 5*time.Second) {
				lastSensorsAt = now
				s.Sensors = sensors.Sample()
				if s.Sensors == nil {
					s.Sensors = &collect.Sensors{}
				}
			}
			h.publish(s)
		}
	}
}

func (h *Hub) publish(s collect.Sample) {
	payload, err := json.Marshal(struct {
		Type   string         `json:"type"`
		Sample collect.Sample `json:"sample"`
	}{"tick", s})
	if err != nil {
		return
	}
	h.mu.Lock()
	if len(h.samples) >= h.opts.History {
		copy(h.samples, h.samples[1:])
		h.samples[len(h.samples)-1] = s
	} else {
		h.samples = append(h.samples, s)
	}
	for ch := range h.subs {
		select {
		case ch <- payload:
		default:
		}
	}
	h.mu.Unlock()
}

func (h *Hub) helloLocked() []byte {
	start := 0
	if len(h.samples) > 60 {
		start = len(h.samples) - 60
	}
	samples := h.samples[start:]
	if samples == nil {
		samples = []collect.Sample{}
	}
	b, _ := json.Marshal(struct {
		Type    string           `json:"type"`
		Config  json.RawMessage  `json:"config"`
		Samples []collect.Sample `json:"samples"`
	}{"hello", json.RawMessage(h.cfgJSON), samples})
	return b
}
