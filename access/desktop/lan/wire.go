package lan

import (
	"crypto/hmac"
	cryptorand "crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"fmt"
)

const (
	// Magic identifies the direct LAN media protocol. It is intentionally
	// distinct from PYW1 so a raw PYW1 payload cannot be mistaken for a packet.
	Magic = "PYWL"
	// Version is the wire version understood by this implementation.
	Version uint8 = 1

	packetHello    uint8 = 0x01
	packetHelloAck uint8 = 0x02
	packetReject   uint8 = 0x03
	packetVideo    uint8 = 0x10

	prefixSize     = 8
	dataHeaderSize = 42
	authTagSize    = 16
	dataOverhead   = dataHeaderSize + authTagSize

	helloSize  = 76
	ackSize    = 92
	rejectSize = 41

	// FlagIntra marks an independently decodable frame. PyroWave is intra-only,
	// so SendFrame sets it on every frame. It is carried for future codecs and
	// for diagnostics; the reassembler does not require it.
	FlagIntra uint8 = 1 << 0

	// SessionTagSize is the number of key-derived bytes used to demultiplex
	// datagrams on a shared server socket. The full 128-bit session ID is only
	// used during the authenticated handshake.
	SessionTagSize = 8

	// SequenceWindow is the number of recent datagram sequence numbers kept for
	// duplicate/replay filtering. It is intentionally larger than the largest
	// expected reordering distance on a LAN.
	SequenceWindow = 2048
)

const (
	helloLabel = "PYWL/1 hello"
	ackLabel   = "PYWL/1 ack"
	tagLabel   = "PYWL/1 tag"
	c2sLabel   = "PYWL/1 c2s"
	s2cLabel   = "PYWL/1 s2c"
)

const (
	rejectUnauthorized uint8 = 1
	rejectNotLAN       uint8 = 2
	rejectBusy         uint8 = 3
	rejectTagCollision uint8 = 4
)

// SessionID is a 128-bit opaque media-session identifier created on the
// authenticated access channel. It is public (it is not the token), but it is
// unguessable enough to avoid cross-session collisions.
type SessionID [16]byte

// NewSessionID returns a cryptographically random session ID.
func NewSessionID() (SessionID, error) {
	var id SessionID
	if _, err := cryptorand.Read(id[:]); err != nil {
		return id, fmt.Errorf("lan: generate session ID: %w", err)
	}
	return id, nil
}

// ParseSessionID decodes the hex form printed by SessionID.String.
func ParseSessionID(value string) (SessionID, error) {
	var id SessionID
	decoded, err := hex.DecodeString(value)
	if err != nil || len(decoded) != len(id) {
		return id, fmt.Errorf("lan: session ID must be 32 hex characters")
	}
	copy(id[:], decoded)
	return id, nil
}

func (id SessionID) String() string { return hex.EncodeToString(id[:]) }

// IsZero reports the all-zero sentinel. The transport rejects it because it
// almost always means a caller forgot to allocate a session ID.
func (id SessionID) IsZero() bool {
	var zero SessionID
	return subtle.ConstantTimeCompare(id[:], zero[:]) == 1
}

func validateSessionID(id SessionID) error {
	if id.IsZero() {
		return fmt.Errorf("%w: session ID must not be zero", ErrInvalidConfig)
	}
	return nil
}

func validateToken(token []byte) error {
	if len(token) < MinTokenSize {
		return fmt.Errorf("%w: session token must be at least %d bytes", ErrInvalidConfig, MinTokenSize)
	}
	return nil
}

// dataPacket is the decoded form of one video datagram.
type dataPacket struct {
	Flags     uint8
	Tag       [SessionTagSize]byte
	FrameID   uint64
	Sequence  uint64
	TotalLen  uint32
	FragIndex uint16
	FragCount uint16
	FragLen   uint16
	Payload   []byte
}

func packetType(packet []byte) (uint8, error) {
	if len(packet) < prefixSize {
		return 0, ErrMalformed
	}
	if string(packet[:4]) != Magic || packet[4] != Version {
		return 0, ErrMalformed
	}
	return packet[5], nil
}

func appendPrefix(dst []byte, typ uint8) []byte {
	dst = append(dst, Magic[0], Magic[1], Magic[2], Magic[3], Version, typ, 0, 0)
	return dst
}

