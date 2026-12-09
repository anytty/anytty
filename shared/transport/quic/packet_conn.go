package quic

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/anytty/anytty/shared/netpath"
	"github.com/anytty/anytty/shared/transport"
	quicgo "github.com/quic-go/quic-go"
)

const (
	// DefaultPacketConnKeepAlivePeriod is the default QUIC keep-alive period
	// applied by DialPacketConn and ListenSinglePacketConn when unset.
	DefaultPacketConnKeepAlivePeriod = 3 * time.Second

	nonQUICReadBufferSize = 2048
)

// PacketConnDialConfig configures DialPacketConn over a pre-opened (e.g.
// hole-punched) net.PacketConn.
type PacketConnDialConfig struct {
	// QUICConfig optionally overrides DefaultQUICConfig(). A clone is used so
	// the caller's struct is never mutated.
	QUICConfig *quicgo.Config

	// TLSConfig optionally overrides the default ephemeral TLS 1.3 client
	// config (InsecureSkipVerify: true, ALPN, TLS 1.3). Callers using self-
	// signed certificates MUST authenticate the peer over Session.PeerBinding().
	TLSConfig *tls.Config

	// KeepAlivePeriod overrides QUICConfig.KeepAlivePeriod when > 0.
	// If neither KeepAlivePeriod nor QUICConfig.KeepAlivePeriod is positive,
	// DefaultPacketConnKeepAlivePeriod (3s) is used.
	KeepAlivePeriod time.Duration

	// OnNonQUICPacket, when non-nil, receives non-QUIC packets ((b[0]&0xC0)==0)
	// demultiplexed by quicgo.Transport.ReadNonQUICPacket. Replies sent through
	// reply are routed via quicgo.Transport.WriteTo (never pc.WriteTo).
	OnNonQUICPacket func(payload []byte, from net.Addr, reply func([]byte, net.Addr) error)

	// CloseConnOnClose closes pc when the returned Session closes (or if
	// DialPacketConn fails after validating inputs).
	CloseConnOnClose bool

	// InitialBitrateCapBPS optionally caps initial desktop capture bitrate
	// (e.g. 5_000_000 for Relay sessions; 0 = unlimited for LAN/P2P).
	InitialBitrateCapBPS int64

	// MaxBitrateCapBPS optionally caps maximum desktop bitrate (e.g.
	// 20_000_000 for Relay sessions; 0 = unlimited for LAN/P2P).
	MaxBitrateCapBPS int64

	// RelayRestricted marks the session as traversing a policy-gated official
	// relay. Default is false (LAN, P2P, and self-hosted relays are always
	// unrestricted).
	RelayRestricted bool

	// AllowDesktop controls whether remote desktop is permitted when
	// RelayRestricted is true.
	AllowDesktop bool

	// AllowFileTransfer controls whether file download, upload, and mutations
	// are permitted when RelayRestricted is true.
	AllowFileTransfer bool
}

// PacketConnListenConfig configures ListenSinglePacketConn over a pre-opened
// (e.g. hole-punched) net.PacketConn.
type PacketConnListenConfig struct {
	// QUICConfig optionally overrides DefaultQUICConfig(). A clone is used so
	// the caller's struct is never mutated.
	QUICConfig *quicgo.Config

	// TLSConfig optionally overrides the default TLS 1.3 server config. If
	// cert has a certificate chain, it is applied to the cloned TLSConfig.
	TLSConfig *tls.Config

	// KeepAlivePeriod overrides QUICConfig.KeepAlivePeriod when > 0.
	// If neither KeepAlivePeriod nor QUICConfig.KeepAlivePeriod is positive,
	// DefaultPacketConnKeepAlivePeriod (3s) is used.
	KeepAlivePeriod time.Duration

	// OnNonQUICPacket, when non-nil, receives non-QUIC packets ((b[0]&0xC0)==0)
	// demultiplexed by quicgo.Transport.ReadNonQUICPacket. Replies sent through
	// reply are routed via quicgo.Transport.WriteTo (never pc.WriteTo).
	OnNonQUICPacket func(payload []byte, from net.Addr, reply func([]byte, net.Addr) error)

	// CloseConnOnClose closes pc when the returned Session closes (or if
	// ListenSinglePacketConn fails after validating inputs).
	CloseConnOnClose bool

	// InitialBitrateCapBPS optionally caps initial desktop capture bitrate
	// (e.g. 5_000_000 for Relay sessions; 0 = unlimited for LAN/P2P).
	InitialBitrateCapBPS int64

	// MaxBitrateCapBPS optionally caps maximum desktop bitrate (e.g.
	// 20_000_000 for Relay sessions; 0 = unlimited for LAN/P2P).
	MaxBitrateCapBPS int64

	// RelayRestricted marks the accepted session as traversing a policy-gated
	// official relay. Default is false (LAN, P2P, and self-hosted relays are
	// always unrestricted).
	RelayRestricted bool

	// AllowDesktop controls whether remote desktop is permitted when
	// RelayRestricted is true.
	AllowDesktop bool

	// AllowFileTransfer controls whether file download, upload, and mutations
	// are permitted when RelayRestricted is true.
	AllowFileTransfer bool
}

