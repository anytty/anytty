package webrtc

import (
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/interceptor/pkg/cc"
	"github.com/pion/interceptor/pkg/gcc"
	"github.com/pion/interceptor/pkg/pacing"
	"github.com/pion/rtcp"
	"github.com/pion/rtp"
)

const (
	defaultSenderBitrateBPS = 8_000_000
	defaultSenderMinBPS     = 2_000_000
	defaultSenderMaxBPS     = 100_000_000

	// Keep the pacer backlog bounded to roughly two to three 30 fps frames at
	// the current target. The pacer itself still smooths bursts at a 2 ms
	// interval; this admission bound prevents a rate drop from leaving a
	// multi-second queue behind. A single oversized packet is always admitted
	// when the queue is empty so a keyframe cannot deadlock the writer.
	pacingQueueDelay  = 80 * time.Millisecond
	minPacingInFlight = 12 << 10
	maxPacingInFlight = 1 << 20
	pacingInterval    = 2 * time.Millisecond

	senderStatsInterval = 2 * time.Second
)

var errBoundedPacerClosed = errors.New("webrtc: bounded pacer is closed")

// DesktopPeerOptions configures the optional sender-side congestion control
// used by the desktop host video path. The zero value enables GCC with an
// 8 Mbps initial target.
type DesktopPeerOptions struct {
	// Logger owns Pion and congestion-control diagnostics. Nil is intentionally
	// silent for Pion internals and uses slog.Default for periodic GCC stats.
	Logger *slog.Logger
	// InitialBitrateBPS seeds both GCC and the pacer. It should normally match
	// the capture encoder's requested bitrate.
	InitialBitrateBPS int
	// MinBitrateBPS/MaxBitrateBPS bound the GCC estimate.
	MinBitrateBPS int
	MaxBitrateBPS int
	// OnTargetBitrate is called whenever GCC changes its estimate. The value is
	// bits per second and is safe to use for encoder adaptation.
	OnTargetBitrate func(bitrateBPS int)
	// OnCongestionControl receives a periodic, already-measured snapshot. It is
	// intended for tests and diagnostics; it must not block.
	OnCongestionControl func(SenderCongestionSnapshot)
}

// SenderCongestionSnapshot is a synthetic/local diagnostic view of the sender
// controller. It is not a real-device network measurement.
type SenderCongestionSnapshot struct {
	PeerID              string
	TargetBitrateBPS    int
	PacingRateBPS       int
	PacingInFlightBytes int64
	TWCCReports         uint64
	TWCCAckedPackets    uint64
	TWCCFeedback        bool
	TWCCFeedbackAge     time.Duration
}

type senderControl struct {
	opts        DesktopPeerOptions
	initialRate int
	ccFactory   *cc.InterceptorFactory
	pacing      *boundedPacingFactory

	mu         sync.Mutex
	estimators map[string]*recordingEstimator
}

func newSenderControl(opts DesktopPeerOptions) (*senderControl, error) {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.InitialBitrateBPS <= 0 {
		opts.InitialBitrateBPS = defaultSenderBitrateBPS
	}
	if opts.MinBitrateBPS <= 0 {
		// Low-motion desktop content reports a very small received rate even
		// when the path is healthy. A 2 Mbps-floor estimate would therefore
		// collapse on every delay sample. Keep a profile-relative floor while
		// still allowing real down-adaptation on a poor link. The cap must stay
		// high enough that a 2560-wide IDR (roughly 250 KB) clears the pacer in
		// well under the receiver's 200 ms sample-builder stall window.
		opts.MinBitrateBPS = opts.InitialBitrateBPS / 2
		if opts.MinBitrateBPS < defaultSenderMinBPS {
			opts.MinBitrateBPS = defaultSenderMinBPS
		}
		if opts.MinBitrateBPS > defaultSenderMaxBPS/2 {
			opts.MinBitrateBPS = defaultSenderMaxBPS / 2
		}
	}
	if opts.MaxBitrateBPS <= 0 {
		// The encoder cannot produce more than the selected profile. Probing
		// far above it only makes GCC overshoot and collapse on Wi-Fi.
		opts.MaxBitrateBPS = opts.InitialBitrateBPS * 3 / 2
		if opts.MaxBitrateBPS < opts.InitialBitrateBPS {
			opts.MaxBitrateBPS = opts.InitialBitrateBPS
		}
		if opts.MaxBitrateBPS > defaultSenderMaxBPS {
			opts.MaxBitrateBPS = defaultSenderMaxBPS
		}
	}
	if opts.MinBitrateBPS > opts.InitialBitrateBPS {
		opts.MinBitrateBPS = opts.InitialBitrateBPS
	}
	if opts.MaxBitrateBPS < opts.InitialBitrateBPS {
		opts.MaxBitrateBPS = opts.InitialBitrateBPS
	}

	control := &senderControl{
		opts:        opts,
		initialRate: opts.InitialBitrateBPS,
		estimators:  make(map[string]*recordingEstimator),
	}

	bweFactory := func() (cc.BandwidthEstimator, error) {
		bwe, err := gcc.NewSendSideBWE(
			gcc.SendSideBWEInitialBitrate(opts.InitialBitrateBPS),
			gcc.SendSideBWEMinBitrate(opts.MinBitrateBPS),
			gcc.SendSideBWEMaxBitrate(opts.MaxBitrateBPS),
			// The pacing interceptor below owns the send schedule. Using a no-op
			// pacer here avoids two independent queues and their added latency.
			gcc.SendSideBWEPacer(gcc.NewNoOpPacer()),
			gcc.WithLoggerFactory(NewLoggerFactory(opts.Logger)),
		)
		if err != nil {
			return nil, err
		}
		return newRecordingEstimator(bwe), nil
	}
	ccFactory, err := cc.NewInterceptor(bweFactory)
	if err != nil {
		return nil, err
	}
	ccFactory.OnNewPeerConnection(control.onNewPeerConnection)
	control.ccFactory = ccFactory
	control.pacing = newBoundedPacingFactory(opts.InitialBitrateBPS, opts.Logger)
	return control, nil
}

