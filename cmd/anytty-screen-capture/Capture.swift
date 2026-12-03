import AppKit
import CoreGraphics
import CoreMedia
import CoreVideo
import Foundation
import ScreenCaptureKit
import VideoToolbox

private var activeEncoder: VideoEncoder?
private var activeOutput: ScreenOutput?
private var activeStream: SCStream?
private var activeConfiguration: SCStreamConfiguration?
private var activeDelegate: StreamDelegate?
private var captureRestartScheduled = false
private var captureRestartAttempts = 0
private var captureWakePollScheduled = false
private var cursorVisible = true
private let activeSampleQueue = DispatchQueue(
  label: "com.anytty.screen.capture"
)
private let captureRestartQueue = DispatchQueue(
  label: "com.anytty.screen.restart"
)

enum VideoCodec: String {
  case h264
  case hevc

  var codecType: CMVideoCodecType {
    switch self {
    case .h264: return kCMVideoCodecType_H264
    case .hevc: return kCMVideoCodecType_HEVC
    }
  }

  var isHEVC: Bool { self == .hevc }

  var profileLevel: CFString {
    switch self {
    case .h264: return kVTProfileLevel_H264_High_AutoLevel
    case .hevc: return kVTProfileLevel_HEVC_Main_AutoLevel
    }
  }
}

struct CaptureOptions {
  let width: Int32
  let height: Int32
  let fps: Int32
  let bitrateKbps: Int32
  let codec: VideoCodec
  let framed: Bool

  static func parse() -> CaptureOptions? {
    var width: Int32 = 1280
    var height: Int32 = 720
    var fps: Int32 = 30
    var bitrateKbps: Int32 = 8000
    var codec: VideoCodec = .h264
    var framed = false
    var arguments = Array(CommandLine.arguments.dropFirst())
    while !arguments.isEmpty {
      let key = arguments.removeFirst()
      if key == "-framed" {
        framed = true
        continue
      }
      guard !arguments.isEmpty else { return nil }
      let value = arguments.removeFirst()
      switch key {
      case "-width":
        guard let parsed = Int32(value), parsed > 0 else { return nil }
        width = parsed
      case "-height":
        guard let parsed = Int32(value), parsed > 0 else { return nil }
        height = parsed
      case "-fps":
        guard let parsed = Int32(value), parsed > 0 else { return nil }
        fps = parsed
      case "-bitrate":
        guard let parsed = Int32(value), parsed > 0 else { return nil }
        bitrateKbps = parsed
      case "-codec":
        switch value.lowercased() {
        case "h264", "avc":
          codec = .h264
        case "h265", "hevc":
          codec = .hevc
        default:
          return nil
        }
      default:
        return nil
      }
    }
    return CaptureOptions(
      width: width,
      height: height,
      fps: fps,
      bitrateKbps: bitrateKbps,
      codec: codec,
      framed: framed
    )
  }
}

@main
struct AnyTTYScreenCapture {
  static func main() async {
    guard let options = CaptureOptions.parse() else {
      fail("usage: anytty-screen-capture -width W -height H -fps F -bitrate KBPS [-codec h264|hevc] [-framed]")
      return
    }
    do {
      let preflight = CGPreflightScreenCaptureAccess()
      if !preflight {
        let granted = CGRequestScreenCaptureAccess()
        if !granted {
          fail("Screen Recording permission is required for anytty-screen-capture")
          return
        }
      }
      let content = try await SCShareableContent.current
      let mainDisplayID = CGMainDisplayID()
      guard
        let display = content.displays.first(where: { $0.displayID == mainDisplayID })
          ?? content.displays.first
      else {
        fail("no display is available for capture")
        return
      }

      let filter = SCContentFilter(display: display, excludingWindows: [])
      let configuration = SCStreamConfiguration()
      configuration.width = Int(options.width)
      configuration.height = Int(options.height)
      configuration.minimumFrameInterval = CMTime(
        value: 1,
        timescale: options.fps
      )
      configuration.pixelFormat = kCVPixelFormatType_420YpCbCr8BiPlanarFullRange
      configuration.showsCursor = cursorVisible
      // Keep the capture queue short. Five 60 fps buffers alone add up to
      // ~83 ms of latency and make keyframe bursts look like stutter.
      configuration.queueDepth = 2
      configuration.capturesAudio = false

      let encoder = try VideoEncoder(
        width: options.width,
        height: options.height,
        fps: options.fps,
        bitrateKbps: options.bitrateKbps,
        codec: options.codec,
        framed: options.framed
      )
      startKeyframeReader(encoder)
      let output = ScreenOutput(encoder: encoder, fps: options.fps)
      do {
        let seed = try await SCScreenshotManager.captureSampleBuffer(
          contentFilter: filter,
          configuration: configuration
        )
        output.seed(seed)
      } catch {
        // A live SCStream frame will seed the cadence shortly after start.
        log("initial screenshot unavailable: \(error)")
      }
      let delegate = StreamDelegate()
      let stream = SCStream(
        filter: filter,
        configuration: configuration,
        delegate: delegate
      )
      activeEncoder = encoder
      activeOutput = output
      activeConfiguration = configuration
      activeDelegate = delegate
      activeStream = stream
      try stream.addStreamOutput(
        output,
        type: .screen,
        sampleHandlerQueue: activeSampleQueue
      )
      try await stream.startCapture()
      installCaptureRecoveryObservers()
      let application = NSApplication.shared
      application.setActivationPolicy(.accessory)
      application.run()
    } catch {
      fail("capture failed: \(error)")
    }
  }

