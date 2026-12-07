package protocol

import (
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/anytty/anytty/proto/access/apipb"
	"github.com/anytty/anytty/proto/access/remoteauthpb"
	"github.com/anytty/anytty/proto/access/wire"
	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/memory"
	"google.golang.org/protobuf/proto"
)

const sessionClientTestTimeout = 5 * time.Second

func newSessionProtocolClient(t *testing.T) (*Client, transport.Session, transport.MessageStream) {
	t.Helper()
	clientSession, serverSession, err := memory.NewSessionPair()
	if err != nil {
		t.Fatalf("NewSessionPair: %v", err)
	}
	t.Cleanup(func() {
		_ = clientSession.Close()
		_ = serverSession.Close()
	})
	ctx, cancel := context.WithTimeout(context.Background(), sessionClientTestTimeout)
	defer cancel()
	control, err := clientSession.OpenStream(ctx, ControlStreamSpec())
	if err != nil {
		t.Fatalf("open control stream: %v", err)
	}
	serverControl, err := serverSession.AcceptStream(ctx)
	if err != nil {
		t.Fatalf("accept control stream: %v", err)
	}
	client, err := NewSessionClient(clientSession, control)
	if err != nil {
		t.Fatalf("NewSessionClient: %v", err)
	}
	return client, serverSession, serverControl
}

func sendSessionControlFrame(t *testing.T, ctx context.Context, stream transport.MessageStream, channel uint16, typ uint8, payload []byte) {
	t.Helper()
	frame, err := wire.EncodeFrame(channel, typ, payload)
	if err != nil {
		t.Fatalf("encode session frame: %v", err)
	}
	if err := stream.Send(ctx, frame); err != nil {
		t.Fatalf("send session frame type %d: %v", typ, err)
	}
}

func TestSessionClientHello(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), sessionClientTestTimeout)
	defer cancel()
	client, _, serverControl := newSessionProtocolClient(t)
	defer client.Close()

	helloDone := make(chan error, 1)
	go func() {
		channel, typ, payload, err := func() (uint16, uint8, []byte, error) {
			frame, err := serverControl.Recv(ctx)
			if err != nil {
				return 0, 0, nil, err
			}
			channel, typ, payload, err := wire.DecodeFrame(frame)
			return channel, typ, payload, err
		}()
		if err != nil {
			helloDone <- err
			return
		}
		if channel != 0 || typ != wire.TypeHello {
			helloDone <- errors.New("unexpected hello frame")
			return
		}
		if _, err := DecodeHelloPayload(payload); err != nil {
			helloDone <- err
			return
		}
		response, err := EncodeHelloPayload(Hello{Version: wire.Version, Server: "session-test"})
		if err == nil {
			frame, encodeErr := wire.EncodeFrame(0, wire.TypeHello, response)
			if encodeErr != nil {
				err = encodeErr
			} else {
				err = serverControl.Send(ctx, frame)
			}
		}
		helloDone <- err
	}()
	if err := client.Hello(ctx, Hello{Version: wire.Version, Client: "session-client"}); err != nil {
		t.Fatal(err)
	}
	if err := <-helloDone; err != nil {
		t.Fatal(err)
	}
}

