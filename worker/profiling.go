package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"sync"
	"time"

	"optionsbacktest/diagnostics"
)

// CPU profiling is process-wide; never block a job waiting for another profile.
var profileMu sync.Mutex

func (p *WorkerPool) profileJob(ctx context.Context, id int64) (context.Context, func()) {
	dir := os.Getenv("LAB_PROFILE_DIR")
	if dir == "" {
		return ctx, func() {}
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		p.logger.Error("cannot create profile directory", "error", err)
		return ctx, func() {}
	}
	ctx, timings := diagnostics.WithTimings(ctx)
	prefix := filepath.Join(dir, fmt.Sprintf("backtest_%d", id))
	var cpu *os.File
	if profileMu.TryLock() {
		var err error
		cpu, err = os.Create(prefix + ".cpu.pprof")
		if err == nil {
			err = pprof.StartCPUProfile(cpu)
		}
		if err != nil {
			if cpu != nil {
				cpu.Close()
				cpu = nil
			}
			profileMu.Unlock()
			p.logger.Error("cannot start CPU profile", "error", err)
		}
	}
	var before runtime.MemStats
	runtime.ReadMemStats(&before)
	started := time.Now()
	return ctx, func() {
		elapsed := time.Since(started)
		if cpu != nil {
			pprof.StopCPUProfile()
			cpu.Close()
			profileMu.Unlock()
		}
		var after runtime.MemStats
		runtime.ReadMemStats(&after)
		report := struct {
			ID             int64                         `json:"backtest_id"`
			DurationNS     int64                         `json:"duration_ns"`
			AllocatedBytes uint64                        `json:"allocated_bytes"`
			HeapAllocBytes uint64                        `json:"heap_alloc_bytes"`
			Metrics        map[string]diagnostics.Metric `json:"metrics"`
		}{id, int64(elapsed), after.TotalAlloc - before.TotalAlloc, after.HeapAlloc, timings.Snapshot()}
		data, err := json.MarshalIndent(report, "", "  ")
		if err == nil {
			err = os.WriteFile(prefix+".timings.json", data, 0644)
		}
		if err != nil {
			p.logger.Error("cannot write timing report", "error", err)
		}
		p.logger.Info("backtest profile saved", "backtest_id", id, "path", prefix, "duration", elapsed.String())
	}
}
