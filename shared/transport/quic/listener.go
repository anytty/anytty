package quic

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/anytty/anytty/shared/netpath"
	"github.com/anytty/anytty/shared/transport"
	quicgo "github.com/quic-go/quic-go"
)

// Listener accepts incoming QUIC connections and wraps them as transport.Session.
type Listener struct {
	ql         *quicgo.Listener
	udpConn    net.PacketConn
	autoConn   *autoConnectPacketConn
	certSHA256 [32]byte
}

var _ transport.SessionListener = (*Listener)(nil)

// Listen binds a UDP socket on address and listens for QUIC sessions using
// tlsConf (which must configure ALPN or have NextProtos empty so ALPN is added).
func Listen(address string, tlsConf *tls.Config, quicConf *quicgo.Config) (*Listener, error) {
	if tlsConf == nil {
		return nil, errors.New("transport/quic: TLS config is required")
	}
	clonedTLS := tlsConf.Clone()
	if len(clonedTLS.NextProtos) == 0 {
		clonedTLS.NextProtos = []string{ALPN}
	}
	if clonedTLS.MinVersion < tls.VersionTLS13 {
		clonedTLS.MinVersion = tls.VersionTLS13
	}
	if quicConf == nil {
		quicConf = DefaultQUICConfig()
	}
	udpAddr, err := net.ResolveUDPAddr("udp", address)
	if err != nil {
		return nil, fmt.Errorf("transport/quic: resolve udp %q: %w", address, err)
	}
	udpConn, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		return nil, fmt.Errorf("transport/quic: listen udp %q: %w", address, err)
	}
	// Bound OS UDP socket buffers cleanly (macOS rejects >= 8 MiB because of
	// kernel mbuf overhead, so step down to the highest accepted size).
	netpath.TuneUDPBuffers(udpConn)
	netpath.DisableUDPConnReset(udpConn)

	ql, err := quicgo.Listen(udpConn, clonedTLS, quicConf)
	if err != nil {
		_ = udpConn.Close()
		return nil, fmt.Errorf("transport/quic: listen: %w", err)
	}
	var certHash [32]byte
	if len(clonedTLS.Certificates) > 0 && len(clonedTLS.Certificates[0].Certificate) > 0 {
		certHash = sha256Sum(clonedTLS.Certificates[0].Certificate[0])
	}
	return &Listener{ql: ql, udpConn: udpConn, certSHA256: certHash}, nil
}

// ListenEphemeral creates an ephemeral self-signed ECDSA TLS 1.3 certificate
// and binds a QUIC listener on address. Callers deliver CertFingerprintHex()
// over an already-authenticated control channel for exact peer pinning.
func ListenEphemeral(address string, quicConf *quicgo.Config) (*Listener, error) {
	cert, err := GenerateSelfSignedCert()
	if err != nil {
		return nil, err
	}
	tlsConf := &tls.Config{
		Certificates: []tls.Certificate{cert},
		NextProtos:   []string{ALPN},
		MinVersion:   tls.VersionTLS13,
	}
	return Listen(address, tlsConf, quicConf)
}

// ListenSingleConnectedEphemeral binds a single-peer QUIC listener whose UDP
// socket automatically promotes to a 4-tuple connected UDP socket on the first
// received packet. Use this for dedicated 1:1 sessions (such as LAN desktop
// media) so macOS XNU uses O(1) connected UDP lookup instead of scanning
// wildcard PCBs.
func ListenSingleConnectedEphemeral(address string, quicConf *quicgo.Config) (*Listener, error) {
	cert, err := GenerateSelfSignedCert()
	if err != nil {
		return nil, err
	}
	return ListenSingleConnectedWithCert(address, cert, quicConf)
}

// ListenSingleConnectedWithCert binds a single-peer auto-connecting QUIC
// listener using a pre-generated TLS certificate.
func ListenSingleConnectedWithCert(address string, cert tls.Certificate, quicConf *quicgo.Config) (*Listener, error) {
	if quicConf == nil {
		quicConf = DefaultQUICConfig()
	}
	tlsConf := &tls.Config{
		Certificates: []tls.Certificate{cert},
		NextProtos:   []string{ALPN},
		MinVersion:   tls.VersionTLS13,
	}
	autoConn, err := listenAutoConnectUDP(address)
	if err != nil {
		return nil, fmt.Errorf("transport/quic: listen auto-connect udp %q: %w", address, err)
	}
	ql, err := quicgo.Listen(autoConn, tlsConf, quicConf)
	if err != nil {
		_ = autoConn.Close()
		return nil, fmt.Errorf("transport/quic: listen: %w", err)
	}
	var certHash [32]byte
	if len(cert.Certificate) > 0 && len(cert.Certificate[0]) > 0 {
		certHash = sha256Sum(cert.Certificate[0])
	}
	return &Listener{
		ql:         ql,
		udpConn:    autoConn,
		autoConn:   autoConn,
		certSHA256: certHash,
	}, nil
}