func (c *senderControl) addCongestionControl(registry *interceptor.Registry) {
	registry.Add(c.ccFactory)
}

func (c *senderControl) addPacing(registry *interceptor.Registry) {
	registry.Add(c.pacing)
}

func (c *senderControl) onNewPeerConnection(id string, estimator cc.BandwidthEstimator) {
	recording, ok := estimator.(*recordingEstimator)
	if !ok {
		return
	}
	c.mu.Lock()
	c.estimators[id] = recording
	c.mu.Unlock()

	// The CC callback is created before the pacing interceptor for this peer.
	// The pacer already starts at InitialBitrateBPS; a no-op SetRate here is
	// harmless and later feedback updates use the exact same peer id.
	c.pacing.SetRate(id, c.initialRate)
	recording.OnTargetBitrateChange(func(bitrate int) {
		c.onTargetBitrate(id, bitrate)
	})
	go c.logCongestionControl(id, recording)
}

func (c *senderControl) onTargetBitrate(id string, bitrate int) {
	if bitrate <= 0 {
		return
	}
	// Pion's loss controller has its own 100 kbps floor and its estimate is
	// combined with the delay controller before it reaches us. A low-motion
	// desktop can therefore report a rate far below the profile floor even on a
	// healthy Wi-Fi link. If that value reaches the bounded pacer, the next
	// keyframe is stretched over seconds and the user sees a freeze. Enforce the
	// configured floor at the only point that owns both the pacer and encoder
	// adaptation.
	if c.opts.MinBitrateBPS > 0 && bitrate < c.opts.MinBitrateBPS {
		bitrate = c.opts.MinBitrateBPS
	}
	if c.opts.MaxBitrateBPS > 0 && bitrate > c.opts.MaxBitrateBPS {
		bitrate = c.opts.MaxBitrateBPS
	}
	c.pacing.SetRate(id, bitrate)
	if c.opts.OnTargetBitrate != nil {
		c.opts.OnTargetBitrate(bitrate)
	}
}