  static func fail(_ message: String) {
    log("error: \(message)")
    exit(1)
  }

  static func log(_ message: String) {
    FileHandle.standardError.write(Data("anytty-screen-capture: \(message)\n".utf8))
  }
}

// ScreenCaptureKit can keep a stale display stream after the login session is
// locked or the display wakes. The stream may not report an error: it simply
// stops delivering complete frames while our cadence timer keeps repeating the
// last image. Restart the stream on session/display wake so the phone cannot be
// left looking at a lock-screen still frame indefinitely.
private func installCaptureRecoveryObservers() {
  let center = NSWorkspace.shared.notificationCenter
  let wakeNames: [NSNotification.Name] = [
    NSWorkspace.screensDidWakeNotification,
    NSWorkspace.didWakeNotification,
    NSWorkspace.sessionDidBecomeActiveNotification,
  ]
  for name in wakeNames {
    center.addObserver(forName: name, object: nil, queue: nil) { note in
      requestCaptureRestart("workspace \(note.name.rawValue)")
    }
  }
  CGDisplayRegisterReconfigurationCallback(displayReconfigured, nil)
}

private let displayReconfigured: CGDisplayReconfigurationCallBack = { _, flags, _ in
  if flags.contains(.addFlag) || flags.contains(.removeFlag) {
    requestCaptureRestart("display reconfiguration")
  }
}

private func requestCaptureRestart(_ reason: String) {
  captureRestartQueue.async {
    guard activeOutput != nil else { return }
    // While the display is asleep SCShareableContent can fail or block for the
    // whole sleep interval. Poll for wake instead of occupying the restart
    // slot with a task that cannot create a display filter yet.
    if CGDisplayIsAsleep(CGMainDisplayID()) != 0 {
      if !captureWakePollScheduled {
        captureWakePollScheduled = true
        helperLog("capture restart deferred: display asleep")
        captureRestartQueue.asyncAfter(deadline: .now() + 0.5) {
          captureWakePollScheduled = false
          requestCaptureRestart("display wake poll")
        }
      }
      return
    }
    guard !captureRestartScheduled else { return }
    captureRestartScheduled = true
    Task { await restartCapture(reason) }
  }
}

private func scheduleCaptureRestartRetry() {
  captureRestartQueue.asyncAfter(deadline: .now() + 1.0) {
    requestCaptureRestart("retry")
  }
}

private func restartCapture(_ reason: String) async {
  defer {
    captureRestartQueue.async {
      captureRestartScheduled = false
    }
  }
  guard
    let output = activeOutput,
    let configuration = activeConfiguration,
    let delegate = activeDelegate
  else { return }
  if CGDisplayIsAsleep(CGMainDisplayID()) != 0 {
    helperLog("capture restart deferred during restart: display asleep")
    scheduleCaptureRestartRetry()
    return
  }
  do {
    if let old = activeStream {
      // Do not await stopCapture here. After a display wake it can block until
      // the next state transition, which is exactly how the stale lock-screen
      // frame used to survive. Stop the old stream best-effort in the
      // background and bring up the new one immediately.
      activeStream = nil
      Task { try? await old.stopCapture() }
    }
    let content = try await SCShareableContent.current
    let mainDisplayID = CGMainDisplayID()
    guard
      let display = content.displays.first(where: { $0.displayID == mainDisplayID })
        ?? content.displays.first
    else {
      helperLog("capture restart skipped: no display")
      return
    }
    let filter = SCContentFilter(display: display, excludingWindows: [])
    let stream = SCStream(
      filter: filter,
      configuration: configuration,
      delegate: delegate
    )
    try stream.addStreamOutput(
      output,
      type: .screen,
      sampleHandlerQueue: activeSampleQueue
    )
    try await stream.startCapture()
    activeStream = stream
    captureRestartAttempts = 0
    // A restarted stream has no reference picture history on the client. Ask
    // for one IDR instead of waiting for the next natural recovery request.
    activeEncoder?.requestKeyframe()
    helperLog("capture restarted: \(reason)")
  } catch {
    captureRestartAttempts += 1
    helperLog(
      "capture restart failed (attempt \(captureRestartAttempts)): \(error)"
    )
    if captureRestartAttempts < 5 {
      scheduleCaptureRestartRetry()
    }
  }
}

