# PyroWave media path: DataChannel vs RTP/SRTP — measurements and limits

Status: measured, not production-wired. The existing authenticated media
DataChannel remains the default. No production threshold, GCC or transport
change was made.

## What the production path is today

- `access/engine/adapter/webrtc/pion/peer.go` creates the `media` DataChannel as
  **unordered** and **partial-reliability** (`MaxRetransmits=0`).
- `access/server/desktop.go` sends one complete PYW1 frame per
  `DataChannel.Send`, after checking `BufferedAmount` against
  `mediaPFrameMaxBuffered` (512 KiB) or `mediaKeyframeMaxBuffered` (2 MiB).
  `desktop.ContainsKeyframe("pyrowave", frame)` is true for every non-empty
  frame, so PyroWave effectively always uses the 2 MiB path. The check happens
  *before* enqueue, so one whole frame can overshoot the threshold.
- Pion is configured with `SetSCTPMaxMessageSize(4 MiB+7)`,
  `SetSCTPMaxReceiveBufferSize(8 MiB)`, `SetSCTPMinCwnd(64 KiB)` and
  `SetSCTPRTOMax(2s)` (`access/transport/webrtc/peer.go`,
  `access/engine/adapter/webrtc/pion/peer.go`).
- TWCC/`cc`/pacing in `access/transport/webrtc/congestion.go` are attached to
  the **RTP track** path. A DataChannel is SCTP, so desktop GCC does not pace or
  rate-adapt PyroWave video. `OnTargetBitrate` is not a DataChannel signal.
- `shared/transport/datachannel/transport.go` `mediaSendBufferHigh` is used by
  the reliable protocol channel's `PriorityMedia`, not by
  `desktopResource.mediaChannel().Send`.

## Benchmark method

`access/transport/webrtc/media_datachannel_bench_test.go` creates the same
unordered/partial DataChannel shape over ICE/DTLS/UDP loopback. One PYW1-shaped
message is sent per frame; the receiver counts complete messages and bytes.

Environment: Apple M2 (8 cores), macOS arm64, Go 1.26.7, Pion `v4.2.9`, both
peers in one process. 30 frames = 1 s at 30 fps.

```sh
go test ./access/transport/webrtc -run '^$' \
  -bench '^BenchmarkPyroWaveMediaDataChannel$' -benchtime=30x -count=1 -v
go test ./access/transport/webrtc -run '^$' \
  -bench '^BenchmarkMediaDataChannelBufferThreshold$' -benchtime=30x -count=1 -v
go test ./access/transport/webrtc -run '^$' \
  -bench '^BenchmarkMediaDataChannelMessageSize$' -benchtime=30x -count=1 -v
```

30 frames is deliberate: default `-benchtime=1s` would calibrate against a
highly variable producer loop. The harness reuses one Pion pair per bitrate and
waits for the channel to drain between modes; if a Pion setup failure appears
after many pairs, run one bitrate per process.

## Results (representative clean runs)

### 30 fps frame sizes, current 2 MiB threshold

| Target | Frame bytes | Goodput | Frames sent/attempted | Dropped | Max buffered | Delivery window |
|---:|---:|---:|---:|---:|---:|---:|
| 100 Mbps | 416,666 | 39–54 Mbps | 16–19 / 30 | 11–14 | 2.4 MiB | 1.22–1.28 s |
| 300 Mbps | 1,250,000 | 55–63 Mbps | 4–7 / 30 | 23–26 | 3.2–3.3 MiB | 1.05–1.11 s |
| 500 Mbps | 2,083,333 | 54–62 Mbps | 2–5 / 30 | 25–28 | 4.0 MiB | 0.93–1.49 s |

The 100/300/500 targets are not reached. The data path tops out around
**55 Mbps** in this harness, independent of target.

### Unbounded producer (`unpaced-queue`)

| Frame size | Goodput | Max buffered | SCTP RTT under queue |
|---:|---:|---:|---:|
| 416 KB | 50–55 Mbps | 12 MiB | 170–320 ms |
| 1.25 MB | 51–54 Mbps | 36 MiB | 500–950 ms |
| 2.08 MB | 33–67 Mbps | 60 MiB | 560–1050 ms |

