package desktop

// ClientMetrics is the transport-facing network/decoder snapshot. It is
// deliberately independent of Android and Pion so the desktop/iOS clients can
// expose the same fields through their own adapters.
type ClientMetrics struct {
	PacketsReceived    uint32  `json:"packetsReceived"`
	PacketsLost        int32   `json:"packetsLost"`
	NACKRequests       uint64  `json:"nackRequests"`
	NACKPackets        uint64  `json:"nackPackets"`
	PacketsRepaired    uint32  `json:"packetsRepaired"`
	FECRecovered       uint64  `json:"fecRecovered"`
	FECPackets         uint64  `json:"fecPackets"`
	NACKRecovered      uint64  `json:"nackRecovered"`
	RTPGapPackets      uint64  `json:"rtpGapPackets"`
	DuplicatePackets   uint64  `json:"duplicatePackets"`
	DuplicateRecovered uint64  `json:"duplicateRecovered"`
	RecoveredPackets   uint64  `json:"recoveredPackets"`
	JitterMillis       float64 `json:"jitterMillis"`
	FramesDecoded      uint32  `json:"framesDecoded"`
	FramesDropped      uint32  `json:"framesDropped"`
	Samples            uint64  `json:"samples"`
	EngineVideoDrops   uint64  `json:"engineVideoDrops"`
	ClockOffsetUs      int64   `json:"clockOffsetUs"`
	ClockRTTUs         int64   `json:"clockRttUs"`
	ClockSynced        bool    `json:"clockSynced"`

	// Audio receiver diagnostics. These stay zero when the host does not offer
	// or send an audio track; AudioTrackReceived is the authoritative signal
	// that Opus was negotiated and OnTrack fired.
	AudioTrackReceived  bool   `json:"audioTrackReceived"`
	AudioPackets        uint64 `json:"audioPacketsReceived"`
	AudioPacketsLost    uint64 `json:"audioPacketsLost"`
	AudioPacketsLate    uint64 `json:"audioPacketsLate"`
	AudioPacketsDropped uint64 `json:"audioPacketsDropped"`
	AudioFramesDecoded  uint64 `json:"audioFramesDecoded"`
	AudioPLCFrames      uint64 `json:"audioPlcFrames"`
	AudioDecodeErrors   uint64 `json:"audioDecodeErrors"`
	AudioJitterDepth    int    `json:"audioJitterDepth"`
	AudioJitterMs       int    `json:"audioJitterMs"`
	AudioBytes          uint64 `json:"audioBytes"`
	AudioBitrateKbps    int    `json:"audioBitrateKbps"`
	AudioError          string `json:"audioError,omitempty"`
	EngineAudioDrops    uint64 `json:"engineAudioDrops"`
}