// The endpoint writes "keyframe\n" to stdin when the mobile decoder reports a
// damaged/dropped reference frame. The next encoded frame is an IDR with
// parameter sets; the stream has no periodic GOP and this IDR is created on demand.
// "bitrate <kbps>\n" is the bounded sender-congestion-control control path; it
// only changes the VideoToolbox average bitrate and never touches capture.
private func startKeyframeReader(_ encoder: VideoEncoder) {
  Thread.detachNewThread {
    while let line = readLine(strippingNewline: true) {
      let trimmed = line.trimmingCharacters(in: .whitespacesAndNewlines)
      if trimmed == "keyframe" {
        encoder.requestKeyframe()
        continue
      }
      if trimmed == "cursor off" || trimmed == "cursor on" {
        setCursorVisible(trimmed == "cursor on")
        continue
      }
      let parts = trimmed.split(separator: " ", maxSplits: 1)
      if parts.count == 2, parts[0] == "bitrate", let kbps = Int32(parts[1]) {
        encoder.setBitrate(kbps)
      }
    }
  }
}

private final class ScreenOutput: NSObject, SCStreamOutput {
  private let encoder: VideoEncoder
  private let fps: Int32
  private var timer: DispatchSourceTimer?
  private var latestPixelBuffer: CVPixelBuffer?
  private var latestCaptureWall: TimeInterval = 0
  private var hasNewFrame = false
  private var lastFrameSignature: UInt64 = 0
  private var frameIndex: Int64 = 0
  private var cursorPollTicks: Int64 = 0
  private var lastLiveFrameWall: TimeInterval = 0
  private var lastEncodedWall: TimeInterval = 0
  private var streamStartWall: TimeInterval = 0
  private var loggedLiveFormat = false

  init(encoder: VideoEncoder, fps: Int32) {
    self.encoder = encoder
    self.fps = max(fps, 1)
    super.init()
    let intervalNanos = max(1_000_000, Int(1_000_000_000 / Double(self.fps)))
    let timer = DispatchSource.makeTimerSource(queue: activeSampleQueue)
    timer.schedule(
      deadline: .now(),
      repeating: .nanoseconds(intervalNanos),
      leeway: .milliseconds(1)
    )
    timer.setEventHandler { [weak self] in
      self?.encodeLatestFrame()
    }
    self.timer = timer
    timer.resume()
  }

  deinit {
    timer?.cancel()
  }

  func seed(_ sampleBuffer: CMSampleBuffer?) {
    guard let sampleBuffer, let pixelBuffer = CMSampleBufferGetImageBuffer(sampleBuffer) else {
      return
    }
    helperLog("seed pixel format=\(CVPixelBufferGetPixelFormatType(pixelBuffer))")
    latestPixelBuffer = pixelBuffer
    latestCaptureWall = Date().timeIntervalSince1970
    lastFrameSignature = pixelSignature(pixelBuffer)
    hasNewFrame = true
  }

  @objc(stream:didOutputSampleBuffer:ofType:)
  func stream(
    _ stream: SCStream,
    didOutputSampleBuffer sampleBuffer: CMSampleBuffer,
    of type: SCStreamOutputType
  ) {
    guard type == .screen, CMSampleBufferIsValid(sampleBuffer) else { return }
    // ScreenCaptureKit emits idle/blank sample buffers when the display has not
    // changed. Keep only complete images, but run the chosen cadence from a
    // timer so a static desktop still emits cheap P-frames instead of dropping
    // to 0 fps and tripping the receiver's source-gap recovery.
    if let attachments = CMSampleBufferGetSampleAttachmentsArray(
      sampleBuffer,
      createIfNecessary: false
    ) as? [[SCStreamFrameInfo: Any]],
       let rawStatus = attachments.first?[.status] as? NSNumber,
       let status = SCFrameStatus(rawValue: rawStatus.intValue),
       status != .complete {
      return
    }
    guard let pixelBuffer = CMSampleBufferGetImageBuffer(sampleBuffer) else { return }
    if !loggedLiveFormat {
      loggedLiveFormat = true
      helperLog("live pixel format=\(CVPixelBufferGetPixelFormatType(pixelBuffer))")
    }
    // ScreenCaptureKit can mark frames complete even when the pixels are
    // unchanged (for example while a cursor is blinking or the display is
    // idle). Hash a small luma grid here so the cadence timer can really enter
    // static mode instead of treating every complete sample as new content.
    let signature = pixelSignature(pixelBuffer)
    if signature != 0, signature == lastFrameSignature {
      return
    }
    lastFrameSignature = signature
    latestPixelBuffer = pixelBuffer
    latestCaptureWall = Date().timeIntervalSince1970
    hasNewFrame = true
  }