Queueing 12–60 MiB does not raise throughput. It only converts drops into
hundreds of milliseconds of queueing delay; one message also stayed incomplete
under sustained 300/500 Mbps load because partial reliability abandoned a
fragment.

### Message size (unpaced, same DataChannel)

| Message size | Partial goodput | Reliable goodput |
|---:|---:|---:|
| 16 KiB | 56 Mbps | 61 Mbps |
| 64 KiB | 55 Mbps | 57 Mbps |
| 256 KiB | 48 Mbps | 56 Mbps |
| 1 MiB | 49 Mbps | 56 Mbps |
| 2 MiB | 43 Mbps | setup failed; not measured |

The ceiling is not primarily a large-message packetization cost. It is the
SCTP/DTLS/Pion per-packet CPU path. Small messages do not make 500 Mbps
possible, but they do reduce loss granularity: an abandoned SCTP chunk loses
one whole application message.

### Buffer threshold sweep at 100 Mbps / 416 KB frames

| `BufferedAmount` threshold | Goodput | Drops / 30 | Max buffered | Delivery window |
|---:|---:|---:|---:|---:|
| 256 KiB | 35.8 Mbps | 19 | 0.62 MiB | 1.02 s |
| 512 KiB | 41.0 Mbps | 17 | 0.88 MiB | 1.06 s |
| 1 MiB | 47.8 Mbps | 15 | 1.37 MiB | 1.05 s |
| 2 MiB | 47.4 Mbps | 13 | 2.39 MiB | 1.20 s |
| 4 MiB | 46.8 Mbps | 10 | 4.34 MiB | 1.42 s |
| 8 MiB | 47.8 Mbps | 0 | 7.81 MiB | 2.09 s |

Goodput is flat; the threshold only trades frame drops for latency. At 8 MiB,
all 30 frames arrive but 1 s of video takes 2.09 s to deliver. The current
2 MiB threshold permits 2.4–4.0 MiB in flight because it is checked before
enqueueing the next full frame.

### CPU and SCTP observations

- Delivered-byte CPU cost was **roughly 90–480 ms of user CPU per MiB** across
  runs (median roughly 200 ms/MiB), i.e. about **1.5–5 MiB/s per CPU-second**
  for the combined sender+receiver process.
- SCTP congestion window grew to 8.4 MiB; receiver window stayed at
  3.4–8.4 MiB; `mtu=1200`; smoothed RTT rose from ~10 ms idle to hundreds of
  milliseconds under queueing.
- 500 Mbps needs 62.5 MiB/s. At 200 ms CPU/MiB that is ~12.5 CPU-seconds per
  second just for SCTP processing, before capture/encode. The 8 MiB receive
  window would also cover only 128 ms of BDP at 500 Mbps. CPU, not a single
  buffer constant, is the wall in this harness.
- This is one process on one machine. Host and phone have separate CPUs, but
  each endpoint still pays the per-packet SCTP/DTLS cost observed here. Treat
  ~50 Mbps as the working ceiling and measure on target phones before claiming
  more.

## RTP/SRTP path (same machine, same targets)

`access/transport/webrtc/rtp_pyrowave_bench_test.go` negotiates a dedicated
video track (H264 MIME for widest Pion support) and uses a custom payloader that
splits each PYW1 frame into 1188-byte RTP payloads. This exercises
SRTP/DTLS/ICE, RTP pacing/TWCC/GCC and the desktop NACK/FEC interceptors, but
not H264 parsing. It does **not** touch the production session or Android.
This is an upper bound for a future PyroWave RTP profile: a real payload header
would add a few bytes per packet, not change the order of magnitude.

```sh
go test ./access/transport/webrtc -run '^$' \
  -bench '^BenchmarkPyroWaveRTPTrack$' -benchtime=90x -count=1 -v
go test ./access/transport/webrtc -run '^$' \
  -bench '^BenchmarkPyroWaveRTPTrackRaw$' -benchtime=90x -count=1 -v
```

- `prod` uses `DesktopPeerOptions` defaults; note that
  `defaultSenderMaxBPS` in `congestion.go` caps GCC at **100 Mbps**.
- `tuned` raises `MaxBitrateBPS` to 1 Gbps to expose the stack ceiling.
- `raw` uses a plain Pion peer without desktop GCC/pacer.

### RTP results (90 frames = 3 s at 30 fps)

