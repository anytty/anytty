package proxy

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/anytty/anytty/proto/access/wire"
)

type halfCloseTestStream struct {
	done   chan struct{}
	frames chan halfCloseTestFrame
}

type halfCloseTestFrame struct {
	typ     uint8
	payload []byte
}

func newHalfCloseTestStream() *halfCloseTestStream {
	return &halfCloseTestStream{
		done:   make(chan struct{}),
		frames: make(chan halfCloseTestFrame, 16),
	}
}

func (stream *halfCloseTestStream) Send(typ uint8, payload []byte) error {
	select {
	case stream.frames <- halfCloseTestFrame{typ: typ, payload: append([]byte(nil), payload...)}:
	default:
	}
	return nil
}

func (stream *halfCloseTestStream) OutboundBuffered() uint64 { return 0 }

func (stream *halfCloseTestStream) Done() <-chan struct{} { return stream.done }

func testProxyLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestProxyTCPCloseWriteDeliversTargetResponse(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	firstReadCh := make(chan struct{}, 1)
	requestCh := make(chan []byte, 1)
	go func() {
		connection, err := listener.Accept()
		if err != nil {
			return
		}
		defer connection.Close()
		var request []byte
		buffer := make([]byte, 64)
		for {
			count, readErr := connection.Read(buffer)
			if count > 0 {
				request = append(request, buffer[:count]...)
				select {
				case firstReadCh <- struct{}{}:
				default:
				}
			}
			if readErr != nil {
				requestCh <- request
				break
			}
		}
		// TCP guarantees a write after the peer FIN still reaches the peer.
		_, _ = connection.Write([]byte("response-after-fin"))
	}()

	stream := newHalfCloseTestStream()
	service := New(testProxyLogger())
	_, handle, err := service.Open(context.Background(), OpenRequest{
		Host:    "127.0.0.1",
		Port:    uint16(listener.Addr().(*net.TCPAddr).Port),
		Channel: 3,
	}, stream)
	if err != nil {
		t.Fatal(err)
	}
	defer handle.Close()

	if _, err := handle.HandleFrame(context.Background(), wire.TypeBrowserData, []byte("request-before-fin")); err != nil {
		t.Fatalf("send request: %v", err)
	}
	select {
	case <-firstReadCh:
	case <-time.After(2 * time.Second):
		t.Fatal("target did not receive the request bytes")
	}

	halfCloser, ok := handle.(HalfCloser)
	if !ok {
		t.Fatal("proxy handle does not implement HalfCloser")
	}
	if err := halfCloser.CloseWrite(); err != nil {
		t.Fatalf("CloseWrite: %v", err)
	}
	if err := halfCloser.CloseWrite(); err != nil {
		t.Fatalf("second CloseWrite: %v", err)
	}

	select {
	case frame := <-stream.frames:
		if frame.typ != wire.TypeBrowserData || string(frame.payload) != "response-after-fin" {
			t.Fatalf("target response frame type=%d payload=%q", frame.typ, frame.payload)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("target response did not arrive after CloseWrite")
	}
	select {
	case <-handle.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("proxy did not close after the target finished")
	}
	select {
	case request := <-requestCh:
		if string(request) != "request-before-fin" {
			t.Fatalf("target request = %q", request)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("target request result was not reported")
	}
}

func TestProxyResetAbortsTargetWithoutNormalFrames(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	targetClosed := make(chan struct{})
	go func() {
		connection, err := listener.Accept()
		if err != nil {
			return
		}
		defer connection.Close()
		// The reset closes the target connection while it is still reading.
		buffer := make([]byte, 16)
		_, _ = connection.Read(buffer)
		close(targetClosed)
	}()

	stream := newHalfCloseTestStream()
	service := New(testProxyLogger())
	_, handle, err := service.Open(context.Background(), OpenRequest{
		Host:    "127.0.0.1",
		Port:    uint16(listener.Addr().(*net.TCPAddr).Port),
		Channel: 4,
	}, stream)
	if err != nil {
		t.Fatal(err)
	}
	resetter, ok := handle.(Resetter)
	if !ok {
		t.Fatal("proxy handle does not implement Resetter")
	}
	cause := errors.New("session resource stream reset")
	if err := resetter.Reset(cause); err != nil {
		t.Fatalf("Reset: %v", err)
	}
	select {
	case <-handle.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("proxy did not close after Reset")
	}
	select {
	case <-targetClosed:
	case <-time.After(2 * time.Second):
		t.Fatal("target connection was not aborted by Reset")
	}
	select {
	case frame := <-stream.frames:
		t.Fatalf("Reset produced a normal frame type=%d payload=%q", frame.typ, frame.payload)
	default:
	}
}

func TestProxyCloseWriteNonTCPFallsBackToFullClose(t *testing.T) {
	server, client := net.Pipe()
	defer client.Close()
	handle := &proxyHandle{
		service: New(testProxyLogger()),
		ctx:     context.Background(),
		cancel:  func() {},
		channel: 5,
		conn:    server,
		done:    make(chan struct{}),
	}
	if err := handle.CloseWrite(); err != nil {
		t.Fatalf("CloseWrite on non-TCP conn: %v", err)
	}
	select {
	case <-handle.done:
	case <-time.After(time.Second):
		t.Fatal("non-TCP CloseWrite did not fall back to a full close")
	}
}
