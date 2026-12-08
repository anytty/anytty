package lan

import (
	"bytes"
	"crypto/sha256"
	"testing"
)

func TestDataPacketFragmentationRoundTrip(t *testing.T) {
	mtu := 1200
	capacity := payloadCapacity(mtu)
	frame := bytes.Repeat([]byte{0xA5}, capacity*3+17)
	count := fragmentCount(len(frame), capacity)
	if count != 4 {
		t.Fatalf("fragment count = %d, want 4", count)
	}
	keys := sessionKeys{Tag: [SessionTagSize]byte{1, 2, 3, 4, 5, 6, 7, 8}}
	key := bytes.Repeat([]byte{0x42}, sha256.Size)

	for index := 0; index < count; index++ {
		start := index * capacity
		end := start + capacity
		if end > len(frame) {
			end = len(frame)
		}
		packet := appendDataPacket(make([]byte, 0, mtu), dataPacket{
			Flags:     FlagIntra,
			Tag:       keys.Tag,
			FrameID:   7,
			Sequence:  uint64(index + 1),
			TotalLen:  uint32(len(frame)),
			FragIndex: uint16(index),
			FragCount: uint16(count),
			FragLen:   uint16(end - start),
			Payload:   frame[start:end],
		}, key)
		if len(packet) > mtu {
			t.Fatalf("packet %d size = %d, exceeds MTU %d", index, len(packet), mtu)
		}
		decoded, err := decodeDataPacket(packet, key, mtu)
		if err != nil {
			t.Fatalf("decode packet %d: %v", index, err)
		}
		if decoded.FrameID != 7 || decoded.Sequence != uint64(index+1) ||
			decoded.TotalLen != uint32(len(frame)) || decoded.FragIndex != uint16(index) ||
			decoded.FragCount != uint16(count) || decoded.Flags != FlagIntra {
			t.Fatalf("decoded packet %d = %#v", index, decoded)
		}
		if !bytes.Equal(decoded.Payload, frame[start:end]) {
			t.Fatalf("payload %d mismatch", index)
		}
	}
}

func TestDecodeDataPacketRejectsTamperingAndOversize(t *testing.T) {
	mtu := 600
	key := bytes.Repeat([]byte{0x11}, sha256.Size)
	packet := appendDataPacket(nil, dataPacket{
		Tag: [SessionTagSize]byte{9}, FrameID: 1, Sequence: 1, TotalLen: 3,
		FragIndex: 0, FragCount: 1, FragLen: 3, Payload: []byte{1, 2, 3},
	}, key)

	tampered := append([]byte(nil), packet...)
	tampered[len(tampered)-1] ^= 0xFF
	if _, err := decodeDataPacket(tampered, key, mtu); err != ErrAuthentication {
		t.Fatalf("tampered decode error = %v, want %v", err, ErrAuthentication)
	}
	if _, err := decodeDataPacket(packet, key, len(packet)-1); err != ErrPacketTooLarge {
		t.Fatalf("oversize decode error = %v, want %v", err, ErrPacketTooLarge)
	}
	truncated := packet[:dataOverhead-1]
	if _, err := decodeDataPacket(truncated, key, mtu); err != ErrMalformed {
		t.Fatalf("truncated decode error = %v, want %v", err, ErrMalformed)
	}
}

func TestHandshakeProofsAreBoundToSessionAndMTU(t *testing.T) {
	token := bytes.Repeat([]byte{0x55}, 32)
	id, err := NewSessionID()
	if err != nil {
		t.Fatal(err)
	}
	var clientNonce, serverNonce [16]byte
	for index := range clientNonce {
		clientNonce[index] = byte(index)
		serverNonce[index] = byte(255 - index)
	}
	hello := helloPacket{ID: id, ClientNonce: clientNonce, MTU: 1200}
	encoded := appendHello(nil, hello, token)
	parsed, err := parseHello(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if !verifyHello(parsed, token) {
		t.Fatal("valid hello proof rejected")
	}
	if verifyHello(parsed, bytes.Repeat([]byte{0x56}, 32)) {
		t.Fatal("hello proof accepted with wrong token")
	}
	parsed.MTU++
	if verifyHello(parsed, token) {
		t.Fatal("hello proof is not bound to MTU")
	}

	ack := ackPacket{ID: id, ClientNonce: clientNonce, ServerNonce: serverNonce, MTU: 1200}
	encodedAck := appendHelloAck(nil, ack, token)
	parsedAck, err := parseHelloAck(encodedAck)
	if err != nil {
		t.Fatal(err)
	}
	if !verifyHelloAck(parsedAck, token) {
		t.Fatal("valid ack proof rejected")
	}
	parsedAck.ServerNonce[0] ^= 1
	if verifyHelloAck(parsedAck, token) {
		t.Fatal("ack proof is not bound to server nonce")
	}
}

func TestClampMTU(t *testing.T) {
	tests := []struct {
		requested, server, want int
	}{
		{requested: 1200, server: 1400, want: 1200},
		{requested: 1400, server: 900, want: 900},
		{requested: 100, server: 1200, want: MinMTU},
		{requested: 9000, server: 9000, want: MaxMTU},
	}
	for _, test := range tests {
		if got := clampMTU(test.requested, test.server); got != test.want {
			t.Errorf("clampMTU(%d,%d) = %d, want %d", test.requested, test.server, got, test.want)
		}
	}
}
