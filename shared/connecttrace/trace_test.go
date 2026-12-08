package connecttrace

import (
	"bytes"
	"context"
	"log"
	"strings"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc/metadata"
)

func TestTracePropagatesWithoutMutatingCallerMetadata(t *testing.T) {
	parent := metadata.NewOutgoingContext(context.Background(), metadata.Pairs("other", "retained"))
	ctx, _ := Start(parent, "client")
	md, _ := metadata.FromOutgoingContext(ctx)
	server, _ := Start(metadata.NewIncomingContext(context.Background(), md), "server")
	if ID(server) != ID(ctx) {
		t.Fatal("trace did not cross RPC metadata")
	}
	original, _ := metadata.FromOutgoingContext(parent)
	if len(original.Get(header)) != 0 || md.Get("other")[0] != "retained" {
		t.Fatal("metadata ownership violated")
	}
}

func TestTraceRejectsUntrustedInvalidIDs(t *testing.T) {
	ctx, _ := Start(metadata.NewIncomingContext(context.Background(), metadata.Pairs(header, "invalid\nsecret")), "server")
	if _, err := uuid.Parse(ID(ctx)); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentComponentsHaveDistinctSpansWithinOneTrace(t *testing.T) {
	ctx, parent := Start(context.Background(), "cloud_route")
	_, first := Start(ctx, "edge_session")
	_, second := Start(ctx, "edge_session")
	if parent.id != first.id || first.id != second.id {
		t.Fatal("attempts lost shared trace identity")
	}
	seen := map[string]bool{}
	for _, trace := range []*Trace{parent, first, second} {
		if id, err := uuid.Parse(trace.spanID); err != nil || id == uuid.Nil || seen[trace.spanID] {
			t.Fatal("attempt span is invalid or reused")
		}
		seen[trace.spanID] = true
	}
}

func TestEventLogsCorrelatedTraceIDAndSanitizesValues(t *testing.T) {
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })

	ctx, _ := Start(context.Background(), "cloud_route")
	buf.Reset()
	Event(ctx, "cloud_peer", "relay_hedge_triggered", "reason", "no srflx\ninjected", "elapsed_ms", int64(42))

	got := buf.String()
	wantTrace := "trace_id=" + ID(ctx)
	for _, token := range []string{wantTrace, "component=cloud_peer", "event=relay_hedge_triggered", "reason=no_srflx_injected", "elapsed_ms=42"} {
		if !strings.Contains(got, token) {
			t.Fatalf("event log missing %q: %s", token, got)
		}
	}
	if strings.Count(strings.TrimSpace(got), "\n") != 0 {
		t.Fatalf("event log allowed newline injection: %q", got)
	}
}
