package desktop

import (
	"bytes"
	"context"
	"runtime"
	"strings"
	"testing"
)

func TestAnnexBParserGroupsAccessUnitsAcrossChunks(t *testing.T) {
	sps := []byte{0x00, 0x00, 0x00, 0x01, 0x67, 0x64, 0x00, 0x1f}
	pps := []byte{0x00, 0x00, 0x01, 0x68, 0xee, 0x3c}
	idr := []byte{0x00, 0x00, 0x01, 0x65, 0x88, 0x84}
	pframe := []byte{0x00, 0x00, 0x01, 0x41, 0x9a, 0x00}
	stream := bytes.Join([][]byte{sps, pps, idr, pframe}, nil)

	parser := newAnnexBParser(VideoCodecH264)
	var units [][]byte
	for _, b := range stream {
		units = append(units, parser.push([]byte{b})...)
	}

	if len(units) != 1 {
		t.Fatalf("completed access units = %d, want 1", len(units))
	}
	first := units[0]
	for _, want := range [][]byte{
		{0x67, 0x64, 0x00, 0x1f},
		{0x68, 0xee, 0x3c},
		{0x65, 0x88, 0x84},
	} {
		if !bytes.Contains(first, want) {
			t.Fatalf("first access unit is missing %x", want)
		}
	}

	tail := parser.flush()
	if !bytes.Contains(tail, []byte{0x41, 0x9a, 0x00}) {
		t.Fatalf("tail is missing the P frame: %x", tail)
	}
	if bytes.Contains(tail, []byte{0x65, 0x88, 0x84}) {
		t.Fatal("tail accidentally contains the previous IDR frame")
	}
}

func TestTestPatternCommandUsesHardwareEncoderOnDarwin(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("VideoToolbox test-pattern selection is macOS-specific")
	}
	cmd := TestPatternCommand(640, 360, 30)
	if !strings.Contains(strings.Join(cmd.Args, " "), "h264_videotoolbox") {
		t.Fatalf("test pattern command does not use VideoToolbox: %v", cmd.Args)
	}
}

func TestAnnexBParserKeepsParameterSetsWithFollowingFrame(t *testing.T) {
	start := []byte{0, 0, 0, 1}
	sps := append(append([]byte{}, start...), 0x67, 0x64, 0x00, 0x20, 0xac)
	pps := append(append([]byte{}, start...), 0x68, 0xee, 0x3c, 0xb0)
	idr := append(append([]byte{}, start...), 0x65, 0x88, 0x84)
	pframe := append(append([]byte{}, start...), 0x41, 0x9a, 0x20)
	stream := bytes.Join([][]byte{
		sps, pps, idr,
		sps, pps, pframe,
		sps, pps, pframe,
	}, nil)

	parser := newAnnexBParser(VideoCodecH264)
	units := parser.push(stream)
	if tail := parser.flush(); len(tail) > 0 {
		units = append(units, tail)
	}
	if len(units) != 3 {
		t.Fatalf("access units = %d, want 3", len(units))
	}
	wantTypes := [][]byte{{7, 8, 5}, {7, 8, 1}, {7, 8, 1}}
	for index, unit := range units {
		var types []byte
		for _, nal := range bytes.Split(unit, []byte{0, 0, 1}) {
			if len(nal) == 0 {
				continue
			}
			types = append(types, nal[0]&0x1f)
		}
		// bytes.Split treats the four-byte start code as a leading zero byte
		// followed by a three-byte separator; ignore the zero prefix.
		filtered := types[:0]
		for _, typ := range types {
			if typ != 0 {
				filtered = append(filtered, typ)
			}
		}
		if !bytes.Equal(filtered, wantTypes[index]) {
			t.Fatalf("unit %d NAL types = %v, want %v", index, filtered, wantTypes[index])
		}
		// The parser normalizes four-byte start codes to three bytes; keep the
		// payload comparison independent of that leading zero.
		if !bytes.Contains(unit, sps[1:]) || !bytes.Contains(unit, pps[1:]) {
			t.Fatalf("unit %d is missing SPS/PPS", index)
		}
	}
}

func TestFramedStreamEmitsEachAccessUnitImmediately(t *testing.T) {
	frames := [][]byte{
		{0, 0, 0, 1, 0x67, 0x64, 0, 0, 0, 1, 0x68, 0xee, 0, 0, 0, 1, 0x65, 0x88},
		{0, 0, 0, 1, 0x41, 0x9a},
		{0, 0, 0, 1, 0x41, 0x9b, 0x02},
	}
	var stream bytes.Buffer
	stream.WriteString(framedStreamMagic)
	for _, frame := range frames {
		var length [4]byte
		length[0] = byte(len(frame) >> 24)
		length[1] = byte(len(frame) >> 16)
		length[2] = byte(len(frame) >> 8)
		length[3] = byte(len(frame))
		stream.Write(length[:])
		stream.Write(frame)
	}

	var got [][]byte
	framed := bytes.NewReader(stream.Bytes()[len(framedStreamMagic):])
	if err := readFramedAccessUnits(context.Background(), framed, func(unit []byte) error {
		got = append(got, append([]byte(nil), unit...))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(got) != len(frames) {
		t.Fatalf("framed access units = %d, want %d", len(got), len(frames))
	}
	for index := range frames {
		if !bytes.Equal(got[index], frames[index]) {
			t.Fatalf("framed unit %d changed", index)
		}
	}
}
