package protocol

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/anytty/anytty/proto/access/apipb"
	"github.com/anytty/anytty/proto/access/remoteauthpb"
	"github.com/anytty/anytty/proto/access/wire"
	"github.com/anytty/anytty/shared/transport"
)

const (
	// ControlStreamResourceKind is the stable StreamSpec.ResourceKind for the
	// single control stream of a Session. It mirrors streammux.ControlResourceKind;
	// streammux recognizes it without internal/protocol importing the mux.
	ControlStreamResourceKind = "control"
	// ControlStreamPriority mirrors streammux.PriorityControl so the control
	// stream keeps its reserved inbound capacity.
	ControlStreamPriority = 1000

	// The resource kind strings are stable StreamSpec values shared with
	// access/server. They are not new protocol fields and do not change the wire
	// format.
	sessionResourceKindTerminalAttachment = "terminal_attachment"
	sessionResourceKindFileTransfer       = "file_transfer"
	sessionResourceKindBrowserProxy       = "browser_proxy"
	sessionResourceKindDesktopSession     = "desktop_session"

	sessionResourceOpenTimeout = 5 * time.Second
)

// ControlStreamSpec returns the StreamSpec a client must use for the first
// stream of a transport.Session. The stream carries complete wire frames with
// channel 0.
func ControlStreamSpec() transport.StreamSpec {
	return transport.StreamSpec{
		StreamID:     "control",
		ResourceKind: ControlStreamResourceKind,
		Priority:     ControlStreamPriority,
	}
}

// NewSessionClient creates a protocol client backed by a transport.Session.
// The caller owns the Session and must have opened control with
// ControlStreamSpec; NewSessionClient takes ownership of both the control
// stream and the Session lifecycle from this point on.
//
// The control MessageStream carries complete wire frames with channel 0.
// Resource channels are opened lazily on Session.OpenStream with the
// access-issued OpaqueToken and mapped ResourceKind, and each resource stream
// runs exactly one reader. The Client never reads the Session outside its
// MessageStreams.
func NewSessionClient(session transport.Session, control transport.MessageStream) (*Client, error) {
	if session == nil {
		return nil, errors.New("protocol: session is required")
	}
	if control == nil {
		_ = session.Close()
		return nil, errors.New("protocol: session control stream is required")
	}
	client := newClientState(defaultClientPendingLimits)
	client.session = session
	client.control = control
	client.sessionStreams = make(map[uint16]transport.MessageStream)
	client.sessionStreamErrors = make(map[uint16]error)
	client.finishedChannels = make(map[uint16]struct{})
	go client.sessionControlLoop()
	return client, nil
}

// sessionControlLoop is the only reader of the control MessageStream. It
// decodes complete wire frames, requires channel 0, and feeds the control
// handler.
func (client *Client) sessionControlLoop() {
	defer close(client.done)
	for {
		frame, err := client.control.Recv(context.Background())
		if err != nil {
			err = client.sessionReadError(err)
			client.setDoneErr(err)
			client.failAll(err)
			return
		}
		channel, typ, payload, err := wire.DecodeFrame(frame)
		if err != nil {
			client.failPeer(&PeerError{Code: ProtocolErrorCodeBadRequest, Message: err.Error()})
			return
		}
		if channel != 0 {
			client.failPeer(&PeerError{
				Code:    ProtocolErrorCodeBadRequest,
				Message: fmt.Sprintf("control stream carried channel %d, want 0", channel),
			})
			return
		}
		if err := client.handleControlFrame(typ, payload); err != nil {
			client.failPeer(err)
			return
		}
	}
}

// sessionReadError preserves an authorization terminal reason carried by the
// Session itself. A normal Session end stays transport.ErrSessionClosed so
// callers can distinguish a connection loss from a clean attachment EOF.
func (client *Client) sessionReadError(err error) error {
	if client == nil || client.session == nil {
		return err
	}
	reason := client.session.CloseReason()
	if reason == transport.CloseReasonUnspecified {
		return err
	}
	if protoReason, ok := sessionCloseReasonProto(reason); ok && reason.Terminal() {
		return &SessionClosedError{Reason: protoReason}
	}
	return err
}

