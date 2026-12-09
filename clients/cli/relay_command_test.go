package cli

import (
	"bytes"
	"context"
	"strings"
	"sync"
	"testing"
	"time"
)

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestRelayServeCommandRequiresSecret(t *testing.T) {
	t.Setenv(relaySecretEnvVar, "")
	cmd := newRootCmd()
	var stdout, stderr syncBuffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"relay", "serve", "--listen", "127.0.0.1:0", "--signal-listen", "127.0.0.1:0"})
	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected error when --secret and ANYTTY_RELAY_SECRET are both empty")
	}
	if !strings.Contains(err.Error(), "--secret") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRelayServeCommandStartsWithSecretAndShutsDownOnCancel(t *testing.T) {
	const testSecret = "cli-test-relay-secret-never-logged"
	t.Setenv(relaySecretEnvVar, testSecret)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cmd := newRootCmd()
	var stdout, stderr syncBuffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{
		"relay", "serve",
		"--listen", "127.0.0.1:0",
		"--signal-listen", "127.0.0.1:0",
		"--public-ip", "127.0.0.1",
	})

	done := make(chan error, 1)
	go func() {
		done <- cmd.ExecuteContext(ctx)
	}()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(stdout.String(), "AnyTTY self-hosted relay listening") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !strings.Contains(stdout.String(), "AnyTTY self-hosted relay listening") {
		cancel()
		t.Fatalf("relay serve did not print startup banner; out=%q err=%q", stdout.String(), stderr.String())
	}
	if strings.Contains(stdout.String(), testSecret) || strings.Contains(stderr.String(), testSecret) {
		cancel()
		t.Fatal("relay serve leaked secret to output")
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("relay serve returned error on clean shutdown: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for relay serve to exit after context cancellation")
	}
}