// DialPacketConn dials a QUIC session over an existing net.PacketConn (for
// example, a hole-punched *net.UDPConn or virtual nattest.PacketConn).
//
// pc is passed directly to quicgo.Transport without wrapping so *net.UDPConn
// retains OOBCapablePacketConn optimizations (DPLPMTUD, ECN, recvmmsg, GSO)
// and NAT rebinding continues to work.
//
// The returned Session always uses transport.TLSExporterBinding so callers can
// authenticate self-signed ephemeral certs via remoteauth over PeerBinding().
func DialPacketConn(
	ctx context.Context,
	pc net.PacketConn,
	remote *net.UDPAddr,
	cfg PacketConnDialConfig,
) (*Session, error) {
	if pc == nil {
		return nil, errors.New("transport/quic: packet conn is required")
	}
	if remote == nil {
		return nil, errors.New("transport/quic: remote UDP address is required")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	tlsConf := buildPacketConnClientTLS(cfg.TLSConfig)
	quicConf := buildPacketConnQUICConfig(cfg.QUICConfig, cfg.KeepAlivePeriod)
	tunePacketConnIfUDP(pc)

	// Pass pc directly to quicgo.Transport so *net.UDPConn preserves
	// OOBCapablePacketConn (DF/DPLPMTUD, ECN, recvmmsg, GSO) and NAT rebinding.
	tr := &quicgo.Transport{Conn: pc}

	stopNonQUIC, cancelNonQUIC, err := startNonQUICReader(tr, cfg.OnNonQUICPacket)
	if err != nil {
		_ = tr.Close()
		if cfg.CloseConnOnClose {
			_ = pc.Close()
		}
		return nil, fmt.Errorf("transport/quic: start non-QUIC reader: %w", err)
	}

	var cleanupOnce sync.Once
	cleanup := func() {
		cleanupOnce.Do(func() {
			cancelNonQUIC()
			_ = tr.Close()
			stopNonQUIC()
			if cfg.CloseConnOnClose {
				_ = pc.Close()
			}
		})
	}

	conn, err := tr.Dial(ctx, remote, tlsConf, quicConf)
	if err != nil {
		cleanup()
		return nil, err
	}

	sess, err := newPacketConnSession(conn, cfg.InitialBitrateCapBPS, cfg.MaxBitrateCapBPS, cfg.RelayRestricted, cfg.AllowDesktop, cfg.AllowFileTransfer)
	if err != nil {
		cleanup()
		return nil, err
	}
	sess.setOnClose(cleanup)
	return sess, nil
}

// ListenSinglePacketConn accepts a single QUIC session over an existing
// net.PacketConn (for example, a hole-punched *net.UDPConn or virtual
// nattest.PacketConn).
//
// pc is passed directly to quicgo.Transport without wrapping so *net.UDPConn
// retains OOBCapablePacketConn optimizations (DPLPMTUD, ECN, recvmmsg, GSO)
// and NAT rebinding continues to work.
//
// Once one session is accepted, the underlying QUIC listener stops accepting
// further handshakes while the transport remains active for that session (and
// any configured OnNonQUICPacket handler) until the Session closes.
func ListenSinglePacketConn(
	ctx context.Context,
	pc net.PacketConn,
	cert tls.Certificate,
	cfg PacketConnListenConfig,
) (*Session, error) {
	if pc == nil {
		return nil, errors.New("transport/quic: packet conn is required")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	tlsConf, err := buildPacketConnServerTLS(cert, cfg.TLSConfig)
	if err != nil {
		return nil, err
	}
	quicConf := buildPacketConnQUICConfig(cfg.QUICConfig, cfg.KeepAlivePeriod)
	tunePacketConnIfUDP(pc)

	// Pass pc directly to quicgo.Transport so *net.UDPConn preserves
	// OOBCapablePacketConn (DF/DPLPMTUD, ECN, recvmmsg, GSO) and NAT rebinding.
	tr := &quicgo.Transport{Conn: pc}

	stopNonQUIC, cancelNonQUIC, err := startNonQUICReader(tr, cfg.OnNonQUICPacket)
	if err != nil {
		_ = tr.Close()
		if cfg.CloseConnOnClose {
			_ = pc.Close()
		}
		return nil, fmt.Errorf("transport/quic: start non-QUIC reader: %w", err)
	}

	var cleanupOnce sync.Once
	cleanup := func() {
		cleanupOnce.Do(func() {
			cancelNonQUIC()
			_ = tr.Close()
			stopNonQUIC()
			if cfg.CloseConnOnClose {
				_ = pc.Close()
			}
		})
	}

	ql, err := tr.Listen(tlsConf, quicConf)
	if err != nil {
		cleanup()
		return nil, fmt.Errorf("transport/quic: listen packet conn: %w", err)
	}

	conn, err := ql.Accept(ctx)
	_ = ql.Close()
	if err != nil {
		cleanup()
		return nil, err
	}

	sess, err := newPacketConnSession(conn, cfg.InitialBitrateCapBPS, cfg.MaxBitrateCapBPS, cfg.RelayRestricted, cfg.AllowDesktop, cfg.AllowFileTransfer)
	if err != nil {
		cleanup()
		return nil, err
	}
	sess.setOnClose(cleanup)
	return sess, nil
}

func newPacketConnSession(conn *quicgo.Conn, initialBitrateCapBPS, maxBitrateCapBPS int64, relayRestricted, allowDesktop, allowFileTransfer bool) (*Session, error) {
	binding, err := transport.TLSExporterBinding(conn.ConnectionState().TLS)
	if err != nil {
		_ = conn.CloseWithError(appCloseCodeBase+quicgo.ApplicationErrorCode(transport.CloseReasonNormal), "binding error")
		return nil, fmt.Errorf("transport/quic: derive TLS exporter binding: %w", err)
	}
	sess, err := newSessionWithBindingAndCaps(conn, binding, initialBitrateCapBPS, maxBitrateCapBPS)
	if err != nil {
		return nil, err
	}
	sess.relayRestricted = relayRestricted
	sess.allowDesktop = allowDesktop
	sess.allowFileTransfer = allowFileTransfer
	return sess, nil
}

func buildPacketConnClientTLS(override *tls.Config) *tls.Config {
	var tlsConf *tls.Config
	if override != nil {
		tlsConf = override.Clone()
	} else {
		tlsConf = &tls.Config{
			InsecureSkipVerify: true, // Peer identity is verified via remoteauth over TLSExporterBinding.
		}
	}
	if len(tlsConf.NextProtos) == 0 {
		tlsConf.NextProtos = []string{ALPN}
	}
	if tlsConf.MinVersion < tls.VersionTLS13 {
		tlsConf.MinVersion = tls.VersionTLS13
	}
	return tlsConf
}

func buildPacketConnServerTLS(cert tls.Certificate, override *tls.Config) (*tls.Config, error) {
	var tlsConf *tls.Config
	if override != nil {
		tlsConf = override.Clone()
	} else {
		tlsConf = &tls.Config{}
	}
	if len(cert.Certificate) > 0 {
		tlsConf.Certificates = append([]tls.Certificate{cert}, tlsConf.Certificates...)
	}
	if len(tlsConf.Certificates) == 0 && tlsConf.GetCertificate == nil {
		return nil, errors.New("transport/quic: server TLS certificate is required")
	}
	if len(tlsConf.NextProtos) == 0 {
		tlsConf.NextProtos = []string{ALPN}
	}
	if tlsConf.MinVersion < tls.VersionTLS13 {
		tlsConf.MinVersion = tls.VersionTLS13
	}
	return tlsConf, nil
}

func buildPacketConnQUICConfig(override *quicgo.Config, keepAlive time.Duration) *quicgo.Config {
	var quicConf *quicgo.Config
	if override != nil {
		quicConf = override.Clone()
	} else {
		quicConf = DefaultQUICConfig()
	}
	if keepAlive > 0 {
		quicConf.KeepAlivePeriod = keepAlive
	} else if quicConf.KeepAlivePeriod <= 0 {
		quicConf.KeepAlivePeriod = DefaultPacketConnKeepAlivePeriod
	}
	return quicConf
}

func tunePacketConnIfUDP(pc net.PacketConn) {
	if uc, ok := pc.(*net.UDPConn); ok {
		netpath.TuneUDPBuffers(uc)
		netpath.DisableUDPConnReset(uc)
	}
}

// startNonQUICReader primes quic-go's non-QUIC demux channel synchronously
// BEFORE tr.Listen/tr.Dial runs (avoiding the quic-go startup race where early
// non-QUIC packets could be dropped before readingNonQUICPackets is enabled),
// then starts the background read loop.
func startNonQUICReader(
	tr *quicgo.Transport,
	handler func(payload []byte, from net.Addr, reply func([]byte, net.Addr) error),
) (wait func(), cancel func(), err error) {
	if handler == nil {
		return func() {}, func() {}, nil
	}

	reply := func(data []byte, to net.Addr) error {
		if to == nil {
			return errors.New("transport/quic: reply destination address is required")
		}
		_, writeErr := tr.WriteTo(data, to)
		return writeErr
	}

	primeCtx, primeCancel := context.WithCancel(context.Background())
	primeCancel()
	primeBuf := make([]byte, nonQUICReadBufferSize)
	if n, from, primeErr := tr.ReadNonQUICPacket(primeCtx, primeBuf); primeErr == nil {
		if n > 0 {
			handler(append([]byte(nil), primeBuf[:n]...), from, reply)
		}
	} else if !errors.Is(primeErr, context.Canceled) {
		return nil, nil, primeErr
	}

	loopCtx, loopCancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, nonQUICReadBufferSize)
		for {
			n, from, readErr := tr.ReadNonQUICPacket(loopCtx, buf)
			if readErr != nil {
				return
			}
			if n <= 0 {
				continue
			}
			handler(append([]byte(nil), buf[:n]...), from, reply)
		}
	}()

	var waitOnce sync.Once
	waitFn := func() {
		waitOnce.Do(func() {
			loopCancel()
			<-done
		})
	}
	return waitFn, loopCancel, nil
}