  /// A cheap content-change fingerprint over a fixed sample grid. The encoder
  /// still sees full-resolution frames; this only decides whether a frame is
  /// new enough to leave the static heartbeat.
  private func pixelSignature(_ pixelBuffer: CVPixelBuffer) -> UInt64 {
    guard CVPixelBufferLockBaseAddress(pixelBuffer, .readOnly) == kCVReturnSuccess else {
      return 0
    }
    defer { CVPixelBufferUnlockBaseAddress(pixelBuffer, .readOnly) }
    var hash: UInt64 = 14_695_981_039_346_656_037
    if CVPixelBufferGetPlaneCount(pixelBuffer) > 0 {
      guard let base = CVPixelBufferGetBaseAddressOfPlane(pixelBuffer, 0) else {
        return 0
      }
      let width = CVPixelBufferGetWidthOfPlane(pixelBuffer, 0)
      let height = CVPixelBufferGetHeightOfPlane(pixelBuffer, 0)
      let rowStride = CVPixelBufferGetBytesPerRowOfPlane(pixelBuffer, 0)
      let stepX = max(1, width / 160)
      let stepY = max(1, height / 120)
      let bytes = base.assumingMemoryBound(to: UInt8.self)
      for y in stride(from: 0, to: height, by: stepY) {
        let row = bytes.advanced(by: y * rowStride)
        for x in stride(from: 0, to: width, by: stepX) {
          hash = (hash ^ UInt64(row[x])) &* 1_099_511_628_211
        }
      }
      return hash
    }
    guard let base = CVPixelBufferGetBaseAddress(pixelBuffer) else { return 0 }
    let width = CVPixelBufferGetWidth(pixelBuffer)
    let height = CVPixelBufferGetHeight(pixelBuffer)
    let rowStride = CVPixelBufferGetBytesPerRow(pixelBuffer)
    let stepX = max(1, width / 160)
    let stepY = max(1, height / 120)
    let bytes = base.assumingMemoryBound(to: UInt8.self)
    for y in stride(from: 0, to: height, by: stepY) {
      let row = bytes.advanced(by: y * rowStride)
      for x in stride(from: 0, to: width, by: stepX) {
        hash = (hash ^ UInt64(row[x * 4])) &* 1_099_511_628_211
      }
    }
    return hash
  }

  private func encodeLatestFrame() {
    // Cursor shape changes at human speed. Poll independently of output
    // cadence: during a static desktop the video timer intentionally drops to
    // a heartbeat, but the pointer artwork should still follow the host.
    cursorPollTicks += 1
    if cursorPollTicks % Int64(max(fps / 2, 1)) == 0 {
      encoder.sendCursorStyleIfChanged()
    }

    guard let pixelBuffer = latestPixelBuffer else { return }
    let now = Date().timeIntervalSince1970
    let isNewFrame = hasNewFrame
    if isNewFrame {
      lastLiveFrameWall = now
    } else if now - lastLiveFrameWall > 0.2 {
      // Keep a 20 fps residual-refresh cadence while the desktop is idle. A
      // 1 fps heartbeat looks attractive for bandwidth, but it exceeds the
      // client's 200 ms sample-builder stall threshold: the receiver flushes
      // fragments and starts requesting recovery IDRs, which looks like a
      // multi-second freeze followed by one-frame-at-a-time video. Twenty
      // frames per second leaves headroom for Wi-Fi jitter, still cuts encode
      // work by 3x on a 60 fps session, and sends only tiny P frames.
      let interval = 0.05
      if now - lastEncodedWall < interval {
        return
      }
    }

    let captureWall: TimeInterval
    if isNewFrame {
      captureWall = latestCaptureWall
      hasNewFrame = false
    } else {
      // A repeated frame is captured now even though its pixels are unchanged.
      // Reporting the repeat time keeps the latency SEI meaningful instead of
      // accumulating the age of the last real screen update.
      captureWall = now
    }
    if streamStartWall == 0 {
      streamStartWall = captureWall
    }
    lastEncodedWall = now
    // Use the capture clock for encoder presentation time. The fixed-index PTS
    // claimed 30/60 fps even while the static heartbeat was slower; this keeps
    // encoder cadence honest and leaves room for variable-rate capture later.
    let presentationTime = CMTime(
      seconds: max(0, captureWall - streamStartWall),
      preferredTimescale: 90_000
    )
    frameIndex += 1
    encoder.encode(
      pixelBuffer,
      presentationTimeStamp: presentationTime,
      captureWall: captureWall
    )
  }
}

private final class StreamDelegate: NSObject, SCStreamDelegate {
  func stream(_ stream: SCStream, didStopWithError error: Error) {
    helperLog("stream stopped: \(error)")
    requestCaptureRestart("stream stopped")
  }
}

