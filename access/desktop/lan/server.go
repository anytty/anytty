package lan

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
)

type handshakeKey struct {
	id    SessionID
	nonce [16]byte
}

// Server is a UDP listener that authenticates media sessions registered by the
// authenticated AnyTTY control channel. One Server can carry many desktop
// sessions; datagrams are demultiplexed by a key-derived 64-bit tag.
type Server struct {
	cfg Config
	pc  *net.UDPConn

	mu         sync.RWMutex
	sessions   map[SessionID][]byte
	conns      map[[SessionTagSize]byte]*Conn
	active     map[SessionID]*Conn
	handshakes map[handshakeKey]*Conn

	acceptCh  chan *Conn
	closed    atomic.Bool
	closeOnce sync.Once
	closeDone chan struct{}
	readWG    sync.WaitGroup

	handshakeCount    atomic.Uint64
	droppedUnknownTag atomic.Uint64
	droppedMalformed  atomic.Uint64
}

// Listen binds a UDP socket and starts the receive loop. The caller must Close
// the server to release the socket.
func Listen(address string, cfg Config) (*Server, error) {
	cfg = cfg.normalized()
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	if address == "" {
		address = ":0"
	}
	udpAddress, err := net.ResolveUDPAddr("udp", address)
	if err != nil {
		return nil, fmt.Errorf("lan: resolve listen address %q: %w", address, err)
	}
	pc, err := net.ListenUDP("udp", udpAddress)
	if err != nil {
		return nil, fmt.Errorf("lan: listen UDP %q: %w", address, err)
	}
	if cfg.SocketBufferBytes > 0 {
		_ = pc.SetReadBuffer(cfg.SocketBufferBytes)
		_ = pc.SetWriteBuffer(cfg.SocketBufferBytes)
	}
	server := &Server{
		cfg:        cfg,
		pc:         pc,
		sessions:   make(map[SessionID][]byte),
		conns:      make(map[[SessionTagSize]byte]*Conn),
		active:     make(map[SessionID]*Conn),
		handshakes: make(map[handshakeKey]*Conn),
		acceptCh:   make(chan *Conn, cfg.AcceptQueue),
		closeDone:  make(chan struct{}),
	}
	server.readWG.Add(1)
	go server.readLoop()
	return server, nil
}

// Addr returns the bound UDP address.
func (server *Server) Addr() string {
	if server == nil || server.pc == nil {
		return ""
	}
	return server.pc.LocalAddr().String()
}

// RegisterSession authorizes a session ID with the bearer token delivered over
// the authenticated access channel. The token is copied.
func (server *Server) RegisterSession(id SessionID, token []byte) error {
	if server == nil {
		return ErrClosed
	}
	if err := validateSessionID(id); err != nil {
		return err
	}
	if err := validateToken(token); err != nil {
		return err
	}
	server.mu.Lock()
	defer server.mu.Unlock()
	if server.closed.Load() {
		return ErrClosed
	}
	if _, exists := server.sessions[id]; exists {
		return ErrSessionExists
	}
	server.sessions[id] = append([]byte(nil), token...)
	return nil
}

// UnregisterSession revokes future handshakes and closes the active media Conn
// for the session. It is the hook for access-grant revocation or desktop close.
func (server *Server) UnregisterSession(id SessionID) {
	if server == nil {
		return
	}
	server.mu.Lock()
	delete(server.sessions, id)
	conn := server.active[id]
	server.mu.Unlock()
	if conn != nil {
		_ = conn.Close()
	}
}

