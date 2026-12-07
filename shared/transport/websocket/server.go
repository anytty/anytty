package websocket

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/streammux"
	"golang.org/x/net/websocket"
)

// SessionHandler consumes one authenticated server-side Session. It must return
// when the Session ends; ServeHTTP then closes the connection.
type SessionHandler interface {
	ServeSession(context.Context, transport.Session)
}

// SessionHandlerFunc adapts a function to SessionHandler.
type SessionHandlerFunc func(context.Context, transport.Session)

// ServeSession implements SessionHandler.
func (handler SessionHandlerFunc) ServeSession(ctx context.Context, session transport.Session) {
	handler(ctx, session)
}

// ServerOptions configures the authenticated WebSocket upgrade handler.
type ServerOptions struct {
	// Authorize must reject every request that has not already been
	// authenticated by the enclosing HTTP/localtunnel boundary (origin, host,
	// token, cookie or mTLS). It is required: this package never exposes an
	// unauthenticated public WebSocket listener.
	Authorize func(*http.Request) error

	// Binding derives the neutral channel binding. When nil, only TLS requests
	// are accepted and the binding comes from the TLS exporter. A non-nil
	// resolver is required for plain ws:// test/tunnel boundaries.
	Binding func(*http.Request) (transport.ChannelBinding, error)

	// Handler receives the upgraded Session. It is required.
	Handler SessionHandler

	// IDSpace must be opposite the client's space. A server normally uses
	// IDSpaceHigh.
	IDSpace streammux.IDSpace

	// Protocol optionally requires one WebSocket subprotocol.
	Protocol string
}

// Server is an http.Handler that upgrades authenticated requests to
// transport.Session. Mount it behind an existing authenticated HTTP handler;
// it does not open a listener by itself.
type Server struct {
	options ServerOptions
	ws      websocket.Server
}

var _ http.Handler = (*Server)(nil)

// NewServer validates options and builds the upgrade handler.
func NewServer(options ServerOptions) (*Server, error) {
	if options.Authorize == nil {
		return nil, errors.New("transport/websocket: authorize callback is required")
	}
	if options.Handler == nil {
		return nil, errors.New("transport/websocket: session handler is required")
	}
	if options.IDSpace != streammux.IDSpaceLow && options.IDSpace != streammux.IDSpaceHigh {
		return nil, fmt.Errorf("transport/websocket: invalid id space %d", options.IDSpace)
	}
	server := &Server{options: options}
	server.ws = websocket.Server{
		Config: websocket.Config{},
		Handshake: func(config *websocket.Config, request *http.Request) error {
			if err := options.Authorize(request); err != nil {
				return err
			}
			if request.TLS == nil && options.Binding == nil {
				return errors.New("transport/websocket: plain WebSocket upgrade requires an explicit binding resolver")
			}
			// hybi ReadHandshake appends the client's requested protocols to
			// config.Protocol. Select exactly one here (or none) so the server
			// never echoes an unnegotiated list.
			if options.Protocol != "" {
				if !requestHasProtocol(request, options.Protocol) {
					return fmt.Errorf("transport/websocket: required subprotocol %q is missing", options.Protocol)
				}
				config.Protocol = []string{options.Protocol}
			} else {
				config.Protocol = nil
			}
			return nil
		},
		Handler: server.handle,
	}
	return server, nil
}

func requestHasProtocol(request *http.Request, protocol string) bool {
	for _, value := range request.Header.Values("Sec-WebSocket-Protocol") {
		for _, candidate := range strings.Split(value, ",") {
			if strings.TrimSpace(candidate) == protocol {
				return true
			}
		}
	}
	return false
}

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, request *http.Request) {
	if s == nil {
		http.Error(w, "websocket server unavailable", http.StatusServiceUnavailable)
		return
	}
	if _, ok := w.(http.Hijacker); !ok {
		http.Error(w, "websocket upgrade requires HTTP/1.1", http.StatusUpgradeRequired)
		return
	}
	s.ws.ServeHTTP(w, request)
}

func (s *Server) handle(conn *websocket.Conn) {
	request := conn.Request()
	binding, err := s.resolveBinding(request)
	if err != nil {
		_ = conn.Close()
		return
	}
	kind := transportKind
	if request.TLS != nil {
		kind = transportKindTLS
	}
	session, err := newSession(conn, binding, kind, s.options.IDSpace)
	if err != nil {
		_ = conn.Close()
		return
	}
	defer session.Close()
	s.options.Handler.ServeSession(context.Background(), session)
}

func (s *Server) resolveBinding(request *http.Request) (transport.ChannelBinding, error) {
	if s.options.Binding != nil {
		return s.options.Binding(request)
	}
	if request == nil || request.TLS == nil {
		return transport.ChannelBinding{}, errors.New("transport/websocket: no TLS state and no explicit binding resolver")
	}
	return transport.TLSExporterBinding(*request.TLS)
}

// TLSStateBinding is a small helper for custom server integrations that already
// have a *tls.ConnectionState outside an *http.Request.
func TLSStateBinding(state *tls.ConnectionState) (transport.ChannelBinding, error) {
	if state == nil {
		return transport.ChannelBinding{}, errors.New("transport/websocket: nil TLS state")
	}
	return transport.TLSExporterBinding(*state)
}
