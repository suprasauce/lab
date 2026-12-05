// Package diagnostics records opt-in backtest profiling measurements.
package diagnostics

import (
	"context"
	"sync"
	"time"
)

type Metric struct {
	Calls      int64 `json:"calls"`
	DurationNS int64 `json:"duration_ns"`
}

type Timings struct {
	mu      sync.Mutex
	metrics map[string]Metric
}

type contextKey struct{}

func WithTimings(ctx context.Context) (context.Context, *Timings) {
	t := &Timings{metrics: make(map[string]Metric)}
	return context.WithValue(ctx, contextKey{}, t), t
}

// Measure includes query waiting, row transfer, scanning, and method overhead.
// Nested measurements overlap and must not be added together.
func Measure(ctx context.Context, name string) func() {
	t, ok := ctx.Value(contextKey{}).(*Timings)
	if !ok {
		return func() {}
	}
	start := time.Now()
	return func() {
		elapsed := time.Since(start)
		t.mu.Lock()
		metric := t.metrics[name]
		metric.Calls++
		metric.DurationNS += int64(elapsed)
		t.metrics[name] = metric
		t.mu.Unlock()
	}
}

func (t *Timings) Snapshot() map[string]Metric {
	t.mu.Lock()
	defer t.mu.Unlock()
	copy := make(map[string]Metric, len(t.metrics))
	for name, metric := range t.metrics {
		copy[name] = metric
	}
	return copy
}
