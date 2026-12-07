package local

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	protocoladapter "github.com/anytty/anytty/access/engine/adapter/protocol"
	"github.com/anytty/anytty/access/engine/endpoint"
	clientruntime "github.com/anytty/anytty/access/engine/runtime"
	terminalprovider "github.com/anytty/anytty/access/provider/terminal"
	accessserver "github.com/anytty/anytty/access/server"
	"github.com/anytty/anytty/proto/access/apipb"
)

func TestDialerConnectsOverSessionAndExecutesLocalCommand(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	socket := filepath.Join(t.TempDir(), "access.sock")
	server, err := accessserver.New(accessserver.Config{
		Socket: socket,
		Provider: func(context.Context) (terminalprovider.Provider, error) {
			return nil, errors.New("terminal provider is not used by storage")
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = server.Close() }()
	go func() { _ = server.Serve(ctx) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, statErr := os.Stat(socket); statErr == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("access socket did not appear")
		}
		time.Sleep(10 * time.Millisecond)
	}

	target, ok := endpoint.DefaultRegistry().DefaultEndpoint()
	if !ok {
		t.Fatal("default local endpoint is unavailable")
	}
	owner := clientruntime.NewSessionOwner()
	defer owner.Close()
	attempt, err := owner.BeginRouteAttempt(target, endpoint.DefaultLocalRouteID, clientruntime.ConnectIntentInteractive)
	if err != nil {
		t.Fatalf("begin local attempt: %v", err)
	}
	ready, err := NewDialer(Options{SocketOverride: socket, ClientName: "local-session-e2e"}).Connect(ctx, attempt)
	if err != nil {
		t.Fatalf("connect over session: %v", err)
	}
	defer func() { _ = ready.Close() }()
	if ready.Stamp() != attempt.Stamp() {
		t.Fatalf("ready stamp = %#v, want %#v", ready.Stamp(), attempt.Stamp())
	}
	capabilities := ready.Readiness().SessionCapabilities
	if !capabilities.Known() || capabilities.TransportKind != "unix" || !capabilities.ReliableStreams {
		t.Fatalf("session capabilities = %#v", capabilities)
	}
	application, ok := ready.(*protocoladapter.ApplicationClient)
	if !ok {
		t.Fatalf("ready session type = %T", ready)
	}
	if _, err := application.StoragePut(ctx, &apipb.StoragePutCommand{
		Key:   &apipb.StorageKey{AppId: "local-session-e2e", Scope: apipb.StorageScope_STORAGE_SCOPE_PRIVATE, Key: "k"},
		Value: []byte("session-value"),
	}); err != nil {
		t.Fatalf("storage put through session: %v", err)
	}
	got, err := application.StorageGet(ctx, &apipb.StorageGetCommand{
		Key: &apipb.StorageKey{AppId: "local-session-e2e", Scope: apipb.StorageScope_STORAGE_SCOPE_PRIVATE, Key: "k"},
	})
	if err != nil {
		t.Fatalf("storage get through session: %v", err)
	}
	if string(got.GetEntry().GetValue()) != "session-value" {
		t.Fatalf("storage value = %q", got.GetEntry().GetValue())
	}
}
