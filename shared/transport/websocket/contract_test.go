package websocket_test

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/contracttest"
	"github.com/anytty/anytty/shared/transport/streammux"
	wstransport "github.com/anytty/anytty/shared/transport/websocket"
	"golang.org/x/net/websocket"
)

const testProtocol = "anytty-transport-v1"

var plainWSBinding = transport.ChannelBinding{
	Kind: transport.ChannelBindingLocalUnix,
	Hash: sha256.Sum256([]byte("anytty/transport/websocket/plain-test-only")),
}

type websocketFactory struct {
	tls bool
}

func (factory websocketFactory) NewPair(ctx context.Context) (client, server transport.Session, cleanup func(), err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	sink := &sessionSink{sessions: make(chan transport.Session, 1)}
	options := wstransport.ServerOptions{
		Authorize: func(*http.Request) error { return nil },
		Handler:   sink,
		IDSpace:   streammux.IDSpaceHigh,
		Protocol:  testProtocol,
	}
	if !factory.tls {
		options.Binding = func(*http.Request) (transport.ChannelBinding, error) {
			return plainWSBinding, nil
		}
	}
	handler, err := wstransport.NewServer(options)
	if err != nil {
		return nil, nil, nil, err
	}
	var httpServer *httptest.Server
	if factory.tls {
		httpServer = httptest.NewTLSServer(handler)
	} else {
		httpServer = httptest.NewServer(handler)
	}
	cleanup = func() {
		if client != nil {
			_ = client.Close()
		}
		if server != nil {
			_ = server.Close()
		}
		httpServer.Close()
	}

	config, err := websocket.NewConfig(websocketURL(httpServer.URL)+"/session", httpServer.URL)
	if err != nil {
		cleanup()
		return nil, nil, nil, err
	}
	config.Protocol = []string{testProtocol}
	clientOptions := wstransport.ClientOptions{
		Config:  config,
		IDSpace: streammux.IDSpaceLow,
	}
	if factory.tls {
		pool := x509.NewCertPool()
		pool.AddCert(httpServer.Certificate())
		clientOptions.TLSConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	} else {
		clientOptions.Binding = plainWSBinding
	}
	dialCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	client, err = wstransport.Dial(dialCtx, clientOptions)
	if err != nil {
		cleanup()
		return nil, nil, nil, err
	}
	select {
	case server = <-sink.sessions:
	case <-dialCtx.Done():
		cleanup()
		return nil, nil, nil, dialCtx.Err()
	}
	return client, server, cleanup, nil
}

func TestSessionContract(t *testing.T) {
	contracttest.Run(t, websocketFactory{})
}

func TestTLSSessionContract(t *testing.T) {
	contracttest.Run(t, websocketFactory{tls: true})
}

func TestSessionCapabilitiesHaveNoMedia(t *testing.T) {
	client, server, cleanup, err := (websocketFactory{}).NewPair(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	for _, session := range []transport.Session{client, server} {
		caps := session.Capabilities()
		if !caps.ReliableStreams || !caps.HalfClose || caps.UnreliableMedia || caps.Datagrams || caps.WebTransport || caps.MaxMediaFrameBytes != 0 {
			t.Fatalf("unexpected capabilities: %+v", caps)
		}
	}
	if _, err := client.OpenMedia(context.Background(), transport.MediaSpec{}); !errors.Is(err, transport.ErrMediaUnsupported) {
		t.Fatalf("OpenMedia = %v, want ErrMediaUnsupported", err)
	}
	if _, err := server.AcceptMedia(context.Background()); !errors.Is(err, transport.ErrMediaUnsupported) {
		t.Fatalf("AcceptMedia = %v, want ErrMediaUnsupported", err)
	}
}

func TestTLSPeerBindingsMatchAndUseExporterKind(t *testing.T) {
	client, server, cleanup, err := (websocketFactory{tls: true}).NewPair(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	clientBinding, err := client.PeerBinding()
	if err != nil {
		t.Fatal(err)
	}
	serverBinding, err := server.PeerBinding()
	if err != nil {
		t.Fatal(err)
	}
	if clientBinding.Kind != transport.ChannelBindingTLSExporter || serverBinding.Kind != transport.ChannelBindingTLSExporter {
		t.Fatalf("binding kinds = %q/%q", clientBinding.Kind, serverBinding.Kind)
	}
	if clientBinding != serverBinding {
		t.Fatalf("TLS exporter bindings differ: %x/%x", clientBinding.Hash, serverBinding.Hash)
	}
}

func TestPlainDialRequiresExplicitBinding(t *testing.T) {
	config, err := websocket.NewConfig("ws://127.0.0.1:1/session", "http://127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wstransport.Dial(context.Background(), wstransport.ClientOptions{Config: config, IDSpace: streammux.IDSpaceLow}); err == nil {
		t.Fatal("plain ws without an explicit binding was accepted")
	}
}

func TestPlainServerRequiresBindingResolver(t *testing.T) {
	handler, err := wstransport.NewServer(wstransport.ServerOptions{
		Authorize: func(*http.Request) error { return nil },
		Handler:   wstransport.SessionHandlerFunc(func(context.Context, transport.Session) {}),
		IDSpace:   streammux.IDSpaceHigh,
	})
	if err != nil {
		t.Fatal(err)
	}
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	config, err := websocket.NewConfig(websocketURL(httpServer.URL)+"/session", httpServer.URL)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := websocket.DialConfig(config)
	if err == nil {
		_ = conn.Close()
		t.Fatal("plain WebSocket server upgraded without a binding resolver")
	}
}

func TestServerRequiresAuthorizer(t *testing.T) {
	if _, err := wstransport.NewServer(wstransport.ServerOptions{
		Handler: wstransport.SessionHandlerFunc(func(context.Context, transport.Session) {}),
		IDSpace: streammux.IDSpaceHigh,
	}); err == nil {
		t.Fatal("server without authorize callback was accepted")
	}
}

func websocketURL(httpURL string) string {
	return strings.Replace(httpURL, "http", "ws", 1)
}

type sessionSink struct {
	sessions chan transport.Session
}

func (sink *sessionSink) ServeSession(_ context.Context, session transport.Session) {
	sink.sessions <- session
	<-session.Done()
}
