package streammux

import (
	"bytes"
	"errors"
	"testing"

	"github.com/anytty/anytty/shared/transport"
)

func TestHeaderLayout(t *testing.T) {
	frame := encodeDataFrame(0x01020304, []byte("payload"))
	want := []byte{byte(frameKindData), 0x01, 0x02, 0x03, 0x04}
	if len(frame) != HeaderSize+len("payload") {
		t.Fatalf("frame length = %d, want %d", len(frame), HeaderSize+len("payload"))
	}
	if !bytes.Equal(frame[:HeaderSize], want) {
		t.Fatalf("header = %x, want %x", frame[:HeaderSize], want)
	}
	header, payload, err := decodeFrame(frame)
	if err != nil {
		t.Fatalf("decodeFrame: %v", err)
	}
	if header.kind != frameKindData || header.streamID != 0x01020304 {
		t.Fatalf("decoded header = %+v", header)
	}
	if !bytes.Equal(payload, []byte("payload")) {
		t.Fatalf("payload = %q", payload)
	}
}

func TestFrameKindRoundTrip(t *testing.T) {
	cases := []struct {
		name string
		kind frameKind
	}{
		{"open", frameKindOpen},
		{"data", frameKindData},
		{"close-write", frameKindCloseWrite},
		{"reset", frameKindReset},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			frame := encodeFrame(testCase.kind, 7, []byte{0xaa})
			header, payload, err := decodeFrame(frame)
			if err != nil {
				t.Fatalf("decodeFrame: %v", err)
			}
			if header.kind != testCase.kind || header.streamID != 7 {
				t.Fatalf("header = %+v", header)
			}
			if !bytes.Equal(payload, []byte{0xaa}) {
				t.Fatalf("payload = %x", payload)
			}
		})
	}
}

func TestDecodeFrameRejectsMalformedHeaders(t *testing.T) {
	cases := []struct {
		name  string
		frame []byte
	}{
		{"short", []byte{byte(frameKindData), 0, 0}},
		{"zero kind", []byte{0, 0, 0, 0, 1}},
		{"unknown kind", []byte{6, 0, 0, 0, 1}},
		{"open zero id", []byte{byte(frameKindOpen), 0, 0, 0, 0}},
		{"data zero id", []byte{byte(frameKindData), 0, 0, 0, 0}},
		{"close-write zero id", []byte{byte(frameKindCloseWrite), 0, 0, 0, 0}},
		{"reset zero id", []byte{byte(frameKindReset), 0, 0, 0, 0}},
		{"session close with id", []byte{byte(frameKindSessionClose), 0, 0, 0, 9}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if _, _, err := decodeFrame(testCase.frame); !errors.Is(err, errMalformedFrame) {
				t.Fatalf("decodeFrame error = %v, want errMalformedFrame", err)
			}
		})
	}
}

func TestOpenPayloadRoundTrip(t *testing.T) {
	spec := transport.StreamSpec{
		StreamID:     "stream-\u4e16\u754c",
		ResourceKind: "browser",
		OpaqueToken:  []byte{0x00, 0xff, 0x10, 0x00, 0x7f},
		Priority:     -3,
		Metadata: map[string]string{
			"method": "CONNECT",
			"host":   "example.invalid",
			"empty":  "",
		},
	}
	payload, err := encodeOpenPayload(spec)
	if err != nil {
		t.Fatalf("encodeOpenPayload: %v", err)
	}
	got, err := decodeOpenPayload(payload)
	if err != nil {
		t.Fatalf("decodeOpenPayload: %v", err)
	}
	if got.StreamID != spec.StreamID || got.ResourceKind != spec.ResourceKind {
		t.Fatalf("decoded spec = %+v", got)
	}
	if !bytes.Equal(got.OpaqueToken, spec.OpaqueToken) {
		t.Fatalf("opaque token = %x, want %x", got.OpaqueToken, spec.OpaqueToken)
	}
	if got.Priority != spec.Priority {
		t.Fatalf("priority = %d, want %d", got.Priority, spec.Priority)
	}
	if len(got.Metadata) != len(spec.Metadata) {
		t.Fatalf("metadata = %v", got.Metadata)
	}
	for key, value := range spec.Metadata {
		if got.Metadata[key] != value {
			t.Fatalf("metadata[%q] = %q, want %q", key, got.Metadata[key], value)
		}
	}
}

