package server

import (
	"context"
	"testing"

	"github.com/anytty/anytty/access/desktop"
	"github.com/anytty/anytty/proto/access/apipb"
	sharedtransport "github.com/anytty/anytty/shared/transport"
)

type bitrateHintTransportSession struct {
	sharedtransport.Session
	initialCapBPS int64
	maxCapBPS     int64
}

func (s *bitrateHintTransportSession) InitialBitrateCapBPS() int64 { return s.initialCapBPS }
func (s *bitrateHintTransportSession) MaxBitrateCapBPS() int64     { return s.maxCapBPS }

var _ sharedtransport.BitrateCapHint = (*bitrateHintTransportSession)(nil)

type recordingDesktopService struct {
	lastReq desktop.OpenRequest
	initBPS int64
}

func (s *recordingDesktopService) Open(_ context.Context, req desktop.OpenRequest, _ desktop.MediaSink) (desktop.EndpointSession, desktop.OpenResult, error) {
	s.lastReq = req
	return &recordingDesktopSession{done: make(chan struct{}), initBPS: s.initBPS}, desktop.OpenResult{
		Width:  req.Width,
		Height: req.Height,
		Codec:  "h265",
	}, nil
}

type recordingDesktopSession struct {
	done    chan struct{}
	initBPS int64
}

func (*recordingDesktopSession) Start(context.Context) error { return nil }
func (*recordingDesktopSession) SetViewOnly(bool) error      { return nil }
func (s *recordingDesktopSession) Done() <-chan struct{}     { return s.done }
func (s *recordingDesktopSession) Close() error              { return nil }
func (s *recordingDesktopSession) InitialBitrateBPS() int64  { return s.initBPS }

type recordingSeederMedia struct {
	quicTestFallbackMedia
	seededBPS int64
}

func (m *recordingSeederMedia) SeedTargetBitrate(bps int64) { m.seededBPS = bps }

func TestOpenDesktopAndSeedMediaBitrateRespectBitrateCapHint(t *testing.T) {
	svc := &recordingDesktopService{initBPS: 16_000_000}
	sessCtx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sess := &session{
		transportSession: &bitrateHintTransportSession{
			initialCapBPS: 5_000_000,
			maxCapBPS:     20_000_000,
		},
		sessionCtx:     sessCtx,
		sessionCancel:  cancel,
		channels:       make(map[uint16]*streamBinding),
		tokens:         make(map[string]*streamBinding),
		retired:        make(map[uint16]struct{}),
		resourceNotify: make(chan struct{}),
	}

	cmd := &apipb.CommandEnvelope{
		Command: &apipb.CommandEnvelope_DesktopSessionOpen{
			DesktopSessionOpen: &apipb.DesktopSessionOpenCommand{
				Width:       2560,
				Height:      1600,
				Fps:         60,
				BitrateKbps: 50000,
				Codecs:      []string{"h265", "h264"},
			},
		},
	}

	res, err := sess.openDesktop(sessCtx, svc, cmd, cmd.GetDesktopSessionOpen())
	if err != nil {
		t.Fatalf("openDesktop: %v", err)
	}
	if res == nil || res.GetDesktopSessionOpen() == nil {
		t.Fatal("missing DesktopSessionOpenResult")
	}

	if svc.lastReq.BitrateKbps != 20000 {
		t.Fatalf("OpenRequest.BitrateKbps = %d, want capped ceiling 20000", svc.lastReq.BitrateKbps)
	}
	if svc.lastReq.MaxBitrateKbps != 20000 {
		t.Fatalf("OpenRequest.MaxBitrateKbps = %d, want 20000", svc.lastReq.MaxBitrateKbps)
	}
	if svc.lastReq.InitialBitrateKbps != 5000 {
		t.Fatalf("OpenRequest.InitialBitrateKbps = %d, want 5000", svc.lastReq.InitialBitrateKbps)
	}

	// Verify seedMediaBitrate also enforces InitialBitrateCapBPS even if the
	// underlying EndpointSession reports a higher 16 Mbps initial bitrate.
	_, resource, err := sess.desktopBinding(res.GetDesktopSessionOpen().GetResource().GetOpaqueToken())
	if err != nil {
		t.Fatalf("desktopBinding: %v", err)
	}
	media := &recordingSeederMedia{}
	resource.seedMediaBitrate(media)
	if media.seededBPS != 5_000_000 {
		t.Fatalf("seeded media bitrate = %d bps, want capped 5_000_000", media.seededBPS)
	}
}
