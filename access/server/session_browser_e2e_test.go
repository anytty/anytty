package server

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"path/filepath"
	"testing"

	"github.com/anytty/anytty/access/files"
	terminalprovider "github.com/anytty/anytty/access/provider/terminal"
	internalprotocol "github.com/anytty/anytty/internal/protocol"
	"github.com/anytty/anytty/proto/access/apipb"
	"github.com/anytty/anytty/proto/access/wire"
	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/memory"
)

// TestServeSessionBrowserProxyHalfClose covers the full Session-mode browser
// path: api.execute over the control stream issues the access token, the
// resource stream binds it, data flows through access/proxy, and a client
// CloseWrite becomes a TCP half-close that still allows the target response.
func TestServeSessionBrowserProxyHalfClose(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer connection.Close()
				buffer := make([]byte, 32<<10)
				for {
					count, readErr := connection.Read(buffer)
					if count > 0 {
						if _, writeErr := connection.Write(buffer[:count]); writeErr != nil {
							return
						}
					}
					if readErr != nil {
						return
					}
				}
			}()
		}
	}()

	server, err := New(Config{
		Socket: filepath.Join(t.TempDir(), "access.sock"),
		Files:  files.Config{TransferDir: t.TempDir()},
		Provider: func(context.Context) (terminalprovider.Provider, error) {
			return nil, errors.New("provider must not be dialed")
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = server.Close() }()

	client, serverSession, err := memory.NewSessionPair()
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := startServeSession(t, server, ctx, serverSession)
	control := openControlStream(t, ctx, client)
	helloOverControl(t, ctx, control)

	commandPayload, err := internalprotocol.EncodeApplicationCommand(&apipb.CommandEnvelope{
		Context: &apipb.RequestContext{
			RequestId:  "browser-open-1",
			ApiVersion: &apipb.ApiVersion{Major: 1},
			Session: &apipb.EndpointSessionStamp{
				EndpointId: "local",
				RouteId:    "session-browser-e2e",
				Generation: 1,
			},
		},
		Command: &apipb.CommandEnvelope_BrowserProxyOpen{BrowserProxyOpen: &apipb.BrowserProxyOpenCommand{
			Host: "127.0.0.1",
			Port: uint32(listener.Addr().(*net.TCPAddr).Port),
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	requestPayload, err := internalprotocol.EncodeRequestPayload(internalprotocol.Request{
		ID:     1,
		Method: "api.execute",
		Params: commandPayload,
	})
	if err != nil {
		t.Fatal(err)
	}
	sendControlFrame(t, ctx, control, 0, wire.TypeRequest, requestPayload)
	channel, typ, responsePayload := recvControlFrame(t, ctx, control)
	if channel != 0 || typ != wire.TypeResponse {
		t.Fatalf("browser open response channel=%d type=%d", channel, typ)
	}
	response, err := internalprotocol.DecodeResponsePayload(responsePayload)
	if err != nil {
		t.Fatal(err)
	}
	result, err := internalprotocol.DecodeApplicationResult(response.Result)
	if err != nil {
		t.Fatal(err)
	}
	opened := result.GetBrowserProxyOpen()
	if opened == nil {
		t.Fatalf("browser open failed: %v", result.GetError())
	}
	token := opened.GetResource().GetOpaqueToken()
	if len(token) < 2 {
		t.Fatalf("browser open token is too short: %d bytes", len(token))
	}
	resourceChannel := binary.BigEndian.Uint16(token[:2])
	if resourceChannel == 0 {
		t.Fatal("browser open token did not embed a resource channel")
	}

	resource, err := client.OpenStream(ctx, transport.StreamSpec{
		StreamID:     "browser-resource",
		ResourceKind: resourceKindBrowserProxy,
		OpaqueToken:  token,
	})
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte("session-browser-half-close")
	frame, err := wire.EncodeFrame(resourceChannel, wire.TypeBrowserData, payload)
	if err != nil {
		t.Fatal(err)
	}
	if err := resource.Send(ctx, frame); err != nil {
		t.Fatal(err)
	}
	if err := resource.CloseWrite(); err != nil {
		t.Fatal(err)
	}

	recvCtx, recvCancel := context.WithTimeout(ctx, sessionResourceTimeout)
	defer recvCancel()
	echoFrame, err := resource.Recv(recvCtx)
	if err != nil {
		t.Fatalf("receive browser echo: %v", err)
	}
	echoChannel, echoType, echoPayload, err := wire.DecodeFrame(echoFrame)
	if err != nil {
		t.Fatal(err)
	}
	if echoChannel != resourceChannel || echoType != wire.TypeBrowserData || string(echoPayload) != string(payload) {
		t.Fatalf("browser echo channel=%d type=%d payload=%q", echoChannel, echoType, echoPayload)
	}
	if _, err := resource.Recv(recvCtx); !errors.Is(err, io.EOF) {
		t.Fatalf("browser resource after target close = %v, want io.EOF", err)
	}

	// The half-close and resource teardown must not disturb the control stream.
	payloadHello, err := internalprotocol.EncodeHelloPayload(internalprotocol.Hello{Version: wire.Version, Server: ModuleName})
	if err != nil {
		t.Fatal(err)
	}
	sendControlFrame(t, ctx, control, 0, wire.TypeHello, payloadHello)
	controlChannel, controlType, _ := recvControlFrame(t, ctx, control)
	if controlChannel != 0 || controlType != wire.TypeError {
		t.Fatalf("control after browser half-close channel=%d type=%d, want TypeError", controlChannel, controlType)
	}

	cancel()
	if err := waitServeSession(t, done); !errors.Is(err, context.Canceled) && err != nil {
		t.Fatalf("ServeSession = %v, want context.Canceled or nil", err)
	}
}