func TestOpenPayloadBounds(t *testing.T) {
	oversized := transport.StreamSpec{
		StreamID: "big",
		Metadata: map[string]string{"key": string(make([]byte, maxOpenPayloadBytes+1))},
	}
	if _, err := encodeOpenPayload(oversized); err == nil {
		t.Fatal("encodeOpenPayload accepted an oversized metadata value")
	}

	tooMany := transport.StreamSpec{Metadata: make(map[string]string, maxMetadataEntries+1)}
	for index := 0; index <= maxMetadataEntries; index++ {
		tooMany.Metadata[string(rune(index))] = ""
	}
	if _, err := encodeOpenPayload(tooMany); err == nil {
		t.Fatal("encodeOpenPayload accepted too many metadata entries")
	}

	valid, err := encodeOpenPayload(transport.StreamSpec{StreamID: "ok"})
	if err != nil {
		t.Fatalf("encodeOpenPayload: %v", err)
	}
	if _, err := decodeOpenPayload(append(valid, 0x00)); !errors.Is(err, errMalformedFrame) {
		t.Fatalf("trailing bytes error = %v, want errMalformedFrame", err)
	}
	if _, err := decodeOpenPayload([]byte{openSpecVersion + 1}); !errors.Is(err, errMalformedFrame) {
		t.Fatalf("version error = %v, want errMalformedFrame", err)
	}
	if _, err := decodeOpenPayload(valid[:len(valid)-1]); !errors.Is(err, errMalformedFrame) {
		t.Fatalf("truncated error = %v, want errMalformedFrame", err)
	}
}

func TestSessionClosePayloadRoundTrip(t *testing.T) {
	reasons := []transport.CloseReason{
		transport.CloseReasonUnspecified,
		transport.CloseReasonNormal,
		transport.CloseReasonAuthRevoked,
		transport.CloseReasonAuthExpired,
		transport.CloseReasonEphemeralEnded,
		transport.CloseReasonHostDenied,
	}
	for _, reason := range reasons {
		frame := encodeSessionCloseFrame(reason)
		header, payload, err := decodeFrame(frame)
		if err != nil {
			t.Fatalf("decodeFrame(%s): %v", reason, err)
		}
		if header.kind != frameKindSessionClose || header.streamID != 0 {
			t.Fatalf("session close header = %+v", header)
		}
		got, err := decodeSessionClosePayload(payload)
		if err != nil {
			t.Fatalf("decodeSessionClosePayload(%s): %v", reason, err)
		}
		if got != reason {
			t.Fatalf("reason = %s, want %s", got, reason)
		}
	}
	if _, err := decodeSessionClosePayload(nil); !errors.Is(err, errMalformedFrame) {
		t.Fatalf("empty close reason error = %v", err)
	}
}

func TestResetPayloadRoundTrip(t *testing.T) {
	codes := []resetCode{resetCodeGeneric, resetCodeCanceled, resetCodeOverflow, resetCodeProtocol}
	for _, code := range codes {
		frame := encodeResetFrame(11, code)
		header, payload, err := decodeFrame(frame)
		if err != nil {
			t.Fatalf("decodeFrame(%s): %v", code, err)
		}
		if header.kind != frameKindReset || header.streamID != 11 {
			t.Fatalf("reset header = %+v", header)
		}
		got, err := decodeResetPayload(payload)
		if err != nil {
			t.Fatalf("decodeResetPayload(%s): %v", code, err)
		}
		if got != code {
			t.Fatalf("code = %d, want %d", got, code)
		}
	}
	if _, err := decodeResetPayload([]byte{1, 2}); !errors.Is(err, errMalformedFrame) {
		t.Fatalf("reset length error = %v", err)
	}
}
