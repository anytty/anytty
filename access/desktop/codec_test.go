package desktop

import "testing"

func TestSelectVideoCodec(t *testing.T) {
	tests := []struct {
		name      string
		supported []string
		requested []string
		want      string
	}{
		{
			name:      "legacy client gets h264",
			supported: []string{VideoCodecH265, VideoCodecH264},
			want:      VideoCodecH264,
		},
		{
			name:      "auto client prefers h265",
			supported: []string{VideoCodecH265, VideoCodecH264},
			requested: []string{"hevc", "h264"},
			want:      VideoCodecH265,
		},
		{
			name:      "client without h265 falls back",
			supported: []string{VideoCodecH265, VideoCodecH264},
			requested: []string{"h264"},
			want:      VideoCodecH264,
		},
		{
			name:      "endpoint without h265 falls back",
			supported: []string{VideoCodecH264},
			requested: []string{"h265", "h264"},
			want:      VideoCodecH264,
		},
		{
			name:      "preference order is honored",
			supported: []string{VideoCodecH265, VideoCodecH264},
			requested: []string{"h264", "h265"},
			want:      VideoCodecH264,
		},
		{
			name:      "unknown only falls back to h264",
			supported: []string{VideoCodecH265, VideoCodecH264},
			requested: []string{"av1"},
			want:      VideoCodecH264,
		},
		{
			name:      "no supported codec",
			supported: []string{"av1"},
			requested: []string{"h265"},
			want:      "",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := SelectVideoCodec(test.supported, test.requested); got != test.want {
				t.Fatalf("SelectVideoCodec(%v, %v) = %q, want %q", test.supported, test.requested, got, test.want)
			}
		})
	}
}

func TestNormalizeVideoCodec(t *testing.T) {
	for _, value := range []string{"h265", "H.265", "hevc", "hvc1", "video/H265"} {
		if got := NormalizeVideoCodec(value); got != VideoCodecH265 {
			t.Fatalf("NormalizeVideoCodec(%q) = %q", value, got)
		}
	}
	for _, value := range []string{"h264", "AVC", "avc1", "video/H264"} {
		if got := NormalizeVideoCodec(value); got != VideoCodecH264 {
			t.Fatalf("NormalizeVideoCodec(%q) = %q", value, got)
		}
	}
	if got := NormalizeVideoCodec("av1"); got != "" {
		t.Fatalf("NormalizeVideoCodec(av1) = %q", got)
	}
}
