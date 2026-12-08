package lan

import (
	"bytes"
	"crypto/sha256"
	"testing"
	"time"
)

func BenchmarkAppendDataPacket(b *testing.B) {
	const mtu = 1200
	key := bytes.Repeat([]byte{0x42}, sha256.Size)
	payload := bytes.Repeat([]byte{0xA5}, payloadCapacity(mtu))
	packet := dataPacket{
		Flags: FlagIntra, Tag: [SessionTagSize]byte{1}, FrameID: 1, Sequence: 1,
		TotalLen: uint32(len(payload)), FragIndex: 0, FragCount: 1, FragLen: uint16(len(payload)), Payload: payload,
	}
	buffer := make([]byte, 0, mtu)
	b.SetBytes(int64(len(payload)))
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		buffer = buffer[:0]
		_ = appendDataPacket(buffer, packet, key)
	}
}

func BenchmarkDecodeDataPacket(b *testing.B) {
	const mtu = 1200
	key := bytes.Repeat([]byte{0x42}, sha256.Size)
	payload := bytes.Repeat([]byte{0xA5}, payloadCapacity(mtu))
	packet := appendDataPacket(nil, dataPacket{
		Flags: FlagIntra, Tag: [SessionTagSize]byte{1}, FrameID: 1, Sequence: 1,
		TotalLen: uint32(len(payload)), FragIndex: 0, FragCount: 1, FragLen: uint16(len(payload)), Payload: payload,
	}, key)
	b.SetBytes(int64(len(payload)))
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		if _, err := decodeDataPacket(packet, key, mtu); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkReassemblyOneMiBFrame(b *testing.B) {
	const mtu = 1200
	frame := bytes.Repeat([]byte{0xA5}, 1<<20)
	cfg := Config{
		MTU: mtu, MaxFrameSize: len(frame), MaxInFlightFrames: 4, MaxInFlightBytes: 8 << 20,
		MaxQueuedFrames: 4, MaxQueuedBytes: 16 << 20, FrameTimeout: time.Second,
	}.normalized()
	capacity := payloadCapacity(mtu)
	count := fragmentCount(len(frame), capacity)
	packets := make([]dataPacket, 0, count)
	for index := 0; index < count; index++ {
		start := index * capacity
		end := start + capacity
		if end > len(frame) {
			end = len(frame)
		}
		packets = append(packets, dataPacket{
			Flags: FlagIntra, FrameID: 1, Sequence: uint64(index + 1),
			TotalLen: uint32(len(frame)), FragIndex: uint16(index), FragCount: uint16(count),
			FragLen: uint16(end - start), Payload: frame[start:end],
		})
	}
	queue := newFrameQueue(cfg.MaxQueuedFrames, cfg.MaxQueuedBytes)
	stats := &counters{}
	now := time.Unix(1, 0)
	b.SetBytes(int64(len(frame)))
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		receiver := newReceiver(cfg, mtu, queue, stats)
		for packetIndex := range packets {
			packets[packetIndex].Sequence = uint64(packetIndex + 1)
			receiver.handle(packets[packetIndex], now)
		}
		if got := queue.pop(); len(got) != len(frame) {
			b.Fatalf("reassembled %d bytes, want %d", len(got), len(frame))
		}
	}
}

func BenchmarkHandshakeHMAC(b *testing.B) {
	token := bytes.Repeat([]byte{0x55}, 32)
	id := SessionID{1, 2, 3}
	var clientNonce, serverNonce [16]byte
	hello := helloPacket{ID: id, ClientNonce: clientNonce, MTU: 1200}
	packet := appendHello(nil, hello, token)
	b.SetBytes(int64(len(packet)))
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		parsed, err := parseHello(packet)
		if err != nil {
			b.Fatal(err)
		}
		if !verifyHello(parsed, token) {
			b.Fatal("proof rejected")
		}
	}
	_ = serverNonce
}