private func setCursorVisible(_ visible: Bool) {
  cursorVisible = visible
  guard let configuration = activeConfiguration else { return }
  configuration.showsCursor = visible
  guard let stream = activeStream else { return }
  Task {
    do {
      try await stream.updateConfiguration(configuration)
      helperLog("cursor visible=\(visible)")
    } catch {
      helperLog("cursor update failed: \(error)")
    }
  }
}

private func helperLog(_ message: String) {
  let timestamp = String(format: "%.3f", Date().timeIntervalSince1970)
  FileHandle.standardError.write(Data("anytty-screen-capture: [\(timestamp)] \(message)\n".utf8))
}

private final class VideoEncoder {
  private var session: VTCompressionSession?
  private var vps: Data?
  private var sps: Data?
  private var pps: Data?
  private let codec: VideoCodec
  private let framed: Bool
  private var framedHeaderWritten = false
  private let outputLock = NSLock()
  private let startCode = Data([0x00, 0x00, 0x00, 0x01])
  private let fps: Int64
  private var lastKeyframeRequestWall: TimeInterval = 0
  private var frameCount: Int64 = 0
  private var outputFrames: Int64 = 0
  private var statsFrames: Int64 = 0
  private var statsBytes: Int64 = 0
  private var statsMaxBytes: Int = 0
  private var statsKeyframes: Int64 = 0
  private var statsKeyBytes: Int64 = 0
  private var statsKeyMaxBytes: Int = 0
  private var bitrateKbps: Int32
  private let bitrateLock = NSLock()
  private let timingLock = NSLock()
  private var lastCaptureWall: TimeInterval?
  private let keyframeLock = NSLock()
  private var keyframeRequested = false
  private var lastCursorSignature = 0
  private var lastCursorSentAt: TimeInterval = 0
  private var cursorProbeLogged = false
  private let timingUUID = Data("AnyTTYDESKTOP01\0".utf8)

  init(
    width: Int32,
    height: Int32,
    fps: Int32,
    bitrateKbps: Int32,
    codec: VideoCodec,
    framed: Bool
  ) throws {
    self.fps = Int64(max(fps, 1))
    self.codec = codec
    self.framed = framed
    self.bitrateKbps = max(bitrateKbps, 1)
    // IDRs are on demand: the first frame, a reconnect, or an explicit client
    // recovery request. A periodic high-resolution keyframe spike adds no
    // recovery value on a reliable ordered channel and causes visible hitches
    // when the sender pacer has adapted to a static desktop.
    let callback: VTCompressionOutputCallback = {
      refcon, sourceFrameRefCon, status, infoFlags, sampleBuffer in
      guard
        status == noErr,
        let refcon,
        let sampleBuffer
      else {
        return
      }
      Unmanaged<VideoEncoder>
        .fromOpaque(refcon)
        .takeUnretainedValue()
        .handle(sampleBuffer)
    }
    let specification: [CFString: Any] = [
      kVTVideoEncoderSpecification_EnableHardwareAcceleratedVideoEncoder: true,
    ]
    var created: VTCompressionSession?
    let status = VTCompressionSessionCreate(
      allocator: kCFAllocatorDefault,
      width: width,
      height: height,
      codecType: codec.codecType,
      encoderSpecification: specification as CFDictionary,
      imageBufferAttributes: nil,
      compressedDataAllocator: nil,
      outputCallback: callback,
      refcon: Unmanaged.passUnretained(self).toOpaque(),
      compressionSessionOut: &created
    )
    guard status == noErr, let created else {
      throw NSError(
        domain: "AnyTTYCapture",
        code: Int(status),
        userInfo: [NSLocalizedDescriptionKey: "VTCompressionSessionCreate failed \(status)"]
      )
    }
    session = created
    VTSessionSetProperty(created, key: kVTCompressionPropertyKey_RealTime, value: kCFBooleanTrue)
    VTSessionSetProperty(
      created,
      key: kVTCompressionPropertyKey_AllowFrameReordering,
      value: kCFBooleanFalse
    )
    VTSessionSetProperty(
      created,
      key: kVTCompressionPropertyKey_ProfileLevel,
      value: codec.profileLevel
    )
    let rateStatus = applyRateProperties(created, bitrateKbps: bitrateKbps)
    if rateStatus != noErr {
      helperLog("encoder rate properties failed: \(rateStatus)")
    }
    // Do not rely on the encoder's implicit ~4 s GOP. Low-latency desktop
    // recovery is driven by the client's loss/decoder feedback; a periodic
    // 40-120 KB IDR only disturbs the GCC pacing loop.
    VTSessionSetProperty(
      created,
      key: kVTCompressionPropertyKey_MaxKeyFrameInterval,
      value: NSNumber(value: Int(fps) * 3600)
    )
    VTSessionSetProperty(
      created,
      key: kVTCompressionPropertyKey_MaxKeyFrameIntervalDuration,
      value: NSNumber(value: 3600)
    )
    VTSessionSetProperty(
      created,
      key: kVTCompressionPropertyKey_ExpectedFrameRate,
      value: NSNumber(value: fps)
    )
    VTSessionSetProperty(
      created,
      key: kVTCompressionPropertyKey_MaxFrameDelayCount,
      value: NSNumber(value: 0)
    )
    VTCompressionSessionPrepareToEncodeFrames(created)
  }