| Target | Mode | Goodput | Complete samples | pkt/frame | RTP pkt/s | CPU |
|---:|---|---:|---:|---:|---:|---:|
| 100 Mbps | prod | 88 Mbps | 87 / 90 | 351 | ~9.3k | 56 ms/MiB |
| 100 Mbps | tuned | 35–92 Mbps (variance) | 62–90 / 90 | 351 | 3.7–9.7k | 57–91 ms/MiB |
| 100 Mbps | raw paced | 86 Mbps | 90 / 90 | 351 | ~9.0k | 49 ms/MiB |
| 100 Mbps | raw unpaced | 94 Mbps | 42 / 90 | 348 | ~9.9k | 75 ms/MiB |
| 300 Mbps | prod | 112 Mbps | 42 / 90 | 1048 | ~11.8k | 66 ms/MiB |
| 300 Mbps | tuned | 108 Mbps | 42 / 90 | 1047 | ~11.4k | 65 ms/MiB |
| 300 Mbps | raw paced | 86 Mbps | 35 / 90 | 1020 | ~9.1k | 69 ms/MiB |
| 300 Mbps | raw unpaced | 124 Mbps | 9 / 90 | 1031 | ~13.0k | 109 ms/MiB |
| 500 Mbps | prod | 94 Mbps | 9 / 90 | 2000 | ~9.9k | 185 ms/MiB |
| 500 Mbps | tuned | 113 Mbps | 26 / 90 | 1785 | ~11.9k | 77 ms/MiB |
| 500 Mbps | raw paced | 110 Mbps | 28 / 90 | 1657 | ~11.5k | 58 ms/MiB |
| 500 Mbps | raw unpaced | 104 Mbps | 6 / 90 | 1691 | ~10.9k | 198 ms/MiB |

`pkt/frame` above 1754 at 500 Mbps indicates retransmissions/RTX packets counted
by the receiver. RTP packet rate tops out around **9–13k packets/s**; 500 Mbps
at 1188-byte payloads needs ~52k packets/s.

### RTP vs DataChannel

- RTP/SRTP is roughly **1.5–2× faster** than SCTP DataChannel: best observed
  ~124 Mbps versus ~66 Mbps, with much lower CPU per MiB (typically 50–110 ms
  vs 90–480 ms).
- At 100 Mbps: production RTP is borderline but can deliver ~88 Mbps with
  almost all samples; raw/tuned can touch 90–94 Mbps. It does not reliably
  exceed 100 Mbps.
- At 300/500 Mbps: only 9–42 of 90 samples complete, even with GCC uncapped and
  no pacer. **RTP/SRTP does not reach 300–500 Mbps on this hardware.**
- The production `defaultSenderMaxBPS = 100 Mbps` cap must be raised for any
  higher RTP experiment; the raw test shows the stack still tops out around
  100–125 Mbps after that.
- Therefore RTP is a possible ~100 Mbps tier, not the 500 Mbps answer. For
  500 Mbps, the only viable direction is QUIC DATAGRAM or a custom authenticated
  LAN UDP protocol after the measured SCTP/RTP ceilings.

### Android integration points if RTP is pursued for a ~100 Mbps tier

No Android/Windows/Mac files were changed. The current Android path consumes
complete PYW1 frames delivered by the DataChannel and feeds `PyroWaveDecoder`.
An RTP path would need:

1. SDP: one dedicated `m=video` with a custom payload type/`a=rtpmap` (for
   example `video/pyrowave`) or an explicitly reserved H264/H265 PT, plus
   `transport-cc`, `nack`, `ccm fir` and a MID. DataChannel remains for
   control/input.
2. Host: `TrackLocalStaticSample`/`TrackLocalStaticRTP` with a PyroWave
   payloader, `RTPSender.ReadRTCP()`, and the existing desktop GCC/pacer.
3. Android receiver: `flutter_webrtc` renderers decode standard codecs and do
   not expose arbitrary RTP payloads. This needs a native RTP receiver or a
   custom plugin that reassembles PYW1 and calls
   `PyroWaveDecoder.nativeDecode`; current files are
   `clients/flutter/lib/src/features/desktop/data/native_desktop_transport.dart`
   and `clients/flutter/android/.../DesktopTextureBridge.kt`. Do not change them
   until the native receiver design is accepted.
