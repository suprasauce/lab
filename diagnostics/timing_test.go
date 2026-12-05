package diagnostics

import (
	"context"
	"sync"
	"testing"
)

func TestTimingsAreContextScopedAndSafeForConcurrentCalls(t *testing.T) {
	ctx, timings := WithTimings(context.Background())
	_, other := WithTimings(context.Background())
	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 100 {
				Measure(ctx, "query")()
			}
		}()
	}
	wg.Wait()
	got := timings.Snapshot()
	if got["query"].Calls != 1000 || got["query"].DurationNS < 0 {
		t.Fatalf("unexpected timings: %v", got)
	}
	delete(got, "query")
	if timings.Snapshot()["query"].Calls != 1000 || len(other.Snapshot()) != 0 {
		t.Fatal("snapshots or profiling contexts share mutable state")
	}
	Measure(context.Background(), "disabled")()
}