  deinit {
    if let session {
      VTCompressionSessionInvalidate(session)
    }
  }

  func requestKeyframe() {
    let now = Date().timeIntervalSince1970
    keyframeLock.lock()
    if now - lastKeyframeRequestWall < 0.5 {
      keyframeLock.unlock()
      return
    }
    lastKeyframeRequestWall = now
    keyframeRequested = true
    keyframeLock.unlock()
    helperLog("client keyframe request received")
  }

  func setBitrate(_ kbps: Int32) {
    let clamped = max(1, min(kbps, 30_000))
    bitrateLock.lock()
    bitrateKbps = clamped
    bitrateLock.unlock()
    guard let session else { return }
    let status = applyRateProperties(session, bitrateKbps: clamped)
    if status == noErr {
      helperLog("encoder bitrate -> \(clamped) kbps")
    } else {
      helperLog("encoder bitrate update failed: \(status)")
    }
  }

  // AverageBitRate alone is a soft long-term target; VideoToolbox can emit a
  // 100-200 KB IDR in one burst. DataRateLimits is a best-effort secondary
  // bound: some hardware encoders ignore it for this profile. Keyframe
  // frequency is controlled by the on-demand GOP above, not by this property.
  private func applyRateProperties(
    _ session: VTCompressionSession,
    bitrateKbps: Int32
  ) -> OSStatus {
    VTSessionSetProperty(
      session,
      key: kVTCompressionPropertyKey_AverageBitRate,
      value: NSNumber(value: Int(bitrateKbps) * 1000)
    )
    let windowSeconds = 1.0
    let windowBytes = Double(bitrateKbps) * 1000.0 / 8.0 * windowSeconds
    return VTSessionSetProperty(
      session,
      key: kVTCompressionPropertyKey_DataRateLimits,
      value: [NSNumber(value: Int(windowBytes)), NSNumber(value: windowSeconds)] as CFArray
    )
  }

  func encode(
    _ pixelBuffer: CVPixelBuffer,
    presentationTimeStamp: CMTime,
    captureWall: TimeInterval
  ) {
    guard let session else { return }
    timingLock.lock()
    lastCaptureWall = captureWall
    timingLock.unlock()
    // Intra refresh is not reliable on every VideoToolbox path. A
    // client-reported decoder drop forces the next frame immediately; the
    // normal GOP is otherwise infinite so a healthy desktop does not pay a
    // periodic keyframe burst.
    keyframeLock.lock()
    let requested = keyframeRequested
    keyframeRequested = false
    keyframeLock.unlock()
    if requested {
      helperLog("forcing client-requested keyframe at frame \(frameCount)")
    }
    // Do not inject a periodic safety IDR. The first frame is an IDR, every
    // reconnect starts a new session with one, and the client asks for a fresh
    // IDR when it detects loss/damage. A timer-driven keyframe on a static
    // desktop can be paced over hundreds of milliseconds when GCC has adapted
    // to the tiny residual bitrate, which looks like a periodic freeze.
    var frameProperties: CFDictionary?
    if requested {
      frameProperties = [
        kVTEncodeFrameOptionKey_ForceKeyFrame: true,
      ] as CFDictionary
    }
    frameCount += 1
    VTCompressionSessionEncodeFrame(
      session,
      imageBuffer: pixelBuffer,
      presentationTimeStamp: presentationTimeStamp,
      duration: .invalid,
      frameProperties: frameProperties,
      sourceFrameRefcon: nil,
      infoFlagsOut: nil
    )
  }