4. Fallback: if the custom RTP m-line is not negotiated or packets stall,
   return to the existing DataChannel; PyroWave intra frames need no keyframe
   wait.

## Concrete recommendations

1. **Do not plan 100/300/500 Mbps PyroWave over the current SCTP
   DataChannel.** Keep it as the authenticated fallback for roughly
   ≤50 Mbps. The RTP track can extend this to a borderline ~100 Mbps tier, but
   still does not reach 300/500 Mbps; see the RTP section above.
2. Low-risk DataChannel tuning if it stays for a while (proposal only):
   - Change the admission check from `buffered > limit` to
     `buffered+len(payload) > limit`, so one full frame cannot overshoot.
   - For PyroWave, use a **1 MiB** threshold (≈0.2 s at 47 Mbps) instead of
     2 MiB, and keep `512 KiB` for codecs that actually have P-frames. Do not
     lower it to 256 KiB: measured goodput falls to ~36 Mbps.
   - Add a small app-level token bucket at ~40–50 Mbps instead of bursting a
     2 MiB frame. Pion's SCTP cwnd limits the wire, but the app burst still
     creates 2–4 MiB of queue.
   - Log `pion.SCTPTransportStats` (cwnd/rwnd/RTT/MTU) for every desktop
     session, not only when the performance recorder is enabled, and use it to
     adapt the threshold. `access/transport/webrtc/performance.go` already has
     the formatter.
3. If PyroWave remains on DataChannel, packetize PYW1 into **16–32 KiB
   application messages** with frame ID/fragment index/sequence and reassemble
   above the DataChannel. This does not raise the ~50 Mbps ceiling but limits a
   dropped/abandoned chunk to 16–32 KiB instead of a whole 2 MiB frame. Because
   PyroWave is intra-only, drop the incomplete frame and decode the next one;
   never request a keyframe.
4. If a ~100 Mbps WebRTC tier is useful, move PyroWave to a dedicated RTP track
   with a custom payload type. That path already has SRTP, TWCC/GCC, bounded
   pacing, NACK and FEC (`access/transport/webrtc/congestion.go`,
   `nack_responder.go`, `fec.go`). This benchmark reaches 86–94 Mbps at 100
   Mbps and ~108–124 Mbps best-case, but only 9–42 of 90 complete samples at
   300/500 Mbps. It requires a native Android RTP receiver/depacketizer; it is
   not the 500 Mbps solution.
5. QUIC fallback (design note only, do not wire yet): QUIC DATAGRAM (RFC 9221)
   over UDP, 1200-byte datagrams, TLS 1.3 bound to the existing access
   grant/fingerprint, frame ID + fragment index + sequence + total length,
   bounded reassembly, drop incomplete intra frames, app pacing. Since both
   SCTP and SRTP/RTP cap far below 300–500 Mbps, this is the **only viable
   500 Mbps direction** on current evidence. The isolated
   `access/desktop/lan` package is an experimental SCTP-free framing,
   authentication and bounded-queue reference; it is **not** wired and is not
   proposed as the primary path.

## Exact hook points for any future change

- `access/server/desktop.go`: `desktopResource.SendVideo` media branch
  (threshold check, keyframe gate, `media.Send`); `mediaChannel()` and
  `HandleFrame`'s `TypeDesktopReady` mode switch.
- `access/engine/adapter/webrtc/pion/peer.go`: `CreateDataChannel("media",
  {Ordered:false, MaxRetransmits:0})`, SCTP/ICE settings.
- `access/transport/webrtc/congestion.go`: RTP-only GCC/pacer and
  `SenderCongestionSnapshot`; `defaultSenderMaxBPS` currently caps GCC at
  100 Mbps.
- `access/transport/webrtc/performance.go`: SCTP stats already available for
  logging.
- `access/transport/webrtc/peer.go`: `SetSCTPMaxMessageSize`,
  `SetSCTPMaxReceiveBufferSize`, `SetSCTPMinCwnd`, `SetSCTPRTOMax`.
- `access/desktop/session.go`: production RTP track creation, `AddTrack` and
  `WriteSample`; the benchmark mirrors this path with a custom PyroWave
  payloader in `access/transport/webrtc/rtp_pyrowave_bench_test.go`.
- Client decode entry: existing PYW1 consumer; no Android/Windows/Mac changes
  were made here.
