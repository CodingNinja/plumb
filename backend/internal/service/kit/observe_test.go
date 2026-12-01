package kit

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestObserveRequest(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	ctx := context.Background()
	observeRequest(ctx, log, "a.b", time.Millisecond, map[string]int{"x": 1}, nil)
	if out := buf.String(); !strings.Contains(out, "level=DEBUG") || !strings.Contains(out, "result_bytes=7") || !strings.Contains(out, "took=") {
		t.Fatalf("debug line: %s", out)
	}
	buf.Reset()
	observeRequest(ctx, log, "a.b", 200*time.Millisecond, "hi", nil)
	if out := buf.String(); !strings.Contains(out, "level=INFO") || !strings.Contains(out, "slow request") || !strings.Contains(out, "method=a.b") {
		t.Fatalf("slow line: %s", out)
	}
	buf.Reset()
	info := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo}))
	observeRequest(ctx, info, "a.b", time.Millisecond, "hi", nil)
	if buf.Len() != 0 {
		t.Fatalf("fast op logged at info: %s", buf.String())
	}
}