func appendDataPacket(dst []byte, packet dataPacket, key []byte) []byte {
	start := len(dst)
	var header [dataHeaderSize]byte
	copy(header[:4], Magic)
	header[4] = Version
	header[5] = packetVideo
	header[6] = packet.Flags
	copy(header[8:16], packet.Tag[:])
	binary.BigEndian.PutUint64(header[16:24], packet.FrameID)
	binary.BigEndian.PutUint64(header[24:32], packet.Sequence)
	binary.BigEndian.PutUint32(header[32:36], packet.TotalLen)
	binary.BigEndian.PutUint16(header[36:38], packet.FragIndex)
	binary.BigEndian.PutUint16(header[38:40], packet.FragCount)
	binary.BigEndian.PutUint16(header[40:42], packet.FragLen)
	dst = append(dst, header[:]...)
	dst = append(dst, packet.Payload...)
	sum := packetMAC(key, dst[start:start+dataHeaderSize+len(packet.Payload)])
	dst = append(dst, sum[:]...)
	return dst
}

// decodeDataPacket validates the fixed header, the negotiated packet budget and
// the per-datagram MAC. The returned Payload aliases packet storage.
func decodeDataPacket(packet, key []byte, maxPacketSize int) (dataPacket, error) {
	var decoded dataPacket
	if len(packet) < dataOverhead {
		return decoded, ErrMalformed
	}
	if maxPacketSize > 0 && len(packet) > maxPacketSize {
		return decoded, ErrPacketTooLarge
	}
	typ, err := packetType(packet)
	if err != nil || typ != packetVideo {
		return decoded, ErrMalformed
	}
	decoded.Flags = packet[6]
	copy(decoded.Tag[:], packet[8:16])
	decoded.FrameID = binary.BigEndian.Uint64(packet[16:24])
	decoded.Sequence = binary.BigEndian.Uint64(packet[24:32])
	decoded.TotalLen = binary.BigEndian.Uint32(packet[32:36])
	decoded.FragIndex = binary.BigEndian.Uint16(packet[36:38])
	decoded.FragCount = binary.BigEndian.Uint16(packet[38:40])
	decoded.FragLen = binary.BigEndian.Uint16(packet[40:42])
	payloadLen := len(packet) - dataOverhead
	if int(decoded.FragLen) != payloadLen {
		return decoded, ErrMalformed
	}
	want := packetMAC(key, packet[:dataHeaderSize+payloadLen])
	if subtle.ConstantTimeCompare(want[:], packet[dataHeaderSize+payloadLen:]) != 1 {
		return decoded, ErrAuthentication
	}
	decoded.Payload = packet[dataHeaderSize : dataHeaderSize+payloadLen]
	return decoded, nil
}

func packetMAC(key, data []byte) [authTagSize]byte {
	sum := hmacParts(key, data)
	var tag [authTagSize]byte
	copy(tag[:], sum[:])
	return tag
}

func hmacParts(key []byte, parts ...[]byte) [sha256.Size]byte {
	mac := hmac.New(sha256.New, key)
	for _, part := range parts {
		_, _ = mac.Write(part)
	}
	var sum [sha256.Size]byte
	copy(sum[:], mac.Sum(nil))
	return sum
}

// helloPacket is the first client datagram. The token itself never crosses the
// wire; the client proves possession with an HMAC over the session ID, nonce and
// requested MTU.
type helloPacket struct {
	ID          SessionID
	ClientNonce [16]byte
	MTU         int
	Proof       [sha256.Size]byte
}

func appendHello(dst []byte, hello helloPacket, token []byte) []byte {
	dst = appendPrefix(dst, packetHello)
	dst = append(dst, hello.ID[:]...)
	dst = append(dst, hello.ClientNonce[:]...)
	var mtu [2]byte
	binary.BigEndian.PutUint16(mtu[:], uint16(hello.MTU))
	dst = append(dst, mtu[:]...)
	dst = append(dst, 0, 0)
	sum := hmacParts(token, []byte(helloLabel), hello.ID[:], hello.ClientNonce[:], mtu[:])
	dst = append(dst, sum[:]...)
	return dst
}

func parseHello(packet []byte) (helloPacket, error) {
	var hello helloPacket
	if len(packet) != helloSize {
		return hello, ErrMalformed
	}
	typ, err := packetType(packet)
	if err != nil || typ != packetHello {
		return hello, ErrMalformed
	}
	copy(hello.ID[:], packet[8:24])
	copy(hello.ClientNonce[:], packet[24:40])
	hello.MTU = int(binary.BigEndian.Uint16(packet[40:42]))
	copy(hello.Proof[:], packet[44:76])
	return hello, nil
}

func verifyHello(hello helloPacket, token []byte) bool {
	var mtu [2]byte
	binary.BigEndian.PutUint16(mtu[:], uint16(hello.MTU))
	sum := hmacParts(token, []byte(helloLabel), hello.ID[:], hello.ClientNonce[:], mtu[:])
	return subtle.ConstantTimeCompare(sum[:], hello.Proof[:]) == 1
}

