package webrtc

import (
	"io"
	"log/slog"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/rtp"
	pion "github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
)

type syntheticPacketSchedule struct {
	start time.Time
	mu    sync.Mutex
	times []time.Duration
	want  int
	done  chan struct{}
}

func newSyntheticPacketSchedule(want int) *syntheticPacketSchedule {
	return &syntheticPacketSchedule{
		start: time.Now(),
		want:  want,
		done:  make(chan struct{}),
	}
}

func (s *syntheticPacketSchedule) Write(
	header *rtp.Header,
	payload []byte,
	_ interceptor.Attributes,
) (int, error) {
	s.mu.Lock()
	s.times = append(s.times, time.Since(s.start))
	reached := len(s.times) == s.want
	s.mu.Unlock()
	if reached {
		close(s.done)
	}
	return header.MarshalSize() + len(payload), nil
}

func (s *syntheticPacketSchedule) wait(t *testing.T, timeout time.Duration) []time.Duration {
	t.Helper()
	select {
	case <-s.done:
	case <-time.After(timeout):
		s.mu.Lock()
		got := len(s.times)
		s.mu.Unlock()
		t.Fatalf("synthetic loopback pacer delivered %d/%d packets before timeout", got, s.want)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]time.Duration(nil), s.times...)
}

func writeSyntheticBurst(
	t *testing.T,
	writer interceptor.RTPWriter,
	count, payloadBytes int,
) {
	t.Helper()
	payload := make([]byte, payloadBytes)
	for index := 0; index < count; index++ {
		header := &rtp.Header{
			Version:        2,
			PayloadType:    96,
			SequenceNumber: uint16(index),
			Timestamp:      uint32(index * 3000),
			SSRC:           77,
			Marker:         index == count-1,
		}
		if _, err := writer.Write(header, payload, nil); err != nil {
			t.Fatalf("synthetic write %d: %v", index, err)
		}
	}
}

func maxPacketsInWindow(times []time.Duration, window time.Duration) int {
	if len(times) == 0 {
		return 0
	}
	sorted := append([]time.Duration(nil), times...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	maximum, left := 0, 0
	for right := range sorted {
		for sorted[right]-sorted[left] >= window {
			left++
		}
		if count := right - left + 1; count > maximum {
			maximum = count
		}
	}
	return maximum
}

func TestPacingReducesSyntheticKeyframeBurstiness(t *testing.T) {
	const (
		packets = 240
		size    = 1200
	)
	raw := newSyntheticPacketSchedule(packets)
	writeSyntheticBurst(t, raw, packets, size)
	rawTimes := raw.wait(t, time.Second)

	factory := newBoundedPacingFactory(8_000_000, nil)
	pacedInterceptor, err := factory.NewInterceptor("synthetic-pacing")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pacedInterceptor.Close() })
	pacedSchedule := newSyntheticPacketSchedule(packets)
	pacedWriter := pacedInterceptor.BindLocalStream(&interceptor.StreamInfo{
		SSRC:     77,
		MimeType: "video/H264",
	}, pacedSchedule)
	writeSyntheticBurst(t, pacedWriter, packets, size)
	pacedTimes := pacedSchedule.wait(t, 5*time.Second)

	rawBurst := maxPacketsInWindow(rawTimes, 10*time.Millisecond)
	pacedBurst := maxPacketsInWindow(pacedTimes, 10*time.Millisecond)
	t.Logf(
		"source=synthetic loopback keyframe=%d packets (%d bytes) max_packets_per_10ms raw=%d paced=%d",
		packets, packets*size, rawBurst, pacedBurst,
	)
	if rawBurst < packets/2 {
		t.Fatalf("unpaced synthetic burst was not bursty: %d/%d packets in 10ms", rawBurst, packets)
	}
	if pacedBurst*3 > rawBurst {
		t.Fatalf("pacing did not reduce synthetic burstiness: raw=%d paced=%d", rawBurst, pacedBurst)
	}
}