func sessionCloseReasonProto(reason transport.CloseReason) (remoteauthpb.SessionCloseReason, bool) {
	switch reason {
	case transport.CloseReasonNormal:
		return remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_NORMAL, true
	case transport.CloseReasonAuthRevoked:
		return remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_AUTH_REVOKED, true
	case transport.CloseReasonAuthExpired:
		return remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_AUTH_EXPIRED, true
	case transport.CloseReasonEphemeralEnded:
		return remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_EPHEMERAL_ENDED, true
	case transport.CloseReasonHostDenied:
		return remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_HOST_DENIED, true
	default:
		return remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_UNSPECIFIED, false
	}
}

// prepareSessionResource opens the one resource stream for channel when the
// access-issued token is first bound. Opening eagerly is required for download
// and browser resources whose first frames are peer-initiated. A failure is
// recorded and surfaced by the resource send/ready call; it never tears down
// the control stream that carries unrelated commands.
func (client *Client) prepareSessionResource(channel uint16) {
	if client == nil || client.session == nil {
		return
	}
	_, _ = client.sessionResourceStream(channel)
}

// sessionResourceStream returns the bound resource stream, opening it at most
// once. Concurrent callers serialize on sessionOpenMu; a failed open is cached
// so a retry cannot mint a second stream for the same token.
func (client *Client) sessionResourceStream(channel uint16) (transport.MessageStream, error) {
	if client == nil || client.session == nil {
		return nil, errors.New("protocol: session resource stream is unavailable")
	}
	if channel == 0 {
		return nil, errors.New("protocol: control channel is not a resource stream")
	}
	client.sessionOpenMu.Lock()
	defer client.sessionOpenMu.Unlock()

	client.sessionStreamsMu.Lock()
	if stream := client.sessionStreams[channel]; stream != nil {
		client.sessionStreamsMu.Unlock()
		return stream, nil
	}
	if err := client.sessionStreamErrors[channel]; err != nil {
		client.sessionStreamsMu.Unlock()
		return nil, err
	}
	client.sessionStreamsMu.Unlock()

	resource, ok := client.ApplicationAttachment(channel)
	if !ok || resource == nil {
		return nil, fmt.Errorf("protocol: resource channel %d is not bound to this session", channel)
	}
	resourceKind, ok := sessionStreamResourceKind(resource.GetKind())
	if !ok {
		return nil, fmt.Errorf("protocol: resource channel %d has unsupported kind %s", channel, resource.GetKind())
	}
	token := append([]byte(nil), resource.GetOpaqueToken()...)
	if len(token) == 0 {
		return nil, fmt.Errorf("protocol: resource channel %d has no opaque token", channel)
	}

	openCtx, cancel := context.WithTimeout(context.Background(), sessionResourceOpenTimeout)
	stream, err := client.session.OpenStream(openCtx, transport.StreamSpec{
		StreamID:     fmt.Sprintf("resource-%d", channel),
		ResourceKind: resourceKind,
		OpaqueToken:  token,
	})
	cancel()
	if err != nil {
		client.sessionStreamsMu.Lock()
		client.sessionStreamErrors[channel] = err
		client.sessionStreamsMu.Unlock()
		return nil, err
	}
	client.sessionStreamsMu.Lock()
	if existing := client.sessionStreams[channel]; existing != nil {
		// Defensive: only one open can win the serialized section.
		client.sessionStreamsMu.Unlock()
		_ = stream.Close()
		return existing, nil
	}
	client.sessionStreams[channel] = stream
	client.sessionStreamsMu.Unlock()
	go client.readSessionResourceStream(channel, stream)
	return stream, nil
}

// readSessionResourceStream decodes complete wire frames from one resource
// stream, validates the channel, and feeds the existing pending/stream/event
// logic. It is the only reader for that stream.
func (client *Client) readSessionResourceStream(channel uint16, stream transport.MessageStream) {
	for {
		frame, err := stream.Recv(context.Background())
		if err != nil {
			client.finishSessionResourceStream(channel, stream, err)
			return
		}
		frameChannel, typ, payload, err := wire.DecodeFrame(frame)
		if err != nil {
			client.failSessionResourceStream(channel, stream, fmt.Errorf("decode resource stream frame: %w", err))
			return
		}
		if frameChannel != channel {
			client.failSessionResourceStream(channel, stream, fmt.Errorf("resource stream channel %d does not match bound channel %d", frameChannel, channel))
			return
		}
		if err := client.handleInboundFrame(channel, typ, payload); err != nil {
			client.failPeer(err)
			return
		}
	}
}

