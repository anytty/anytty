package ssh_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/contracttest"
	sshtransport "github.com/anytty/anytty/shared/transport/ssh"
	"github.com/anytty/anytty/shared/transport/streammux"
	gossh "golang.org/x/crypto/ssh"
)

type sshFactory struct{}

func (factory sshFactory) NewPair(ctx context.Context) (client, server transport.Session, cleanup func(), err error) {
	serverHost, err := newTestSSHServer()
	if err != nil {
		return nil, nil, nil, err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	acceptCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	source := &testChannelSource{server: serverHost}
	listener, err := sshtransport.NewListener(source, serverHost.hostPublicKey, streammux.IDSpaceHigh)
	if err != nil {
		_ = serverHost.Close()
		return nil, nil, nil, err
	}
	clientConn, hostKey, err := dialTestSSHClient(serverHost.Addr())
	if err != nil {
		_ = listener.Close()
		return nil, nil, nil, err
	}
	channel, requests, err := clientConn.OpenChannel("session", nil)
	if err != nil {
		_ = clientConn.Close()
		_ = listener.Close()
		return nil, nil, nil, err
	}
	go gossh.DiscardRequests(requests)

	server, err = listener.AcceptSession(acceptCtx)
	if err != nil {
		_ = channel.Close()
		_ = clientConn.Close()
		_ = listener.Close()
		return nil, nil, nil, err
	}
	client, err = sshtransport.NewClientSession(channel, hostKey, []string{gossh.FingerprintSHA256(serverHost.hostPublicKey)}, streammux.IDSpaceLow)
	if err != nil {
		_ = server.Close()
		_ = clientConn.Close()
		_ = listener.Close()
		return nil, nil, nil, err
	}
	cleanup = func() {
		_ = client.Close()
		_ = server.Close()
		_ = clientConn.Close()
		_ = listener.Close()
	}
	return client, server, cleanup, nil
}

func TestSessionContract(t *testing.T) {
	contracttest.Run(t, sshFactory{})
}

func TestSessionCapabilitiesHaveNoMedia(t *testing.T) {
	client, server, cleanup, err := (sshFactory{}).NewPair(context.Background())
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

func TestClientAndServerHostKeyBindingsMatch(t *testing.T) {
	client, server, cleanup, err := (sshFactory{}).NewPair(context.Background())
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
	if clientBinding.Kind != transport.ChannelBindingSSHHostKey || serverBinding.Kind != transport.ChannelBindingSSHHostKey {
		t.Fatalf("binding kinds = %q/%q", clientBinding.Kind, serverBinding.Kind)
	}
	if clientBinding != serverBinding {
		t.Fatalf("SSH host-key bindings differ: %x/%x", clientBinding.Hash, serverBinding.Hash)
	}
}

func TestHostKeyPinningFailsClosed(t *testing.T) {
	serverHost, err := newTestSSHServer()
	if err != nil {
		t.Fatal(err)
	}
	defer serverHost.Close()
	clientConn, hostKey, err := dialTestSSHClient(serverHost.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer clientConn.Close()
	channel, requests, err := clientConn.OpenChannel("session", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer channel.Close()
	go gossh.DiscardRequests(requests)
	if _, err := sshtransport.NewClientSession(channel, hostKey, []string{"SHA256:not-the-host-key"}, streammux.IDSpaceLow); err == nil {
		t.Fatal("mismatched host key pin was accepted")
	}
	if err := sshtransport.VerifyHostKeyFingerprints(hostKey, nil); err == nil {
		t.Fatal("empty pin set was accepted")
	}
	if err := sshtransport.VerifyHostKeyFingerprints(nil, []string{"SHA256:any"}); err == nil {
		t.Fatal("nil host key was accepted")
	}
}

func TestRawTransportCloseWriteMapsSSHChannel(t *testing.T) {
	serverHost, err := newTestSSHServer()
	if err != nil {
		t.Fatal(err)
	}
	defer serverHost.Close()
	source := &testChannelSource{server: serverHost}
	listener, err := sshtransport.NewListener(source, serverHost.hostPublicKey, streammux.IDSpaceHigh)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	clientConn, _, err := dialTestSSHClient(serverHost.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer clientConn.Close()
	clientChannel, requests, err := clientConn.OpenChannel("session", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer clientChannel.Close()
	go gossh.DiscardRequests(requests)
	serverChannel, err := source.AcceptChannel(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer serverChannel.Close()

	clientRaw, err := sshtransport.NewTransport(clientChannel)
	if err != nil {
		t.Fatal(err)
	}
	defer clientRaw.Close()
	serverRaw, err := sshtransport.NewTransport(serverChannel)
	if err != nil {
		t.Fatal(err)
	}
	defer serverRaw.Close()
	if err := clientRaw.Send([]byte("last")); err != nil {
		t.Fatal(err)
	}
	closer, ok := clientRaw.(interface{ CloseWrite() error })
	if !ok {
		t.Fatal("SSH transport does not expose CloseWrite")
	}
	if err := closer.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	frame, err := serverRaw.Recv()
	if err != nil || !bytes.Equal(frame, []byte("last")) {
		t.Fatalf("Recv after CloseWrite = %q, %v", frame, err)
	}
	if _, err := serverRaw.Recv(); !errors.Is(err, io.EOF) {
		t.Fatalf("Recv after peer CloseWrite = %v, want EOF", err)
	}
}

type testSSHServer struct {
	listener      net.Listener
	hostSigner    gossh.Signer
	hostPublicKey gossh.PublicKey
	config        *gossh.ServerConfig
	channels      chan gossh.Channel
	done          chan struct{}
	closeOnce     sync.Once
	wg            sync.WaitGroup
}

func newTestSSHServer() (*testSSHServer, error) {
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	signer, err := gossh.NewSignerFromKey(privateKey)
	if err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	config := &gossh.ServerConfig{NoClientAuth: true}
	config.AddHostKey(signer)
	server := &testSSHServer{
		listener: listener, hostSigner: signer, hostPublicKey: signer.PublicKey(), config: config,
		channels: make(chan gossh.Channel, 8), done: make(chan struct{}),
	}
	server.wg.Add(1)
	go server.serve()
	return server, nil
}

func (server *testSSHServer) Addr() string { return server.listener.Addr().String() }

func (server *testSSHServer) serve() {
	defer server.wg.Done()
	for {
		conn, err := server.listener.Accept()
		if err != nil {
			return
		}
		server.wg.Add(1)
		go func() {
			defer server.wg.Done()
			server.handleConnection(conn)
		}()
	}
}

func (server *testSSHServer) handleConnection(conn net.Conn) {
	defer conn.Close()
	serverConn, channels, requests, err := gossh.NewServerConn(conn, server.config)
	if err != nil {
		return
	}
	defer serverConn.Close()
	go gossh.DiscardRequests(requests)
	for newChannel := range channels {
		if newChannel.ChannelType() != "session" {
			_ = newChannel.Reject(gossh.UnknownChannelType, "unsupported channel")
			continue
		}
		channel, channelRequests, err := newChannel.Accept()
		if err != nil {
			continue
		}
		go gossh.DiscardRequests(channelRequests)
		select {
		case server.channels <- channel:
		case <-server.done:
			_ = channel.Close()
			return
		}
	}
}

func (server *testSSHServer) Close() error {
	if server == nil {
		return nil
	}
	server.closeOnce.Do(func() {
		close(server.done)
		_ = server.listener.Close()
		server.wg.Wait()
		for {
			select {
			case channel := <-server.channels:
				_ = channel.Close()
			default:
				return
			}
		}
	})
	return nil
}

type testChannelSource struct {
	server *testSSHServer
}

func (source *testChannelSource) AcceptChannel(ctx context.Context) (gossh.Channel, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case channel := <-source.server.channels:
		return channel, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-source.server.done:
		return nil, io.EOF
	}
}

func (source *testChannelSource) Addr() string { return source.server.Addr() }
func (source *testChannelSource) Close() error { return source.server.Close() }

func dialTestSSHClient(address string) (*gossh.Client, gossh.PublicKey, error) {
	var hostKey gossh.PublicKey
	config := &gossh.ClientConfig{
		User: "test",
		HostKeyCallback: func(_ string, _ net.Addr, key gossh.PublicKey) error {
			hostKey = key
			return nil
		},
		Timeout: 5 * time.Second,
	}
	client, err := gossh.Dial("tcp", address, config)
	if err != nil {
		return nil, nil, err
	}
	return client, hostKey, nil
}