func TestPacingScheduleTracksEightAndThirtyMbps(t *testing.T) {
	const (
		packets = 180
		size    = 1200
	)
	measure := func(rate int) time.Duration {
		factory := newBoundedPacingFactory(rate, nil)
		interceptorInstance, err := factory.NewInterceptor("synthetic-rate")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = interceptorInstance.Close() })
		schedule := newSyntheticPacketSchedule(packets)
		writer := interceptorInstance.BindLocalStream(&interceptor.StreamInfo{SSRC: 77}, schedule)
		started := time.Now()
		writeSyntheticBurst(t, writer, packets, size)
		schedule.wait(t, 5*time.Second)
		return time.Since(started)
	}

	slow := measure(8_000_000)
	fast := measure(30_000_000)
	t.Logf(
		"source=synthetic loopback keyframe=%d packets (%d bytes) schedule_8mbps=%s schedule_30mbps=%s",
		packets, packets*size, slow, fast,
	)
	if slow < 120*time.Millisecond {
		t.Fatalf("8 Mbps synthetic schedule was not rate limited: %s", slow)
	}
	if fast > 220*time.Millisecond {
		t.Fatalf("30 Mbps synthetic schedule was unexpectedly slow: %s", fast)
	}
	if fast*2 >= slow {
		t.Fatalf("8 Mbps and 30 Mbps synthetic schedules did not separate: 8=%s 30=%s", slow, fast)
	}
}

func TestBoundedPacingAdmissionStaysUnderLimit(t *testing.T) {
	const (
		rate    = 4_000_000
		packets = 80
		size    = 1200
	)
	factory := newBoundedPacingFactory(rate, nil)
	interceptorInstance, err := factory.NewInterceptor("synthetic-bounded")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = interceptorInstance.Close() })
	schedule := newSyntheticPacketSchedule(packets)
	writer := interceptorInstance.BindLocalStream(&interceptor.StreamInfo{SSRC: 77}, schedule)
	limit := pacingInFlightLimit(rate)
	for index := 0; index < packets; index++ {
		header := &rtp.Header{Version: 2, SequenceNumber: uint16(index), SSRC: 77}
		if _, err := writer.Write(header, make([]byte, size), nil); err != nil {
			t.Fatalf("synthetic bounded write %d: %v", index, err)
		}
		if inFlight := factory.inFlight("synthetic-bounded"); inFlight > limit+size {
			t.Fatalf("synthetic pacer queue exceeded bound: in_flight=%d limit=%d", inFlight, limit)
		}
	}
	schedule.wait(t, 5*time.Second)
	t.Logf("source=synthetic loopback in_flight_limit_bytes=%d", limit)
}