// DemoteToListening reverts a single-peer auto-connected listener back to
// unconnected listening on the same port (e.g. after rejecting an unauthenticated
// probe peer).
func (l *Listener) DemoteToListening() {
	if l != nil && l.autoConn != nil {
		l.autoConn.Demote()
	}
}

// IsConnectedUDP reports whether the listener's underlying UDP socket has been
// promoted to a 4-tuple connected socket.
func (l *Listener) IsConnectedUDP() bool {
	return l != nil && l.autoConn != nil && l.autoConn.IsConnected()
}

func (l *Listener) AcceptSession(ctx context.Context) (transport.Session, error) {
	if l == nil || l.ql == nil {
		return nil, transport.ErrSessionClosed
	}
	if ctx == nil {
		ctx = context.Background()
	}
	conn, err := l.ql.Accept(ctx)
	if err != nil {
		return nil, err
	}
	return NewServerSession(conn)
}

func (l *Listener) Addr() string {
	if l == nil || l.ql == nil {
		return ""
	}
	return l.ql.Addr().String()
}

// UDPPort returns the bound UDP port number.
func (l *Listener) UDPPort() int {
	if l == nil || l.ql == nil {
		return 0
	}
	if addr, ok := l.ql.Addr().(*net.UDPAddr); ok {
		return addr.Port
	}
	return 0
}

// CertFingerprintHex returns the lowercase hex SHA-256 of the listener's leaf
// certificate.
func (l *Listener) CertFingerprintHex() string {
	if l == nil {
		return ""
	}
	return hex.EncodeToString(l.certSHA256[:])
}

