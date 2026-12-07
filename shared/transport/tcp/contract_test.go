package tcp_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"io"
	"math/big"
	"net"
	"testing"
	"time"

	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/contracttest"
	"github.com/anytty/anytty/shared/transport/streammux"
	tcptransport "github.com/anytty/anytty/shared/transport/tcp"
)

var plainTestBinding = transport.ChannelBinding{
	Kind: transport.ChannelBindingLocalUnix,
	Hash: sha256.Sum256([]byte("anytty/transport/tcp/plain-test-only")),
}

type tcpFactory struct {
	tls bool
}

func (factory tcpFactory) NewPair(ctx context.Context) (client, server transport.Session, cleanup func(), err error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, nil, nil, err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	dialCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	var sessions tcpListener
	if factory.tls {
		certificate, pool, err := testCertificate()
		if err != nil {
			_ = listener.Close()
			return nil, nil, nil, err
		}
		sessionListener, err := tcptransport.NewTLSListener(listener, &tls.Config{
			Certificates: []tls.Certificate{certificate},
			MinVersion:   tls.VersionTLS12,
		}, streammux.IDSpaceHigh)
		if err != nil {
			_ = listener.Close()
			return nil, nil, nil, err
		}
		sessions = sessionListener
		accepted := make(chan acceptResult, 1)
		go func() {
			session, err := sessionListener.AcceptSession(dialCtx)
			accepted <- acceptResult{session: session, err: err}
		}()
		client, err = tcptransport.DialTLSContext(dialCtx, "tcp", listener.Addr().String(), &tls.Config{
			RootCAs:    pool,
			MinVersion: tls.VersionTLS12,
		}, streammux.IDSpaceLow)
		if err != nil {
			_ = sessionListener.Close()
			return nil, nil, nil, err
		}
		result := <-accepted
		if result.err != nil {
			_ = client.Close()
			_ = sessionListener.Close()
			return nil, nil, nil, result.err
		}
		server = result.session
	} else {
		sessionListener, err := tcptransport.NewListener(listener, streammux.IDSpaceHigh, func(net.Conn) (transport.ChannelBinding, error) {
			return plainTestBinding, nil
		})
		if err != nil {
			_ = listener.Close()
			return nil, nil, nil, err
		}
		sessions = sessionListener
		accepted := make(chan acceptResult, 1)
		go func() {
			session, err := sessionListener.AcceptSession(dialCtx)
			accepted <- acceptResult{session: session, err: err}
		}()
		client, err = tcptransport.DialContext(dialCtx, "tcp", listener.Addr().String(), plainTestBinding, streammux.IDSpaceLow)
		if err != nil {
			_ = sessionListener.Close()
			return nil, nil, nil, err
		}
		result := <-accepted
		if result.err != nil {
			_ = client.Close()
			_ = sessionListener.Close()
			return nil, nil, nil, result.err
		}
		server = result.session
	}
	cleanup = func() {
		_ = client.Close()
		_ = server.Close()
		_ = sessions.Close()
	}
	return client, server, cleanup, nil
}

type acceptResult struct {
	session transport.Session
	err     error
}

type tcpListener interface {
	AcceptSession(context.Context) (transport.Session, error)
	Close() error
}

func TestSessionContract(t *testing.T) {
	contracttest.Run(t, tcpFactory{})
}

func TestTLSSessionContract(t *testing.T) {
	contracttest.Run(t, tcpFactory{tls: true})
}

func TestSessionCapabilitiesHaveNoMedia(t *testing.T) {
	client, server, cleanup, err := (tcpFactory{}).NewPair(context.Background())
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
	client, server, cleanup, err := (tcpFactory{tls: true}).NewPair(context.Background())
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

func TestNewSessionRejectsInvalidBinding(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer serverConn.Close()
	if _, err := tcptransport.NewSession(clientConn, transport.ChannelBinding{}, streammux.IDSpaceLow); err == nil {
		t.Fatal("zero binding was accepted")
	}
}

func TestNewTLSClientSessionRejectsUnverifiedPeer(t *testing.T) {
	certificate, _, err := testCertificate()
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	accepted := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			accepted <- err
			return
		}
		defer conn.Close()
		accepted <- tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{certificate}}).Handshake()
	}()
	conn, err := tls.Dial("tcp", listener.Addr().String(), &tls.Config{InsecureSkipVerify: true})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := <-accepted; err != nil {
		t.Fatal(err)
	}
	if _, err := tcptransport.NewTLSClientSession(conn, streammux.IDSpaceLow); err == nil {
		t.Fatal("unverified TLS client peer produced a channel binding")
	}
}

func TestRawTransportCloseWriteHalfClosesTCP(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	type accepted struct {
		conn net.Conn
		err  error
	}
	acceptedCh := make(chan accepted, 1)
	go func() {
		conn, err := listener.Accept()
		acceptedCh <- accepted{conn: conn, err: err}
	}()
	clientConn, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	acceptedConn := <-acceptedCh
	if acceptedConn.err != nil {
		t.Fatal(acceptedConn.err)
	}
	client, err := tcptransport.NewTransport(clientConn)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	server, err := tcptransport.NewTransport(acceptedConn.conn)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	if err := client.Send([]byte("last")); err != nil {
		t.Fatal(err)
	}
	closer, ok := client.(interface{ CloseWrite() error })
	if !ok {
		t.Fatal("TCP transport does not expose CloseWrite")
	}
	if err := closer.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	frame, err := server.Recv()
	if err != nil || !bytes.Equal(frame, []byte("last")) {
		t.Fatalf("Recv after CloseWrite = %q, %v", frame, err)
	}
	if _, err := server.Recv(); !errors.Is(err, io.EOF) {
		t.Fatalf("Recv after peer CloseWrite = %v, want EOF", err)
	}
}

func testCertificate() (tls.Certificate, *x509.CertPool, error) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "anytty-tcp-contract"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
		DNSNames:     []string{"localhost"},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, publicKey, privateKey)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	pool := x509.NewCertPool()
	pool.AddCert(parsed)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: privateKey}, pool, nil
}