func TestDesktopOfferAdvertisesTransportCC(t *testing.T) {
	peer, err := NewDesktopPeerConnection(pion.Configuration{}, DesktopPeerOptions{
		Logger: testLogger(),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = peer.Close() }()

	track, err := pion.NewTrackLocalStaticSample(
		pion.RTPCodecCapability{MimeType: pion.MimeTypeH264},
		"transport-cc-test",
		"synthetic",
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := peer.AddTrack(track); err != nil {
		t.Fatal(err)
	}
	offer, err := peer.CreateOffer(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(offer.SDP, "transport-cc") {
		t.Fatal("desktop offer does not advertise transport-cc")
	}
	if !transportCCExtensionPattern.MatchString(offer.SDP) {
		t.Fatalf("desktop offer has no transport-cc extmap:\n%s", offer.SDP)
	}
}

var transportCCExtensionPattern = regexp.MustCompile(`(?m)^a=extmap:(\d+) [^\r\n]*transport-(?:wide-)?cc`)

func TestSyntheticLoopbackTWCCFeedbackAndHeaderExtension(t *testing.T) {
	logger := testLogger()
	feedback := make(chan SenderCongestionSnapshot, 8)
	host, err := NewDesktopPeerConnection(pion.Configuration{}, DesktopPeerOptions{
		Logger:            logger,
		InitialBitrateBPS: 8_000_000,
		OnCongestionControl: func(snapshot SenderCongestionSnapshot) {
			if snapshot.TWCCFeedback {
				select {
				case feedback <- snapshot:
				default:
				}
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = host.Close() }()
	client, err := NewPeerConnection(pion.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()

	track, err := pion.NewTrackLocalStaticSample(
		pion.RTPCodecCapability{MimeType: pion.MimeTypeH264},
		"synthetic-video",
		"synthetic",
	)
	if err != nil {
		t.Fatal(err)
	}
	sender, err := host.AddTrack(track)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			if _, _, err := sender.ReadRTCP(); err != nil {
				return
			}
		}
	}()

	received := make(chan uint8, 256)
	client.OnTrack(func(remote *pion.TrackRemote, _ *pion.RTPReceiver) {
		for {
			packet, _, err := remote.ReadRTP()
			if err != nil {
				return
			}
			for _, extensionID := range packet.Header.GetExtensionIDs() {
				if payload := packet.Header.GetExtension(extensionID); len(payload) >= 2 {
					received <- extensionID
					break
				}
			}
		}
	})

	offer, err := host.CreateOffer(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := host.SetLocalDescription(offer); err != nil {
		t.Fatal(err)
	}
	waitGathering(t, host)
	localOffer := host.LocalDescription()
	if localOffer == nil {
		t.Fatal("host has no local offer")
	}
	if err := client.SetRemoteDescription(*localOffer); err != nil {
		t.Fatal(err)
	}
	answer, err := client.CreateAnswer(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.SetLocalDescription(answer); err != nil {
		t.Fatal(err)
	}
	waitGathering(t, client)
	localAnswer := client.LocalDescription()
	if localAnswer == nil {
		t.Fatal("client has no local answer")
	}
	if err := host.SetRemoteDescription(*localAnswer); err != nil {
		t.Fatal(err)
	}
	waitConnected(t, host)
	waitConnected(t, client)

	writeDone := make(chan struct{})
	go func() {
		defer close(writeDone)
		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()
		payload := make([]byte, 900)
		payload[0], payload[1], payload[2], payload[3] = 0, 0, 0, 1
		payload[4] = 0x65
		for index := 0; index < 150; index++ {
			if err := track.WriteSample(media.Sample{
				Data:     append([]byte(nil), payload...),
				Duration: 33 * time.Millisecond,
			}); err != nil {
				return
			}
			<-ticker.C
		}
	}()

	select {
	case extensionID := <-received:
		t.Logf("source=synthetic loopback received transport-cc extension id=%d", extensionID)
	case <-time.After(5 * time.Second):
		t.Fatal("synthetic loopback client received no RTP header extension")
	}
	select {
	case snapshot := <-feedback:
		if snapshot.TWCCReports == 0 || snapshot.TWCCAckedPackets == 0 {
			t.Fatalf("synthetic TWCC snapshot was empty: %+v", snapshot)
		}
		t.Logf(
			"source=synthetic loopback twcc_reports=%d acked_packets=%d target_bps=%d pacing_bps=%d",
			snapshot.TWCCReports, snapshot.TWCCAckedPackets, snapshot.TargetBitrateBPS, snapshot.PacingRateBPS,
		)
	case <-time.After(6 * time.Second):
		t.Fatal("synthetic loopback host observed no TWCC feedback")
	}
	<-writeDone
}

func waitGathering(t *testing.T, peer *pion.PeerConnection) {
	t.Helper()
	select {
	case <-pion.GatheringCompletePromise(peer):
	case <-time.After(10 * time.Second):
		t.Fatal("synthetic loopback ICE gathering timed out")
	}
}

func waitConnected(t *testing.T, peer *pion.PeerConnection) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		state := peer.ConnectionState()
		if state == pion.PeerConnectionStateConnected {
			return
		}
		if state == pion.PeerConnectionStateFailed || state == pion.PeerConnectionStateClosed {
			t.Fatalf("synthetic loopback peer state = %s", state)
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("synthetic loopback peer did not connect, state=%s", peer.ConnectionState())
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestSenderTargetBitrateHonorsConfiguredFloor(t *testing.T) {
	var got int
	sender, err := newSenderControl(DesktopPeerOptions{
		InitialBitrateBPS: 8_000_000,
		MinBitrateBPS:     4_000_000,
		MaxBitrateBPS:     12_000_000,
		OnTargetBitrate:   func(rate int) { got = rate },
	})
	if err != nil {
		t.Fatal(err)
	}
	sender.onTargetBitrate("synthetic", 500_000)
	if got != 4_000_000 {
		t.Fatalf("clamped target = %d, want 4000000", got)
	}
	sender.onTargetBitrate("synthetic", 20_000_000)
	if got != 12_000_000 {
		t.Fatalf("clamped max target = %d, want 12000000", got)
	}
}