func (l *Listener) Close() error {
	if l == nil {
		return nil
	}
	var firstErr error
	if l.ql != nil {
		firstErr = l.ql.Close()
	}
	if l.udpConn != nil {
		if err := l.udpConn.Close(); firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// DialContext connects to a QUIC listener using standard TLS verification and
// returns a transport.Session with a verified TLS exporter binding.
func DialContext(ctx context.Context, address string, tlsConf *tls.Config, quicConf *quicgo.Config) (*Session, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if tlsConf == nil {
		return nil, errors.New("transport/quic: TLS config is required")
	}
	clonedTLS := tlsConf.Clone()
	if len(clonedTLS.NextProtos) == 0 {
		clonedTLS.NextProtos = []string{ALPN}
	}
	if clonedTLS.MinVersion < tls.VersionTLS13 {
		clonedTLS.MinVersion = tls.VersionTLS13
	}
	if quicConf == nil {
		quicConf = DefaultQUICConfig()
	}
	conn, onClose, err := dialUDPConn(ctx, address, clonedTLS, quicConf, nil)
	if err != nil {
		return nil, err
	}
	sess, err := NewClientSession(conn)
	if err != nil {
		onClose()
		return nil, err
	}
	sess.setOnClose(onClose)
	return sess, nil
}

// DialPinnedContext connects to a QUIC listener whose ephemeral certificate
// SHA-256 fingerprint was delivered over an authenticated channel.
func DialPinnedContext(ctx context.Context, address string, expectedCertHex string, quicConf *quicgo.Config) (*Session, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	expectedBytes, err := hex.DecodeString(strings.TrimSpace(expectedCertHex))
	if err != nil || len(expectedBytes) != sha256.Size {
		return nil, errors.New("transport/quic: invalid pinned certificate SHA-256")
	}
	var expected [32]byte
	copy(expected[:], expectedBytes)

	tlsConf := &tls.Config{
		InsecureSkipVerify: true, // Verified via exact leaf SHA-256 pin below.
		NextProtos:         []string{ALPN},
		MinVersion:         tls.VersionTLS13,
		VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
			if len(rawCerts) == 0 {
				return errors.New("transport/quic: peer presented no certificate")
			}
			got := sha256Sum(rawCerts[0])
			if got != expected {
				return errors.New("transport/quic: peer certificate fingerprint mismatch")
			}
			return nil
		},
	}
	if quicConf == nil {
		quicConf = DefaultQUICConfig()
	}
	conn, onClose, err := dialUDPConn(ctx, address, tlsConf, quicConf, nil)
	if err != nil {
		return nil, err
	}
	binding, err := transport.TLSExporterBinding(conn.ConnectionState().TLS)
	if err != nil {
		_ = conn.CloseWithError(appCloseCodeBase+quicgo.ApplicationErrorCode(transport.CloseReasonNormal), "binding error")
		onClose()
		return nil, fmt.Errorf("transport/quic: derive TLS exporter binding: %w", err)
	}
	sess, err := NewSessionWithBinding(conn, binding)
	if err != nil {
		onClose()
		return nil, err
	}
	sess.setOnClose(onClose)
	return sess, nil
}

// DialEphemeralContext connects over 4-tuple connected UDP to a QUIC listener
// presenting an ephemeral self-signed TLS 1.3 certificate and returns a
// transport.Session bound to the TLS 1.3 exporter channel binding.
//
// SECURITY: Callers MUST immediately authenticate the peer's pinned Ed25519
// DeviceIdentity over Session.PeerBinding() (e.g. remoteauth ClientHandshake
// with ChannelBindingTLSExporter) before transmitting any application data.
func DialEphemeralContext(ctx context.Context, address string, quicConf *quicgo.Config) (*Session, error) {
	return DialEphemeralWithControlContext(ctx, address, quicConf, nil)
}

// DialEphemeralWithControlContext is like DialEphemeralContext, but installs
// an optional net.Dialer.Control hook on the underlying UDP socket (for example
// Android android_setsocknetwork multi-network binding).
func DialEphemeralWithControlContext(
	ctx context.Context,
	address string,
	quicConf *quicgo.Config,
	control func(network, address string, raw syscall.RawConn) error,
) (*Session, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	tlsConf := &tls.Config{
		InsecureSkipVerify: true, // Peer identity is verified via remoteauth over TLSExporterBinding.
		NextProtos:         []string{ALPN},
		MinVersion:         tls.VersionTLS13,
	}
	if quicConf == nil {
		quicConf = DefaultQUICConfig()
	}
	conn, onClose, err := dialUDPConn(ctx, address, tlsConf, quicConf, control)
	if err != nil {
		return nil, err
	}
	binding, err := transport.TLSExporterBinding(conn.ConnectionState().TLS)
	if err != nil {
		_ = conn.CloseWithError(appCloseCodeBase+quicgo.ApplicationErrorCode(transport.CloseReasonNormal), "binding error")
		onClose()
		return nil, fmt.Errorf("transport/quic: derive TLS exporter binding: %w", err)
	}
	sess, err := NewSessionWithBinding(conn, binding)
	if err != nil {
		onClose()
		return nil, err
	}
	sess.setOnClose(onClose)
	return sess, nil
}

func resolveUDPAddrContext(ctx context.Context, address string) (*net.UDPAddr, error) {
	host, portStr, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		port, err = net.DefaultResolver.LookupPort(ctx, "udp", portStr)
		if err != nil {
			return nil, err
		}
	}
	if port <= 0 || port > 65535 {
		return nil, fmt.Errorf("invalid UDP port %d", port)
	}
	if ip, parseErr := netip.ParseAddr(host); parseErr == nil {
		return &net.UDPAddr{IP: ip.AsSlice(), Port: port, Zone: ip.Zone()}, nil
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	for _, candidate := range ips {
		if len(candidate.IP) > 0 {
			return &net.UDPAddr{IP: candidate.IP, Port: port, Zone: candidate.Zone}, nil
		}
	}
	return nil, fmt.Errorf("no IP addresses found for %q", host)
}

func dialUDPConn(
	ctx context.Context,
	address string,
	tlsConf *tls.Config,
	quicConf *quicgo.Config,
	control func(network, address string, raw syscall.RawConn) error,
) (*quicgo.Conn, func(), error) {
	remoteAddr, err := resolveUDPAddrContext(ctx, address)
	if err != nil {
		return nil, nil, fmt.Errorf("transport/quic: resolve %q: %w", address, err)
	}
	network := "udp4"
	if remoteAddr.IP != nil && remoteAddr.IP.To4() == nil {
		network = "udp6"
	}
	// Use a 4-tuple connected UDP socket so macOS XNU and Linux perform O(1)
	// PCB lookup on every sent/received packet, honoring optional socket
	// binding (e.g. Android multinetwork Control).
	netDialer := net.Dialer{Control: control}
	rawConn, err := netDialer.DialContext(ctx, network, remoteAddr.String())
	if err != nil {
		return nil, nil, fmt.Errorf("transport/quic: dial client udp: %w", err)
	}
	udpConn, ok := rawConn.(*net.UDPConn)
	if !ok {
		_ = rawConn.Close()
		return nil, nil, fmt.Errorf("transport/quic: unexpected udp conn type %T", rawConn)
	}
	netpath.TuneUDPBuffers(udpConn)
	netpath.DisableUDPConnReset(udpConn)
	pc := newConnectedPacketConn(udpConn, remoteAddr)
	tr := &quicgo.Transport{Conn: pc}
	conn, err := tr.Dial(ctx, remoteAddr, tlsConf, quicConf)
	if err != nil {
		_ = tr.Close()
		_ = udpConn.Close()
		return nil, nil, err
	}
	cleanup := func() {
		_ = tr.Close()
		_ = udpConn.Close()
	}
	return conn, cleanup, nil
}

// GenerateSelfSignedCert creates an ephemeral P-256 TLS certificate suitable
// for pinned QUIC listeners and tests.
func GenerateSelfSignedCert() (tls.Certificate, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("transport/quic: generate key: %w", err)
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("transport/quic: generate serial: %w", err)
	}
	now := time.Now().UTC()
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "anytty-quic"},
		NotBefore:    now.Add(-5 * time.Minute),
		NotAfter:     now.Add(7 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		DNSNames:     []string{"localhost", "anytty.local"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("transport/quic: create certificate: %w", err)
	}
	return tls.Certificate{
		Certificate: [][]byte{der},
		PrivateKey:  key,
	}, nil
}

func sha256Sum(data []byte) [32]byte {
	return sha256.Sum256(data)
}