func (c *senderControl) logCongestionControl(id string, estimator *recordingEstimator) {
	ticker := time.NewTicker(senderStatsInterval)
	defer ticker.Stop()
	for {
		select {
		case <-estimator.closed:
			c.mu.Lock()
			delete(c.estimators, id)
			c.mu.Unlock()
			return
		case <-ticker.C:
			reports, acked, lastFeedback := estimator.twccStats()
			snapshot := SenderCongestionSnapshot{
				PeerID:              id,
				TargetBitrateBPS:    estimator.GetTargetBitrate(),
				PacingRateBPS:       c.pacing.rate(id),
				PacingInFlightBytes: c.pacing.inFlight(id),
				TWCCReports:         reports,
				TWCCAckedPackets:    acked,
				TWCCFeedback:        reports > 0,
			}
			if reports > 0 {
				snapshot.TWCCFeedbackAge = time.Since(lastFeedback)
			}
			gccStats := estimator.GetStats()
			c.opts.Logger.Info("desktop sender congestion control",
				"peer_id", id,
				"target_bps", snapshot.TargetBitrateBPS,
				"pacing_bps", snapshot.PacingRateBPS,
				"pacing_inflight_bytes", snapshot.PacingInFlightBytes,
				"twcc_feedback", snapshot.TWCCFeedback,
				"twcc_reports", snapshot.TWCCReports,
				"twcc_acked_packets", snapshot.TWCCAckedPackets,
				"twcc_feedback_age_ms", snapshot.TWCCFeedbackAge.Milliseconds(),
				"gcc_loss_target_bps", gccStats["lossTargetBitrate"],
				"gcc_delay_target_bps", gccStats["delayTargetBitrate"],
				"gcc_delay_measurement_ms", gccStats["delayMeasurement"],
				"gcc_delay_estimate_ms", gccStats["delayEstimate"],
				"gcc_delay_threshold_ms", gccStats["delayThreshold"],
				"gcc_usage", gccStats["usage"],
				"gcc_state", gccStats["state"],
			)
			if c.opts.OnCongestionControl != nil {
				c.opts.OnCongestionControl(snapshot)
			}
		}
	}
}

// recordingEstimator preserves the stock Pion GCC behavior and only counts
// incoming TWCC reports so the host can distinguish "no feedback" from a stable
// estimate.
type recordingEstimator struct {
	cc.BandwidthEstimator

	twccReports  atomic.Uint64
	twccAcked    atomic.Uint64
	lastFeedback atomic.Int64

	closed    chan struct{}
	closeOnce sync.Once
}

func newRecordingEstimator(estimator cc.BandwidthEstimator) *recordingEstimator {
	return &recordingEstimator{
		BandwidthEstimator: estimator,
		closed:             make(chan struct{}),
	}
}

func (e *recordingEstimator) WriteRTCP(packets []rtcp.Packet, attributes interceptor.Attributes) error {
	now := time.Now()
	for _, packet := range packets {
		feedback, ok := packet.(*rtcp.TransportLayerCC)
		if !ok {
			continue
		}
		e.twccReports.Add(1)
		e.twccAcked.Add(uint64(countTWCCAckedPackets(feedback)))
		e.lastFeedback.Store(now.UnixNano())
	}
	return e.BandwidthEstimator.WriteRTCP(packets, attributes)
}

func (e *recordingEstimator) Close() error {
	e.closeOnce.Do(func() { close(e.closed) })
	return e.BandwidthEstimator.Close()
}

func (e *recordingEstimator) twccStats() (reports, acked uint64, last time.Time) {
	if nanos := e.lastFeedback.Load(); nanos > 0 {
		last = time.Unix(0, nanos)
	}
	return e.twccReports.Load(), e.twccAcked.Load(), last
}

func countTWCCAckedPackets(feedback *rtcp.TransportLayerCC) int {
	if feedback == nil {
		return 0
	}
	count := 0
	for _, chunk := range feedback.PacketChunks {
		switch typed := chunk.(type) {
		case *rtcp.RunLengthChunk:
			if typed.PacketStatusSymbol != rtcp.TypeTCCPacketNotReceived {
				count += int(typed.RunLength)
			}
		case *rtcp.StatusVectorChunk:
			for _, symbol := range typed.SymbolList {
				if symbol != rtcp.TypeTCCPacketNotReceived {
					count++
				}
			}
		}
	}
	return count
}

// boundedPacingFactory wraps Pion's pacing interceptor with an admission bound.
// The stock interceptor accepts up to one million queued packets, which is
// effectively unbounded for a low-latency desktop stream. This wrapper blocks a
// writer when the pacer already holds more than pacingQueueDelay of data. It
// never splits or drops packets; the encoder/capture path owns backpressure.
type boundedPacingFactory struct {
	inner *pacing.InterceptorFactory

	mu           sync.Mutex
	interceptors map[string]*boundedPacingInterceptor
	maxInFlight  int64
	initialRate  int
}

func newBoundedPacingFactory(initialRate int, logger *slog.Logger) *boundedPacingFactory {
	if initialRate <= 0 {
		initialRate = defaultSenderBitrateBPS
	}
	return &boundedPacingFactory{
		inner: pacing.NewInterceptor(
			pacing.InitialRate(initialRate),
			pacing.Interval(pacingInterval),
			pacing.WithLoggerFactory(NewLoggerFactory(logger)),
		),
		interceptors: make(map[string]*boundedPacingInterceptor),
		maxInFlight:  pacingInFlightLimit(initialRate),
		initialRate:  initialRate,
	}
}