// Accept waits for a completed handshake. The returned Conn owns its queue but
// shares the Server socket.
func (server *Server) Accept(ctx context.Context) (*Conn, error) {
	if server == nil {
		return nil, ErrClosed
	}
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case conn := <-server.acceptCh:
		if conn == nil || server.closed.Load() {
			return nil, ErrClosed
		}
		return conn, nil
	case <-server.closeDone:
		return nil, ErrClosed
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// ServerStats is a point-in-time listener snapshot.
type ServerStats struct {
	Handshakes               uint64
	PacketsDroppedUnknownTag uint64
	PacketsDroppedMalformed  uint64
	ActiveSessions           int
}

func (server *Server) Stats() ServerStats {
	if server == nil {
		return ServerStats{}
	}
	server.mu.RLock()
	active := len(server.active)
	server.mu.RUnlock()
	return ServerStats{
		Handshakes:               server.handshakeCount.Load(),
		PacketsDroppedUnknownTag: server.droppedUnknownTag.Load(),
		PacketsDroppedMalformed:  server.droppedMalformed.Load(),
		ActiveSessions:           active,
	}
}

// Close stops the receive loop, closes every media Conn and releases the UDP
// socket.
func (server *Server) Close() error {
	if server == nil {
		return nil
	}
	server.closeOnce.Do(func() {
		server.closed.Store(true)
		_ = server.pc.Close()
		server.readWG.Wait()

		server.mu.Lock()
		conns := make([]*Conn, 0, len(server.conns))
		for _, conn := range server.conns {
			conns = append(conns, conn)
		}
		server.conns = make(map[[SessionTagSize]byte]*Conn)
		server.active = make(map[SessionID]*Conn)
		server.handshakes = make(map[handshakeKey]*Conn)
		server.sessions = make(map[SessionID][]byte)
		server.mu.Unlock()

		for _, conn := range conns {
			_ = conn.Close()
		}
		close(server.closeDone)
	})
	return nil
}

func (server *Server) readLoop() {
	defer server.readWG.Done()
	buffer := make([]byte, 65535)
	for {
		n, from, err := server.pc.ReadFrom(buffer)
		if err != nil {
			if server.closed.Load() || errors.Is(err, net.ErrClosed) {
				return
			}
			if networkErr, ok := err.(net.Error); ok && networkErr.Timeout() {
				continue
			}
			continue
		}
		packet := buffer[:n]
		typ, err := packetType(packet)
		if err != nil {
			server.droppedMalformed.Add(1)
			continue
		}
		switch typ {
		case packetHello:
			server.handleHello(packet, from)
		case packetVideo:
			server.handleVideo(packet, from)
		default:
			server.droppedMalformed.Add(1)
		}
	}
}

func (server *Server) handleVideo(packet []byte, from net.Addr) {
	if len(packet) < prefixSize+SessionTagSize {
		server.droppedMalformed.Add(1)
		return
	}
	var tag [SessionTagSize]byte
	copy(tag[:], packet[8:16])
	server.mu.RLock()
	conn := server.conns[tag]
	server.mu.RUnlock()
	if conn == nil {
		server.droppedUnknownTag.Add(1)
		return
	}
	conn.handleDataPacket(packet, from, server.cfg.Now())
}

func (server *Server) handleHello(packet []byte, from net.Addr) {
	hello, err := parseHello(packet)
	if err != nil {
		server.droppedMalformed.Add(1)
		return
	}
	if !server.cfg.AllowPublicNetwork && !IsLANAddr(from) {
		server.sendReject(from, hello.ID, hello.ClientNonce, rejectNotLAN)
		return
	}

	server.mu.RLock()
	token, registered := server.sessions[hello.ID]
	server.mu.RUnlock()
	if !registered {
		server.sendReject(from, hello.ID, hello.ClientNonce, rejectUnauthorized)
		return
	}
	if !verifyHello(hello, token) {
		server.sendReject(from, hello.ID, hello.ClientNonce, rejectUnauthorized)
		return
	}

	key := handshakeKey{id: hello.ID, nonce: hello.ClientNonce}
	server.mu.RLock()
	existing := server.handshakes[key]
	server.mu.RUnlock()
	if existing != nil {
		if existing.remote == nil || existing.remote.String() != from.String() {
			server.sendReject(from, hello.ID, hello.ClientNonce, rejectUnauthorized)
			return
		}
		_ = existing.writeRaw(existing.ackPacket, from)
		return
	}

	mtu := clampMTU(hello.MTU, server.cfg.MTU)
	var serverNonce [16]byte
	if _, err := io.ReadFull(server.cfg.Rand, serverNonce[:]); err != nil {
		return
	}
	keys := deriveSessionKeys(token, hello.ID, hello.ClientNonce, serverNonce)
	ack := appendHelloAck(nil, ackPacket{
		ID: hello.ID, ClientNonce: hello.ClientNonce, ServerNonce: serverNonce, MTU: mtu,
	}, token)

	conn := newConn(server.cfg, server.pc, from, mtu, keys, keys.S2C, keys.C2S, false, server.removeConn)
	conn.sessionID = hello.ID
	conn.ackPacket = ack
	conn.clientNonce = hello.ClientNonce
	conn.serverNonce = serverNonce

	server.mu.Lock()
	if server.closed.Load() {
		server.mu.Unlock()
		return
	}
	if existing = server.handshakes[key]; existing != nil {
		server.mu.Unlock()
		_ = existing.writeRaw(existing.ackPacket, from)
		return
	}
	if other := server.conns[keys.Tag]; other != nil {
		server.mu.Unlock()
		server.sendReject(from, hello.ID, hello.ClientNonce, rejectTagCollision)
		return
	}
	old := server.active[hello.ID]
	if old != nil {
		if server.conns[old.keys.Tag] == old {
			delete(server.conns, old.keys.Tag)
		}
		delete(server.active, hello.ID)
	}
	server.handshakes[key] = conn
	server.conns[keys.Tag] = conn
	server.active[hello.ID] = conn
	server.mu.Unlock()
	if old != nil {
		_ = old.Close()
	}

	select {
	case server.acceptCh <- conn:
	default:
		_ = conn.Close()
		server.sendReject(from, hello.ID, hello.ClientNonce, rejectBusy)
		return
	}
	server.handshakeCount.Add(1)
	if err := conn.writeRaw(ack, from); err != nil {
		// The handshake remains cached; a repeated HELLO resends the ACK.
		return
	}
}

func (server *Server) sendReject(address net.Addr, id SessionID, clientNonce [16]byte, reason uint8) {
	packet := appendReject(nil, id, clientNonce, reason)
	_, _ = server.pc.WriteTo(packet, address)
}

func (server *Server) removeConn(conn *Conn) {
	if server == nil || conn == nil {
		return
	}
	server.mu.Lock()
	if server.conns[conn.keys.Tag] == conn {
		delete(server.conns, conn.keys.Tag)
	}
	if server.active[conn.sessionID] == conn {
		delete(server.active, conn.sessionID)
	}
	for key, value := range server.handshakes {
		if value == conn {
			delete(server.handshakes, key)
		}
	}
	server.mu.Unlock()
}