// finishSessionResourceStream maps an EOF/reset/terminal stream condition to
// the local client stream lifecycle without touching sibling resources or the
// control stream.
func (client *Client) finishSessionResourceStream(channel uint16, stream transport.MessageStream, err error) {
	switch {
	case errors.Is(err, io.EOF):
		// A half-close may still be followed by local sends (for example file
		// acks), so the MessageStream stays bound. The local frame channel is
		// finished after its queued frames.
		client.finishClientChannel(channel)
	case errors.Is(err, transport.ErrStreamClosed),
		errors.Is(err, transport.ErrSessionClosed),
		errors.Is(err, context.Canceled):
		client.removeSessionResourceStream(channel, stream)
		client.finishClientChannel(channel)
	case errors.Is(err, transport.ErrStreamReset):
		client.removeSessionResourceStream(channel, stream)
		client.failClientChannel(channel, ProtocolErrorCodeBadRequest, err.Error())
	default:
		client.removeSessionResourceStream(channel, stream)
		client.failClientChannel(channel, ProtocolErrorCodeBadRequest, err.Error())
	}
}

func (client *Client) failSessionResourceStream(channel uint16, stream transport.MessageStream, cause error) {
	client.removeSessionResourceStream(channel, stream)
	_ = stream.Reset(cause)
	client.failClientChannel(channel, ProtocolErrorCodeBadRequest, cause.Error())
}

func (client *Client) removeSessionResourceStream(channel uint16, stream transport.MessageStream) {
	client.sessionStreamsMu.Lock()
	if client.sessionStreams[channel] == stream {
		delete(client.sessionStreams, channel)
	}
	client.sessionStreamsMu.Unlock()
}

func (client *Client) finishClientChannel(channel uint16) {
	client.mu.Lock()
	stream := client.streams[channel]
	if stream == nil {
		stream = newClientStreamWithSharedBudget(client.streamPayloadBudget)
		client.streams[channel] = stream
	}
	client.finishedChannels[channel] = struct{}{}
	client.mu.Unlock()
	stream.finish()
}

func (client *Client) failClientChannel(channel uint16, code int, message string) {
	client.mu.Lock()
	stream := client.streams[channel]
	if stream == nil {
		stream = newClientStreamWithSharedBudget(client.streamPayloadBudget)
		client.streams[channel] = stream
	}
	client.finishedChannels[channel] = struct{}{}
	client.mu.Unlock()
	stream.fail(code, message)
}

// sendResourceFrame writes one encoded resource frame to the bound
// MessageStream for the channel.
func (client *Client) sendResourceFrame(channel uint16, frame []byte) error {
	if client == nil {
		return errors.New("protocol: client is required")
	}
	if client.session == nil {
		return transport.ErrSessionClosed
	}
	stream, err := client.sessionResourceStream(channel)
	if err != nil {
		return err
	}
	return stream.Send(context.Background(), frame)
}

func (client *Client) closeSessionResources() error {
	client.sessionOpenMu.Lock()
	client.sessionStreamsMu.Lock()
	streams := make([]transport.MessageStream, 0, len(client.sessionStreams))
	for _, stream := range client.sessionStreams {
		streams = append(streams, stream)
	}
	client.sessionStreams = make(map[uint16]transport.MessageStream)
	client.sessionStreamsMu.Unlock()
	client.sessionOpenMu.Unlock()

	var errs []error
	for _, stream := range streams {
		errs = append(errs, stream.Close())
	}
	if client.control != nil {
		errs = append(errs, client.control.Close())
	}
	if client.session != nil {
		errs = append(errs, client.session.Close())
	}
	return errors.Join(errs...)
}

func sessionStreamResourceKind(kind apipb.ResourceKind) (string, bool) {
	switch kind {
	case apipb.ResourceKind_RESOURCE_KIND_TERMINAL_ATTACHMENT:
		return sessionResourceKindTerminalAttachment, true
	case apipb.ResourceKind_RESOURCE_KIND_FILE_TRANSFER:
		return sessionResourceKindFileTransfer, true
	case apipb.ResourceKind_RESOURCE_KIND_BROWSER_PROXY:
		return sessionResourceKindBrowserProxy, true
	case apipb.ResourceKind_RESOURCE_KIND_DESKTOP_SESSION:
		return sessionResourceKindDesktopSession, true
	default:
		return "", false
	}
}