func (f *boundedPacingFactory) NewInterceptor(id string) (interceptor.Interceptor, error) {
	inner, err := f.inner.NewInterceptor(id)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	limit := f.maxInFlight
	rate := f.initialRate
	f.mu.Unlock()
	bounded := &boundedPacingInterceptor{
		inner:       inner,
		maxInFlight: limit,
		id:          id,
		factory:     f,
	}
	bounded.rate.Store(int64(rate))
	bounded.cond = sync.NewCond(&bounded.mu)
	f.mu.Lock()
	f.interceptors[id] = bounded
	f.mu.Unlock()
	return bounded, nil
}

func (f *boundedPacingFactory) SetRate(id string, rate int) {
	if rate <= 0 {
		return
	}
	f.inner.SetRate(id, rate)
	limit := pacingInFlightLimit(rate)
	f.mu.Lock()
	f.maxInFlight = limit
	f.initialRate = rate
	bounded := f.interceptors[id]
	f.mu.Unlock()
	if bounded != nil {
		bounded.setLimit(rate, limit)
	}
}

func (f *boundedPacingFactory) rate(id string) int {
	f.mu.Lock()
	bounded := f.interceptors[id]
	f.mu.Unlock()
	if bounded == nil {
		return 0
	}
	return int(bounded.rate.Load())
}

func (f *boundedPacingFactory) inFlight(id string) int64 {
	f.mu.Lock()
	bounded := f.interceptors[id]
	f.mu.Unlock()
	if bounded == nil {
		return 0
	}
	bounded.mu.Lock()
	defer bounded.mu.Unlock()
	return bounded.inFlight
}

func (f *boundedPacingFactory) remove(id string) {
	f.mu.Lock()
	delete(f.interceptors, id)
	f.mu.Unlock()
}

func pacingInFlightLimit(rate int) int64 {
	if rate <= 0 {
		return minPacingInFlight
	}
	limit := int64(rate) * int64(pacingQueueDelay/time.Millisecond) / 8000
	if limit < minPacingInFlight {
		return minPacingInFlight
	}
	if limit > maxPacingInFlight {
		return maxPacingInFlight
	}
	return limit
}

type boundedPacingInterceptor struct {
	interceptor.NoOp

	inner   interceptor.Interceptor
	factory *boundedPacingFactory
	id      string

	mu          sync.Mutex
	cond        *sync.Cond
	inFlight    int64
	maxInFlight int64
	rate        atomic.Int64
	closed      bool
}

func (b *boundedPacingInterceptor) BindLocalStream(
	info *interceptor.StreamInfo,
	writer interceptor.RTPWriter,
) interceptor.RTPWriter {
	// Pion dequeues asynchronously and writes through this counted writer. The
	// difference between reserved and completed bytes is the live pacer queue.
	counted := interceptor.RTPWriterFunc(func(
		header *rtp.Header,
		payload []byte,
		attributes interceptor.Attributes,
	) (int, error) {
		n, err := writer.Write(header, payload, attributes)
		b.complete(int64(header.MarshalSize() + len(payload)))
		return n, err
	})
	paced := b.inner.BindLocalStream(info, counted)
	return interceptor.RTPWriterFunc(func(
		header *rtp.Header,
		payload []byte,
		attributes interceptor.Attributes,
	) (int, error) {
		size := int64(header.MarshalSize() + len(payload))
		if !b.reserve(size) {
			return 0, errBoundedPacerClosed
		}
		n, err := paced.Write(header, payload, attributes)
		if err != nil {
			b.complete(size)
			return n, err
		}
		return n, nil
	})
}

func (b *boundedPacingInterceptor) Close() error {
	b.mu.Lock()
	if !b.closed {
		b.closed = true
		b.cond.Broadcast()
	}
	b.mu.Unlock()
	b.factory.remove(b.id)
	return b.inner.Close()
}

func (b *boundedPacingInterceptor) reserve(size int64) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	for !b.closed && b.inFlight > 0 && b.inFlight+size > b.maxInFlight {
		b.cond.Wait()
	}
	if b.closed {
		return false
	}
	b.inFlight += size
	return true
}

func (b *boundedPacingInterceptor) complete(size int64) {
	b.mu.Lock()
	b.inFlight -= size
	if b.inFlight < 0 {
		b.inFlight = 0
	}
	b.cond.Broadcast()
	b.mu.Unlock()
}

func (b *boundedPacingInterceptor) setLimit(rate int, limit int64) {
	b.mu.Lock()
	b.rate.Store(int64(rate))
	b.maxInFlight = limit
	b.cond.Broadcast()
	b.mu.Unlock()
}