func TestSessionClientApplicationRequestResponseAndEvent(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), sessionClientTestTimeout)
	defer cancel()
	client, _, serverControl := newSessionProtocolClient(t)
	defer client.Close()

	go func() {
		_, typ, payload, err := func() (uint16, uint8, []byte, error) {
			frame, err := serverControl.Recv(ctx)
			if err != nil {
				return 0, 0, nil, err
			}
			channel, typ, payload, err := wire.DecodeFrame(frame)
			return channel, typ, payload, err
		}()
		if err != nil || typ != wire.TypeHello {
			return
		}
		if _, err := DecodeHelloPayload(payload); err != nil {
			return
		}
		response, _ := EncodeHelloPayload(Hello{Version: wire.Version, Server: "session-test"})
		sendSessionControlFrame(t, ctx, serverControl, 0, wire.TypeHello, response)
	}()
	if err := client.Hello(ctx, Hello{Version: wire.Version, Client: "session-client"}); err != nil {
		t.Fatal(err)
	}

	events, err := client.ApplicationEvents(ctx)
	if err != nil {
		t.Fatal(err)
	}
	serverDone := make(chan error, 1)
	go func() {
		channel, typ, payload, err := func() (uint16, uint8, []byte, error) {
			frame, err := serverControl.Recv(ctx)
			if err != nil {
				return 0, 0, nil, err
			}
			channel, typ, payload, err := wire.DecodeFrame(frame)
			return channel, typ, payload, err
		}()
		if err != nil || channel != 0 || typ != wire.TypeRequest {
			serverDone <- errors.New("unexpected request frame")
			return
		}
		request, err := DecodeRequestPayload(payload)
		if err != nil {
			serverDone <- err
			return
		}
		var command apipb.CommandEnvelope
		if err := proto.Unmarshal(request.Params, &command); err != nil {
			serverDone <- err
			return
		}
		result, err := proto.Marshal(&apipb.ResultEnvelope{
			RequestId: command.GetContext().GetRequestId(), OriginSession: command.GetContext().GetSession(),
			Result: &apipb.ResultEnvelope_TerminalList{TerminalList: &apipb.TerminalListResult{
				Terminals: []*apipb.TerminalInfo{{Ref: &apipb.TerminalRef{EndpointId: "local", TerminalId: "term-session"}}},
			}},
		})
		if err != nil {
			serverDone <- err
			return
		}
		response, err := EncodeResponsePayload(Response{ID: request.ID, Result: result})
		if err == nil {
			frame, frameErr := wire.EncodeFrame(0, wire.TypeResponse, response)
			if frameErr != nil {
				err = frameErr
			} else {
				err = serverControl.Send(ctx, frame)
			}
		}
		if err != nil {
			serverDone <- err
			return
		}
		event := &apipb.EventEnvelope{Event: &apipb.EventEnvelope_TerminalLifecycle{TerminalLifecycle: &apipb.TerminalLifecycleEvent{
			Terminal: &apipb.TerminalInfo{Ref: &apipb.TerminalRef{EndpointId: "local", TerminalId: "term-session"}},
		}}}
		eventPayload, err := proto.Marshal(event)
		if err == nil {
			frame, frameErr := wire.EncodeFrame(0, wire.TypeEvent, eventPayload)
			if frameErr != nil {
				err = frameErr
			} else {
				err = serverControl.Send(ctx, frame)
			}
		}
		serverDone <- err
	}()

	result, err := client.ExecuteApplication(ctx, &apipb.CommandEnvelope{
		Context: &apipb.RequestContext{RequestId: "session-list", ApiVersion: &apipb.ApiVersion{Major: 1}, Session: testSessionStamp()},
		Command: &apipb.CommandEnvelope_TerminalList{TerminalList: &apipb.TerminalListCommand{}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := result.GetTerminalList().GetTerminals()[0].GetRef().GetTerminalId(); got != "term-session" {
		t.Fatalf("terminal id = %q", got)
	}
	select {
	case event := <-events:
		if event.GetTerminalLifecycle().GetTerminal().GetRef().GetTerminalId() != "term-session" {
			t.Fatalf("event = %#v", event)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err := <-serverDone; err != nil {
		t.Fatal(err)
	}
}

func TestSessionClientResourceOpenTokenAndFrames(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), sessionClientTestTimeout)
	defer cancel()
	client, serverSession, serverControl := newSessionProtocolClient(t)
	defer client.Close()

	go func() {
		_, typ, payload, err := func() (uint16, uint8, []byte, error) {
			frame, err := serverControl.Recv(ctx)
			if err != nil {
				return 0, 0, nil, err
			}
			channel, typ, payload, err := wire.DecodeFrame(frame)
			return channel, typ, payload, err
		}()
		if err != nil || typ != wire.TypeHello {
			return
		}
		if _, err := DecodeHelloPayload(payload); err != nil {
			return
		}
		response, _ := EncodeHelloPayload(Hello{Version: wire.Version, Server: "session-test"})
		sendSessionControlFrame(t, ctx, serverControl, 0, wire.TypeHello, response)
	}()
	if err := client.Hello(ctx, Hello{Version: wire.Version, Client: "session-client"}); err != nil {
		t.Fatal(err)
	}

	token := []byte{0, 7, 't', 'o', 'k', 'e', 'n'}
	requestDone := make(chan error, 1)
	go func() {
		_, typ, payload, err := func() (uint16, uint8, []byte, error) {
			frame, err := serverControl.Recv(ctx)
			if err != nil {
				return 0, 0, nil, err
			}
			channel, typ, payload, err := wire.DecodeFrame(frame)
			return channel, typ, payload, err
		}()
		if err != nil || typ != wire.TypeRequest {
			requestDone <- errors.New("unexpected request frame")
			return
		}
		request, err := DecodeRequestPayload(payload)
		if err != nil {
			requestDone <- err
			return
		}
		var command apipb.CommandEnvelope
		if err := proto.Unmarshal(request.Params, &command); err != nil {
			requestDone <- err
			return
		}
		result, err := proto.Marshal(&apipb.ResultEnvelope{
			RequestId: command.GetContext().GetRequestId(), OriginSession: command.GetContext().GetSession(),
			Result: &apipb.ResultEnvelope_TerminalAttach{TerminalAttach: &apipb.TerminalAttachResult{
				Attachment: &apipb.AttachmentHandle{Resource: &apipb.ResourceHandle{
					Kind: apipb.ResourceKind_RESOURCE_KIND_TERMINAL_ATTACHMENT, OpaqueToken: token,
					Session: command.GetContext().GetSession(), Generation: 1,
				}},
			}},
		})
		if err != nil {
			requestDone <- err
			return
		}
		response, err := EncodeResponsePayload(Response{ID: request.ID, Result: result})
		if err == nil {
			frame, frameErr := wire.EncodeFrame(0, wire.TypeResponse, response)
			if frameErr != nil {
				err = frameErr
			} else {
				err = serverControl.Send(ctx, frame)
			}
		}
		requestDone <- err
	}()

	result, err := client.ExecuteApplication(ctx, &apipb.CommandEnvelope{
		Context: &apipb.RequestContext{RequestId: "attach-session", ApiVersion: &apipb.ApiVersion{Major: 1}, Session: testSessionStamp()},
		Command: &apipb.CommandEnvelope_TerminalAttach{TerminalAttach: &apipb.TerminalAttachCommand{
			Terminal: &apipb.TerminalRef{EndpointId: "local", TerminalId: "term-session"},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := <-requestDone; err != nil {
		t.Fatal(err)
	}
	resource := result.GetTerminalAttach().GetAttachment().GetResource()
	if channel, ok := client.ApplicationResourceChannel(resource); !ok || channel != 7 {
		t.Fatalf("resource channel = %d ok=%t", channel, ok)
	}

	resourceStream, err := serverSession.AcceptStream(ctx)
	if err != nil {
		t.Fatal(err)
	}
	spec := resourceStream.Spec()
	if spec.ResourceKind != sessionResourceKindTerminalAttachment || string(spec.OpaqueToken) != string(token) {
		t.Fatalf("resource stream spec = %#v", spec)
	}

	sendSessionControlFrame(t, ctx, resourceStream, 7, wire.TypeStreamReady, nil)
	frames, stop := client.Stream(7)
	defer stop()
	select {
	case frame := <-frames:
		if frame.Type != wire.TypeStreamReady {
			t.Fatalf("resource frame type = %d", frame.Type)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	if err := client.SendAttachmentReady(7); err != nil {
		t.Fatal(err)
	}
	channel, typ, _ := func() (uint16, uint8, []byte) {
		frame, recvErr := resourceStream.Recv(ctx)
		if recvErr != nil {
			t.Fatalf("recv attachment ready: %v", recvErr)
		}
		channel, typ, payload, decodeErr := wire.DecodeFrame(frame)
		if decodeErr != nil {
			t.Fatalf("decode attachment ready: %v", decodeErr)
		}
		return channel, typ, payload
	}()
	if channel != 7 || typ != wire.TypeBootstrapDone {
		t.Fatalf("attachment ready frame channel=%d type=%d", channel, typ)
	}
	if err := client.SendAttachmentStreamClose(7); err != nil {
		t.Fatal(err)
	}
	channel, typ, _ = func() (uint16, uint8, []byte) {
		frame, recvErr := resourceStream.Recv(ctx)
		if recvErr != nil {
			t.Fatalf("recv attachment close: %v", recvErr)
		}
		channel, typ, payload, decodeErr := wire.DecodeFrame(frame)
		if decodeErr != nil {
			t.Fatalf("decode attachment close: %v", decodeErr)
		}
		return channel, typ, payload
	}()
	if channel != 7 || typ != wire.TypeClosed {
		t.Fatalf("attachment close frame channel=%d type=%d", channel, typ)
	}
}

func TestSessionClientResourceChannelMismatchIsResourceScoped(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), sessionClientTestTimeout)
	defer cancel()
	client, serverSession, _ := newSessionProtocolClient(t)
	defer client.Close()

	resource := &apipb.ResourceHandle{
		Kind: apipb.ResourceKind_RESOURCE_KIND_BROWSER_PROXY, OpaqueToken: []byte{0, 9, 'b'},
	}
	client.bindApplicationAttachment(9, resource)
	resourceStream, err := serverSession.AcceptStream(ctx)
	if err != nil {
		t.Fatal(err)
	}
	sendSessionControlFrame(t, ctx, resourceStream, 10, wire.TypeBrowserData, []byte("wrong"))
	frames, stop := client.Stream(9)
	defer stop()
	select {
	case frame, ok := <-frames:
		if !ok {
			t.Fatal("resource channel closed without a typed error")
		}
		if frame.Type != wire.TypeError {
			t.Fatalf("resource mismatch frame type = %d", frame.Type)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if client.doneClosed() {
		t.Fatal("resource channel mismatch terminated the whole session")
	}
}

func TestSessionClientControlCloseWithReason(t *testing.T) {
	cases := []struct {
		name string
		typ  uint8
		wire remoteauthpb.SessionCloseReason
	}{
		{name: "wire session close", typ: wire.TypeSessionClose, wire: remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_AUTH_REVOKED},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), sessionClientTestTimeout)
			defer cancel()
			client, _, serverControl := newSessionProtocolClient(t)
			go func() {
				channel, typ, payload, err := func() (uint16, uint8, []byte, error) {
					frame, err := serverControl.Recv(ctx)
					if err != nil {
						return 0, 0, nil, err
					}
					channel, typ, payload, err := wire.DecodeFrame(frame)
					return channel, typ, payload, err
				}()
				if err != nil || channel != 0 || typ != wire.TypeHello {
					return
				}
				if _, err := DecodeHelloPayload(payload); err != nil {
					return
				}
				response, _ := EncodeHelloPayload(Hello{Version: wire.Version, Server: "session-test"})
				sendSessionControlFrame(t, ctx, serverControl, 0, wire.TypeHello, response)
			}()
			if err := client.Hello(ctx, Hello{Version: wire.Version, Client: "session-client"}); err != nil {
				t.Fatal(err)
			}
			payload, err := EncodeSessionClosePayloadWithReason(testCase.wire)
			if err != nil {
				t.Fatal(err)
			}
			sendSessionControlFrame(t, ctx, serverControl, 0, testCase.typ, payload)
			select {
			case <-client.Done():
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			var closedErr *SessionClosedError
			if !errors.As(client.Err(), &closedErr) || closedErr.Reason != testCase.wire {
				t.Fatalf("client Err = %v, want session close reason %s", client.Err(), testCase.wire)
			}
			if err := client.Close(); err != nil {
				t.Fatalf("Close after remote close: %v", err)
			}
		})
	}
}

func TestSessionClientMapsSessionCloseReason(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), sessionClientTestTimeout)
	defer cancel()
	client, serverSession, _ := newSessionProtocolClient(t)
	defer client.Close()
	if err := serverSession.CloseWithReason(transport.CloseReasonAuthRevoked); err != nil {
		t.Fatal(err)
	}
	select {
	case <-client.Done():
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	var closedErr *SessionClosedError
	if !errors.As(client.Err(), &closedErr) || closedErr.Reason != remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_AUTH_REVOKED {
		t.Fatalf("client Err = %v, want auth revoked", client.Err())
	}
}

func TestSessionClientNormalSessionEndIsNotCleanEOF(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), sessionClientTestTimeout)
	defer cancel()
	client, serverSession, _ := newSessionProtocolClient(t)
	defer client.Close()
	if err := serverSession.CloseWithReason(transport.CloseReasonNormal); err != nil {
		t.Fatal(err)
	}
	select {
	case <-client.Done():
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err := client.Err(); err == nil || errors.Is(err, io.EOF) {
		t.Fatalf("normal session end Err = %v, want a connection-loss error rather than clean EOF", err)
	}
}

func TestSessionClientCloseIsIdempotentAndReleasesSession(t *testing.T) {
	client, serverSession, _ := newSessionProtocolClient(t)
	if _, ok := any(client).(*Client); !ok {
		t.Fatal("client type changed")
	}
	if client.session == nil || client.control == nil {
		t.Fatal("Session client did not retain its Session and control stream")
	}
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := client.Close(); err != nil {
				t.Errorf("Close: %v", err)
			}
		}()
	}
	wg.Wait()
	select {
	case <-client.Done():
	case <-time.After(sessionClientTestTimeout):
		t.Fatal("client Done did not close")
	}
	select {
	case <-serverSession.Done():
	case <-time.After(sessionClientTestTimeout):
		t.Fatal("server session did not observe close")
	}
	if _, err := client.sessionResourceStream(1); err == nil {
		t.Fatal("resource stream opened after Close")
	}
}

func TestSessionClientResourceKindMapping(t *testing.T) {
	cases := map[apipb.ResourceKind]string{
		apipb.ResourceKind_RESOURCE_KIND_TERMINAL_ATTACHMENT: sessionResourceKindTerminalAttachment,
		apipb.ResourceKind_RESOURCE_KIND_FILE_TRANSFER:       sessionResourceKindFileTransfer,
		apipb.ResourceKind_RESOURCE_KIND_BROWSER_PROXY:       sessionResourceKindBrowserProxy,
		apipb.ResourceKind_RESOURCE_KIND_DESKTOP_SESSION:     sessionResourceKindDesktopSession,
	}
	for kind, want := range cases {
		got, ok := sessionStreamResourceKind(kind)
		if !ok || got != want {
			t.Errorf("sessionStreamResourceKind(%s) = %q, %t", kind, got, ok)
		}
	}
	if _, ok := sessionStreamResourceKind(apipb.ResourceKind_RESOURCE_KIND_UNSPECIFIED); ok {
		t.Fatal("unspecified resource kind was accepted")
	}
}

func TestSessionClientResourceSendFunctionsUseBoundStream(t *testing.T) {
	cases := []struct {
		name string
		kind apipb.ResourceKind
		send func(*Client, uint16) error
		typ  uint8
	}{
		{
			name: "file", kind: apipb.ResourceKind_RESOURCE_KIND_FILE_TRANSFER,
			send: func(client *Client, channel uint16) error {
				return client.SendFileFrame(channel, wire.TypeFileData, []byte("file"))
			},
			typ: wire.TypeFileData,
		},
		{
			name: "desktop", kind: apipb.ResourceKind_RESOURCE_KIND_DESKTOP_SESSION,
			send: func(client *Client, channel uint16) error {
				return client.SendDesktopFrame(channel, wire.TypeDesktopInput, []byte("desktop"))
			},
			typ: wire.TypeDesktopInput,
		},
		{
			name: "browser", kind: apipb.ResourceKind_RESOURCE_KIND_BROWSER_PROXY,
			send: func(client *Client, channel uint16) error {
				return client.SendBrowserFrame(channel, wire.TypeBrowserData, []byte("browser"))
			},
			typ: wire.TypeBrowserData,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), sessionClientTestTimeout)
			defer cancel()
			client, serverSession, _ := newSessionProtocolClient(t)
			defer client.Close()
			const channel = uint16(11)
			token := []byte{0, byte(channel), 's', 'e', 'n', 'd'}
			client.bindApplicationAttachment(channel, &apipb.ResourceHandle{Kind: testCase.kind, OpaqueToken: token})
			resourceStream, err := serverSession.AcceptStream(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if spec := resourceStream.Spec(); string(spec.OpaqueToken) != string(token) {
				t.Fatalf("resource token = %x, want %x", spec.OpaqueToken, token)
			}
			if err := testCase.send(client, channel); err != nil {
				t.Fatal(err)
			}
			frame, err := resourceStream.Recv(ctx)
			if err != nil {
				t.Fatal(err)
			}
			frameChannel, typ, payload, err := wire.DecodeFrame(frame)
			if err != nil {
				t.Fatal(err)
			}
			if frameChannel != channel || typ != testCase.typ || len(payload) == 0 {
				t.Fatalf("resource frame channel=%d type=%d payload=%q", frameChannel, typ, payload)
			}
		})
	}
}
