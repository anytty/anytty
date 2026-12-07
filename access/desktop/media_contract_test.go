package desktop

// Phase 0B baseline: Annex-B H.264/H.265 complete access units, keyframe
// detection and the StreamVideo parser boundary. No PyroWave or new codec
// dependency is involved.

import (
	"bytes"
	"context"
	"fmt"
	"testing"

	sharedtransport "github.com/anytty/anytty/shared/transport"
)

func TestMediaContractContainsKeyframeForH264AndH265(t *testing.T) {
	start3 := []byte{0x00, 0x00, 0x01}
	start4 := []byte{0x00, 0x00, 0x00, 0x01}

	h264SPS := baselineAnnexBUnit(start4, 0x67, 0x64, 0x00, 0x1f)
	h264PPS := baselineAnnexBUnit(start3, 0x68, 0xee, 0x3c)
	h264IDR := baselineAnnexBUnit(start4, 0x65, 0x88, 0x84)
	h264P := baselineAnnexBUnit(start3, 0x41, 0x9a, 0x00)

	h265VPS := baselineAnnexBUnit(start4, 0x40, 0x01, 0x0c)
	h265SPS := baselineAnnexBUnit(start3, 0x42, 0x01, 0x01)
	h265PPS := baselineAnnexBUnit(start3, 0x44, 0x01, 0xc0)
	h265IDR19 := baselineAnnexBUnit(start4, 0x26, 0x01, 0xaf)
	h265P := baselineAnnexBUnit(start3, 0x02, 0x01, 0xd0)

	cases := []struct {
		name  string
		codec string
		unit  []byte
		want  bool
	}{
		{"h264 IDR four-byte start code", VideoCodecH264, h264IDR, true},
		{"h264 IDR three-byte start code", VideoCodecH264, baselineAnnexBUnit(start3, 0x65, 0x88, 0x84), true},
		{"h264 P frame", VideoCodecH264, h264P, false},
		{"h264 parameter sets only", VideoCodecH264, bytes.Join([][]byte{h264SPS, h264PPS}, nil), false},
		{"h264 IDR after parameter sets", VideoCodecH264, bytes.Join([][]byte{h264SPS, h264PPS, h264IDR}, nil), true},
		{"h264 empty", VideoCodecH264, nil, false},
		{"h264 alias", "avc1", h264IDR, true},
		{"h265 IDR_W_RADL", VideoCodecH265, h265IDR19, true},
		{"h265 IDR_N_LP", VideoCodecH265, baselineAnnexBUnit(start4, 0x28, 0x01, 0xaf), true},
		{"h265 CRA", VideoCodecH265, baselineAnnexBUnit(start3, 0x2a, 0x01, 0xaf), true},
		{"h265 BLA", VideoCodecH265, baselineAnnexBUnit(start3, 0x20, 0x01, 0xaf), true},
		{"h265 P frame", VideoCodecH265, h265P, false},
		{"h265 parameter sets only", VideoCodecH265, bytes.Join([][]byte{h265VPS, h265SPS, h265PPS}, nil), false},
		{"h265 IDR after parameter sets", VideoCodecH265, bytes.Join([][]byte{h265VPS, h265SPS, h265PPS, h265IDR19}, nil), true},
		{"h265 empty", VideoCodecH265, nil, false},
		{"h265 alias", "video/HEVC", h265IDR19, true},
		{"h265 IDR is not an h264 keyframe", VideoCodecH264, h265IDR19, false},
		{"h264 IDR is not an h265 keyframe", VideoCodecH265, h264IDR, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ContainsKeyframe(tc.codec, tc.unit); got != tc.want {
				t.Fatalf("ContainsKeyframe(%q, %x) = %t, want %t", tc.codec, tc.unit, got, tc.want)
			}
		})
	}
}

func TestMediaContractAnnexBParserPreservesCompleteFrames(t *testing.T) {
	for _, tc := range baselineMediaStreams() {
		t.Run(tc.name, func(t *testing.T) {
			for _, chunkSize := range []int{1, 2, 3, 7, 32, len(tc.stream)} {
				t.Run(fmt.Sprintf("chunk_%d", chunkSize), func(t *testing.T) {
					units := baselineParseAnnexB(tc.codec, tc.stream, chunkSize)
					baselineAssertAccessUnits(t, tc.codec, units, tc.wantTypes, tc.wantKeyframes)
				})
			}
		})
	}
}

func TestMediaContractStreamVideoWritesCompleteAccessUnits(t *testing.T) {
	for _, tc := range baselineMediaStreams() {
		t.Run(tc.name, func(t *testing.T) {
			writer := &baselineVideoWriter{}
			if err := StreamVideo(context.Background(), bytes.NewReader(tc.stream), writer, 30, tc.codec); err != nil {
				t.Fatalf("StreamVideo: %v", err)
			}
			parsed := baselineParseAnnexB(tc.codec, tc.stream, len(tc.stream))
			if len(writer.samples) != len(parsed) {
				t.Fatalf("wrote %d samples, parser found %d access units", len(writer.samples), len(parsed))
			}
			for index := range parsed {
				if !bytes.Equal(writer.samples[index], parsed[index]) {
					t.Fatalf("sample %d is not the complete parsed access unit", index)
				}
			}
			baselineAssertAccessUnits(t, tc.codec, writer.samples, tc.wantTypes, tc.wantKeyframes)
		})
	}
}

