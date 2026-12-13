package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"time"
)

// This single-worker benchmark measures SHA-256 throughput, not whole-system stability.
func cmdBench(ctx context.Context, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("bench", flag.ContinueOnError)
	duration := fs.Duration("duration", 2*time.Second, "run time, 100ms to 10s")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 || *duration < 100*time.Millisecond || *duration > 10*time.Second {
		return fmt.Errorf("usage: bench --duration 100ms..10s")
	}
	buf := make([]byte, 64*1024)
	start := time.Now()
	until := start.Add(*duration)
	var n int64
	for time.Now().Before(until) {
		if err := ctx.Err(); err != nil {
			return err
		}
		digest := sha256.Sum256(buf)
		copy(buf, digest[:])
		n += int64(len(buf))
	}
	elapsed := time.Since(start).Seconds()
	return json.NewEncoder(out).Encode(map[string]any{"workload": "sha256-64KiB-single-worker-v1", "seconds": elapsed, "bytes": n, "MiB_per_second": float64(n) / (1024 * 1024) / elapsed})
}