  private func handle(_ sampleBuffer: CMSampleBuffer) {
    guard let format = CMSampleBufferGetFormatDescription(sampleBuffer) else {
      return
    }
    updateParameterSets(format)
    guard let dataBuffer = CMSampleBufferGetDataBuffer(sampleBuffer) else {
      return
    }
    var totalLength = 0
    guard
      CMBlockBufferGetDataPointer(
        dataBuffer,
        atOffset: 0,
        lengthAtOffsetOut: nil,
        totalLengthOut: &totalLength,
        dataPointerOut: nil
      ) == noErr,
      totalLength > 0
    else {
      return
    }
    var bytes = [UInt8](repeating: 0, count: totalLength)
    let copyStatus = bytes.withUnsafeMutableBytes { raw -> OSStatus in
      guard let base = raw.baseAddress else { return -1 }
      return CMBlockBufferCopyDataBytes(
        dataBuffer,
        atOffset: 0,
        dataLength: totalLength,
        destination: base
      )
    }
    guard copyStatus == noErr else { return }

    // Repeat parameter sets on keyframes, not on every P frame. Emitting
    // identical parameter sets before P frames makes some Android MediaCodec
    // implementations reinitialize the sequence and corrupt high-motion
    // frames. Keyframe repetition lets a decoder recover when the first IDR
    // was lost, and is required for an on-demand keyframe to be self-contained.
    let keyframe = containsKeyframe(bytes)
    timingLock.lock()
    let captureWall = lastCaptureWall
    timingLock.unlock()
    let encodeWall = Date().timeIntervalSince1970
    var output = Data()
    if keyframe {
      if codec.isHEVC, let vps, let sps, let pps {
        output.append(startCode)
        output.append(vps)
        output.append(startCode)
        output.append(sps)
        output.append(startCode)
        output.append(pps)
      } else if let sps, let pps {
        output.append(startCode)
        output.append(sps)
        output.append(startCode)
        output.append(pps)
      }
    }
    if let captureWall {
      // Unregistered SEI user data lets the mobile client report capture and
      // encode duration without a second signaling channel. Format:
      // 16-byte UUID + big-endian uint64 captureUs + uint64 encodeUs.
      var payload = Data(timingUUID)
      var captureUs = UInt64(max(0, captureWall * 1_000_000)).bigEndian
      var encodeUs = UInt64(max(0, encodeWall * 1_000_000)).bigEndian
      withUnsafeBytes(of: &captureUs) { payload.append(contentsOf: $0) }
      withUnsafeBytes(of: &encodeUs) { payload.append(contentsOf: $0) }
      output.append(startCode)
      if codec.isHEVC {
        // Prefix SEI NAL: forbidden_zero_bit=0, nal_unit_type=39, layer=0,
        // temporal_id_plus1=1.
        output.append(UInt8(0x4E))
        output.append(UInt8(0x01))
      } else {
        output.append(UInt8(0x06))
      }
      output.append(UInt8(0x05))
      output.append(UInt8(payload.count))
      output.append(payload)
      output.append(UInt8(0x80))
    }
    var offset = 0
    while offset + 4 <= bytes.count {
      let length =
        (UInt32(bytes[offset]) << 24)
        | (UInt32(bytes[offset + 1]) << 16)
        | (UInt32(bytes[offset + 2]) << 8)
        | UInt32(bytes[offset + 3])
      offset += 4
      guard length > 0, Int(length) <= bytes.count - offset else { break }
      output.append(startCode)
      output.append(contentsOf: bytes[offset ..< offset + Int(length)])
      offset += Int(length)
    }
    guard !output.isEmpty else { return }
    outputLock.lock()
    if framed {
      if !framedHeaderWritten {
        FileHandle.standardOutput.write(Data("ATF1".utf8))
        framedHeaderWritten = true
      }
      var length = UInt32(output.count).bigEndian
      withUnsafeBytes(of: &length) { bytes in
        FileHandle.standardOutput.write(Data(bytes))
      }
    }
    FileHandle.standardOutput.write(output)
    outputLock.unlock()

    outputFrames += 1
    statsFrames += 1
    statsBytes += Int64(output.count)
    statsMaxBytes = max(statsMaxBytes, output.count)
    if keyframe {
      statsKeyframes += 1
      statsKeyBytes += Int64(output.count)
      statsKeyMaxBytes = max(statsKeyMaxBytes, output.count)
      helperLog("keyframe output at frame \(frameCount) bytes=\(output.count)")
    }
    let reportEvery = max(fps * 2, 1)
    if outputFrames % reportEvery == 0 {
      let keyAvg = statsKeyframes > 0 ? statsKeyBytes / statsKeyframes : 0
      helperLog(
        "encode stats frames=\(statsFrames) avg_bytes=\(statsBytes / statsFrames) "
          + "max_bytes=\(statsMaxBytes) keyframes=\(statsKeyframes) "
          + "key_avg=\(keyAvg) key_max=\(statsKeyMaxBytes)"
      )
      statsFrames = 0
      statsBytes = 0
      statsMaxBytes = 0
      statsKeyframes = 0
      statsKeyBytes = 0
      statsKeyMaxBytes = 0
    }
  }