type ackPacket struct {
	ID          SessionID
	ClientNonce [16]byte
	ServerNonce [16]byte
	MTU         int
	Proof       [sha256.Size]byte
}

func appendHelloAck(dst []byte, ack ackPacket, token []byte) []byte {
	dst = appendPrefix(dst, packetHelloAck)
	dst = append(dst, ack.ID[:]...)
	dst = append(dst, ack.ClientNonce[:]...)
	dst = append(dst, ack.ServerNonce[:]...)
	var mtu [2]byte
	binary.BigEndian.PutUint16(mtu[:], uint16(ack.MTU))
	dst = append(dst, mtu[:]...)
	dst = append(dst, 0, 0)
	sum := hmacParts(token, []byte(ackLabel), ack.ID[:], ack.ClientNonce[:], ack.ServerNonce[:], mtu[:])
	dst = append(dst, sum[:]...)
	return dst
}

func parseHelloAck(packet []byte) (ackPacket, error) {
	var ack ackPacket
	if len(packet) != ackSize {
		return ack, ErrMalformed
	}
	typ, err := packetType(packet)
	if err != nil || typ != packetHelloAck {
		return ack, ErrMalformed
	}
	copy(ack.ID[:], packet[8:24])
	copy(ack.ClientNonce[:], packet[24:40])
	copy(ack.ServerNonce[:], packet[40:56])
	ack.MTU = int(binary.BigEndian.Uint16(packet[56:58]))
	copy(ack.Proof[:], packet[60:92])
	return ack, nil
}

func verifyHelloAck(ack ackPacket, token []byte) bool {
	var mtu [2]byte
	binary.BigEndian.PutUint16(mtu[:], uint16(ack.MTU))
	sum := hmacParts(token, []byte(ackLabel), ack.ID[:], ack.ClientNonce[:], ack.ServerNonce[:], mtu[:])
	return subtle.ConstantTimeCompare(sum[:], ack.Proof[:]) == 1
}

func appendReject(dst []byte, id SessionID, clientNonce [16]byte, reason uint8) []byte {
	dst = appendPrefix(dst, packetReject)
	dst = append(dst, id[:]...)
	dst = append(dst, clientNonce[:]...)
	dst = append(dst, reason)
	return dst
}

func parseReject(packet []byte) (SessionID, [16]byte, uint8, error) {
	var id SessionID
	var nonce [16]byte
	if len(packet) != rejectSize {
		return id, nonce, 0, ErrMalformed
	}
	typ, err := packetType(packet)
	if err != nil || typ != packetReject {
		return id, nonce, 0, ErrMalformed
	}
	copy(id[:], packet[8:24])
	copy(nonce[:], packet[24:40])
	return id, nonce, packet[40], nil
}

func rejectReason(reason uint8) string {
	switch reason {
	case rejectUnauthorized:
		return "session is unknown or the token proof is invalid"
	case rejectNotLAN:
		return "peer address is not on a private LAN"
	case rejectBusy:
		return "server accept queue is full"
	case rejectTagCollision:
		return "session tag collides with an active session"
	default:
		return fmt.Sprintf("server rejected handshake (reason %d)", reason)
	}
}

type sessionKeys struct {
	Tag [SessionTagSize]byte
	C2S [sha256.Size]byte
	S2C [sha256.Size]byte
}

func deriveSessionKeys(token []byte, id SessionID, clientNonce, serverNonce [16]byte) sessionKeys {
	tagSum := hmacParts(token, []byte(tagLabel), id[:], clientNonce[:], serverNonce[:])
	c2s := hmacParts(token, []byte(c2sLabel), id[:], clientNonce[:], serverNonce[:])
	s2c := hmacParts(token, []byte(s2cLabel), id[:], clientNonce[:], serverNonce[:])
	var keys sessionKeys
	copy(keys.Tag[:], tagSum[:SessionTagSize])
	keys.C2S = c2s
	keys.S2C = s2c
	return keys
}

func clampMTU(requested, serverMax int) int {
	if requested < MinMTU {
		requested = MinMTU
	}
	if serverMax > MaxMTU {
		serverMax = MaxMTU
	}
	if requested > serverMax {
		requested = serverMax
	}
	return requested
}

func payloadCapacity(mtu int) int {
	capacity := mtu - dataOverhead
	return capacity
}

func fragmentCount(total, capacity int) int {
	if total <= 0 || capacity <= 0 {
		return 0
	}
	return (total + capacity - 1) / capacity
}

func errMalformedf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrMalformed, fmt.Sprintf(format, args...))
}