type baselineMediaStream struct {
	name          string
	codec         string
	stream        []byte
	wantTypes     [][]byte
	wantKeyframes []bool
}

func baselineMediaStreams() []baselineMediaStream {
	start3 := []byte{0x00, 0x00, 0x01}
	start4 := []byte{0x00, 0x00, 0x00, 0x01}

	h264SPS := baselineAnnexBUnit(start4, 0x67, 0x64, 0x00, 0x1f)
	h264PPS := baselineAnnexBUnit(start3, 0x68, 0xee, 0x3c)
	h264IDR := baselineAnnexBUnit(start4, 0x65, 0x88, 0x84, 0x01)
	h264P1 := baselineAnnexBUnit(start3, 0x41, 0x9a, 0x00, 0x11)
	h264P2 := baselineAnnexBUnit(start4, 0x41, 0x9b, 0x01, 0x22)
	h264Stream := bytes.Join([][]byte{
		h264SPS, h264PPS, h264IDR,
		h264SPS, h264PPS, h264P1,
		h264SPS, h264PPS, h264P2,
	}, nil)

	h265VPS := baselineAnnexBUnit(start4, 0x40, 0x01, 0x0c)
	h265SPS := baselineAnnexBUnit(start3, 0x42, 0x01, 0x01)
	h265PPS := baselineAnnexBUnit(start3, 0x44, 0x01, 0xc0)
	h265IDR := baselineAnnexBUnit(start4, 0x26, 0x01, 0xaf, 0x08)
	h265P1 := baselineAnnexBUnit(start3, 0x02, 0x01, 0xd0, 0x09)
	h265P2 := baselineAnnexBUnit(start4, 0x02, 0x01, 0xe0, 0x0a)
	h265Stream := bytes.Join([][]byte{
		h265VPS, h265SPS, h265PPS, h265IDR,
		h265VPS, h265SPS, h265PPS, h265P1,
		h265VPS, h265SPS, h265PPS, h265P2,
	}, nil)

	return []baselineMediaStream{
		{
			name:          "h264",
			codec:         VideoCodecH264,
			stream:        h264Stream,
			wantTypes:     [][]byte{{7, 8, 5}, {7, 8, 1}, {7, 8, 1}},
			wantKeyframes: []bool{true, false, false},
		},
		{
			name:          "h265",
			codec:         VideoCodecH265,
			stream:        h265Stream,
			wantTypes:     [][]byte{{32, 33, 34, 19}, {32, 33, 34, 1}, {32, 33, 34, 1}},
			wantKeyframes: []bool{true, false, false},
		},
	}
}

func baselineAnnexBUnit(startCode []byte, nal ...byte) []byte {
	unit := make([]byte, 0, len(startCode)+len(nal))
	unit = append(unit, startCode...)
	unit = append(unit, nal...)
	return unit
}

func baselineParseAnnexB(codec string, stream []byte, chunkSize int) [][]byte {
	parser := newAnnexBParser(codec)
	units := make([][]byte, 0, 4)
	for offset := 0; offset < len(stream); offset += chunkSize {
		end := min(offset+chunkSize, len(stream))
		units = append(units, parser.push(stream[offset:end])...)
	}
	if tail := parser.flush(); len(tail) > 0 {
		units = append(units, tail)
	}
	return units
}

func baselineAssertAccessUnits(t *testing.T, codec string, units [][]byte, wantTypes [][]byte, wantKeyframes []bool) {
	t.Helper()
	if len(units) != len(wantTypes) {
		t.Fatalf("access units = %d, want %d", len(units), len(wantTypes))
	}
	for index, unit := range units {
		if !bytes.Contains(unit, []byte{0x00, 0x00, 0x01}) {
			t.Fatalf("unit %d has no Annex-B start code: %x", index, unit)
		}
		if got := baselineAnnexBNALTypes(codec, unit); !bytes.Equal(got, wantTypes[index]) {
			t.Fatalf("unit %d NAL types = %v, want %v", index, got, wantTypes[index])
		}
		if got := ContainsKeyframe(codec, unit); got != wantKeyframes[index] {
			t.Fatalf("unit %d ContainsKeyframe = %t, want %t", index, got, wantKeyframes[index])
		}
	}
}

func baselineAnnexBNALTypes(codec string, unit []byte) []byte {
	types := make([]byte, 0, 4)
	for offset := 0; offset < len(unit); {
		index := bytes.Index(unit[offset:], []byte{0x00, 0x00, 0x01})
		if index < 0 {
			break
		}
		nal := offset + index + 3
		if nal >= len(unit) {
			break
		}
		if NormalizeVideoCodec(codec) == VideoCodecH265 {
			types = append(types, (unit[nal]>>1)&0x3f)
		} else {
			types = append(types, unit[nal]&0x1f)
		}
		offset = nal + 1
	}
	return types
}

type baselineVideoWriter struct {
	samples [][]byte
}

func (*baselineVideoWriter) WaitReady(context.Context) error { return nil }

func (writer *baselineVideoWriter) SendFrame(_ context.Context, frame sharedtransport.MediaFrame) error {
	writer.samples = append(writer.samples, append([]byte(nil), frame.Data...))
	return nil
}

func (*baselineVideoWriter) SendInput([]byte) error { return nil }
