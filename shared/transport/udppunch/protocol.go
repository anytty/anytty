// Package udppunch implements AnyTTY's hardened UDP hole-punching engine.
//
// All control packets are fixed 48-byte zero-padded datagrams starting with
// '/' (0x2F), so (b[0] & 0xC0) == 0x00 and quic-go cleanly demultiplexes them
// from QUIC packets via Transport.ReadNonQUICPacket. Every packet carries a
// directional 128-bit token validated in constant time to prevent self-
// reflection and spoofed nomination.
package udppunch

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/binary"
	"fmt"
)

const (
	// PacketSize is the fixed wire length of every udppunch control packet.
	PacketSize = 48

	// ProtocolVersion is the current udppunch wire protocol version.
	ProtocolVersion byte = 0x01

	// TokenSize is the length in bytes of a directional 128-bit punch token.
	TokenSize = 16
)

// PacketKind identifies the udppunch wire message type.
type PacketKind uint8

const (
	PacketProbe    PacketKind = iota + 1 // "/PP"
	PacketAck                            // "/PA"
	PacketNominate                       // "/PN"
)

func (k PacketKind) String() string {
	switch k {
	case PacketProbe:
		return "/PP"
	case PacketAck:
		return "/PA"
	case PacketNominate:
		return "/PN"
	default:
		return fmt.Sprintf("PacketKind(%d)", k)
	}
}

// Token is a 128-bit directional authentication token exchanged over TLS
// signaling before UDP hole-punching begins.
type Token [TokenSize]byte

// GenerateToken returns a cryptographically random non-zero 128-bit token.
func GenerateToken() (Token, error) {
	var t Token
	for {
		if _, err := rand.Read(t[:]); err != nil {
			return Token{}, fmt.Errorf("udppunch: generate token: %w", err)
		}
		if !t.IsZero() {
			return t, nil
		}
	}
}

// IsZero reports whether t is all zero bytes.
func (t Token) IsZero() bool {
	var zero Token
	return subtle.ConstantTimeCompare(t[:], zero[:]) == 1
}

// Equal compares two tokens in constant time.
func (t Token) Equal(other Token) bool {
	return subtle.ConstantTimeCompare(t[:], other[:]) == 1
}

// Packet is a decoded 48-byte udppunch wire control packet.
type Packet struct {
	Kind    PacketKind
	Version byte
	Token   Token
	ProbeID uint64
}

// EncodePacket encodes pkt into the fixed 48-byte zero-padded wire format:
//
//	[0..2]  magic: "/PP", "/PA", or "/PN" (first byte '/' = 0x2F, (b[0]&0xC0)==0)
//	[3]     version (0x01)
//	[4..19] 16-byte directional token
//	[20..27] 8-byte big-endian probeID
//	[28..47] zero padding
func EncodePacket(pkt Packet) ([PacketSize]byte, error) {
	var out [PacketSize]byte
	switch pkt.Kind {
	case PacketProbe:
		out[0], out[1], out[2] = '/', 'P', 'P'
	case PacketAck:
		out[0], out[1], out[2] = '/', 'P', 'A'
	case PacketNominate:
		out[0], out[1], out[2] = '/', 'P', 'N'
	default:
		return out, fmt.Errorf("udppunch: unsupported packet kind %d", pkt.Kind)
	}
	ver := pkt.Version
	if ver == 0 {
		ver = ProtocolVersion
	}
	out[3] = ver
	copy(out[4:20], pkt.Token[:])
	binary.BigEndian.PutUint64(out[20:28], pkt.ProbeID)
	// Bytes [28:48] remain zero-padded.
	return out, nil
}

// DecodePacket validates and decodes a fixed 48-byte udppunch control packet.
func DecodePacket(b []byte) (Packet, bool) {
	if len(b) != PacketSize || b[0] != '/' || b[1] != 'P' || b[3] != ProtocolVersion {
		return Packet{}, false
	}
	var kind PacketKind
	switch b[2] {
	case 'P':
		kind = PacketProbe
	case 'A':
		kind = PacketAck
	case 'N':
		kind = PacketNominate
	default:
		return Packet{}, false
	}
	// Enforce zero padding on [28:48] so malformed or random payloads are rejected.
	var pad byte
	for i := 28; i < PacketSize; i++ {
		pad |= b[i]
	}
	if pad != 0 {
		return Packet{}, false
	}
	var pkt Packet
	pkt.Kind = kind
	pkt.Version = b[3]
	copy(pkt.Token[:], b[4:20])
	pkt.ProbeID = binary.BigEndian.Uint64(b[20:28])
	return pkt, true
}

// IsControlPacket reports whether b is a structurally valid 48-byte udppunch
// control packet. Callers MUST still verify pkt.Token.Equal(expectedRecvToken).
func IsControlPacket(b []byte) bool {
	_, ok := DecodePacket(b)
	return ok
}
