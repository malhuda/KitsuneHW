package main

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
)

func TestBench(t *testing.T) {
	var out bytes.Buffer
	if err := cmdBench(context.Background(), []string{"--duration", "0s"}, &out); err == nil {
		t.Fatal("accepted zero duration")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := cmdBench(ctx, nil, &out); err != context.Canceled {
		t.Fatalf("cancel: %v", err)
	}
	if err := cmdBench(context.Background(), []string{"--duration", "100ms"}, &out); err != nil {
		t.Fatal(err)
	}
	var result struct {
		Bytes int64
		Rate  float64 `json:"MiB_per_second"`
	}
	if err := json.Unmarshal(out.Bytes(), &result); err != nil || result.Bytes <= 0 || result.Rate <= 0 {
		t.Fatal("invalid benchmark result", out.String())
	}
}