  /// Mirror the host's current cursor artwork to the client. The local
  /// pointer overlay keeps input latency low; this message only supplies its
  /// appearance. Send when the image/hotspot changes, and refresh slowly even
  /// when unchanged so a message lost before the data channel opens is retried.
  func sendCursorStyleIfChanged() {
    guard framed else { return }
    // currentSystem is the actual cursor displayed at the host pointer. The
    // app-local `current` cursor is only the helper's own default and would
    // miss colour/size overrides and shape changes in other applications.
    let cursor: NSCursor = NSCursor.currentSystem ?? NSCursor.current
    let image = cursor.image
    let size = image.size
    // Hiding the host cursor for local-overlay mode can make currentSystem
    // expose a transparent 1x1 placeholder. Keeping the last real artwork is
    // essential; otherwise the client pointer blinks between visible and
    // invisible while the helper polls.
    guard size.width >= 2, size.height >= 2,
          let tiff = image.tiffRepresentation
    else {
      if !cursorProbeLogged {
        cursorProbeLogged = true
        helperLog(
          "cursor probe unavailable size=\(size.width)x\(size.height) "
            + "tiff=\(image.tiffRepresentation == nil ? "nil" : "ok")"
        )
      }
      return
    }
    if !cursorProbeLogged {
      cursorProbeLogged = true
      helperLog(
        "cursor probe size=\(size.width)x\(size.height) tiff=\(tiff.count)B "
          + "hotspot=\(cursor.hotSpot.x),\(cursor.hotSpot.y)"
      )
    }

    var hasher = Hasher()
    hasher.combine(tiff)
    hasher.combine(size.width)
    hasher.combine(size.height)
    hasher.combine(cursor.hotSpot.x)
    hasher.combine(cursor.hotSpot.y)
    let signature = hasher.finalize()
    let now = Date().timeIntervalSince1970
    if signature == lastCursorSignature, now - lastCursorSentAt < 3 {
      return
    }
    guard
      let bitmap = NSBitmapImageRep(data: tiff),
      let png = bitmap.representation(using: .png, properties: [:])
    else { return }
    let payload: [String: Any] = [
      "type": "cursorStyle",
      "width": Double(size.width),
      "height": Double(size.height),
      "hotspotX": Double(cursor.hotSpot.x),
      "hotspotY": Double(cursor.hotSpot.y),
      "image": png.base64EncodedString(),
    ]
    guard let json = try? JSONSerialization.data(withJSONObject: payload) else {
      return
    }
    writeCursorStyle(json)
    lastCursorSignature = signature
    lastCursorSentAt = now
    helperLog(
      "cursor style sent size=\(Int(size.width))x\(Int(size.height)) "
        + "hotspot=\(cursor.hotSpot.x),\(cursor.hotSpot.y) png=\(png.count)B"
    )
  }

  private func writeCursorStyle(_ json: Data) {
    let magic = Data("ATCU".utf8)
    outputLock.lock()
    defer { outputLock.unlock() }
    if !framedHeaderWritten {
      FileHandle.standardOutput.write(Data("ATF1".utf8))
      framedHeaderWritten = true
    }
    var length = UInt32(magic.count + json.count).bigEndian
    withUnsafeBytes(of: &length) { bytes in
      FileHandle.standardOutput.write(Data(bytes))
    }
    FileHandle.standardOutput.write(magic)
    FileHandle.standardOutput.write(json)
  }

  private func containsKeyframe(_ bytes: [UInt8]) -> Bool {
    var offset = 0
    while offset + 5 <= bytes.count {
      let length =
        (Int(bytes[offset]) << 24)
        | (Int(bytes[offset + 1]) << 16)
        | (Int(bytes[offset + 2]) << 8)
        | Int(bytes[offset + 3])
      offset += 4
      guard length > 0, length <= bytes.count - offset else { return false }
      if codec.isHEVC {
        let type = (Int(bytes[offset]) >> 1) & 0x3F
        // BLA/IDR/CRA pictures are all random-access points.
        if type >= 16, type <= 21 { return true }
      } else if (bytes[offset] & 0x1F) == 5 {
        return true
      }
      offset += length
    }
    return false
  }

  private func updateParameterSets(_ format: CMFormatDescription) {
    if codec.isHEVC {
      guard vps == nil || sps == nil || pps == nil else { return }
      vps = parameterSet(format, index: 0)
      sps = parameterSet(format, index: 1)
      pps = parameterSet(format, index: 2)
      return
    }
    guard sps == nil || pps == nil else { return }
    sps = parameterSet(format, index: 0)
    pps = parameterSet(format, index: 1)
  }

  private func parameterSet(
    _ format: CMFormatDescription,
    index: Int
  ) -> Data? {
    var pointer: UnsafePointer<UInt8>?
    var size = 0
    var count = 0
    var headerLength: Int32 = 0
    let status: OSStatus
    if codec.isHEVC {
      status = CMVideoFormatDescriptionGetHEVCParameterSetAtIndex(
        format,
        parameterSetIndex: index,
        parameterSetPointerOut: &pointer,
        parameterSetSizeOut: &size,
        parameterSetCountOut: &count,
        nalUnitHeaderLengthOut: &headerLength
      )
    } else {
      status = CMVideoFormatDescriptionGetH264ParameterSetAtIndex(
        format,
        parameterSetIndex: index,
        parameterSetPointerOut: &pointer,
        parameterSetSizeOut: &size,
        parameterSetCountOut: &count,
        nalUnitHeaderLengthOut: &headerLength
      )
    }
    guard status == noErr, let pointer, size > 0 else { return nil }
    return Data(bytes: pointer, count: size)
  }
}
