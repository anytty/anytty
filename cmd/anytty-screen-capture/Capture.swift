import AppKit
import AVFoundation
import CoreGraphics
import CoreMedia
import CoreVideo
import Darwin
import Foundation
import IOKit.pwr_mgt
import Metal
import ScreenCaptureKit
import VideoToolbox

// Load-bearing constraints are tagged INVARIANT (must not be changed casually)
// and GATE (a guard that protects recovery or latency). Each tag records the
// failure or measurement that established it; re-run the matching scenario in
// clients/flutter/docs/remote-desktop.md before changing one.
private protocol DesktopVideoEncoder: AnyObject {
  func requestKeyframe()
  func setBitrate(_ kbps: Int32)
  func sendCursorStyleIfChanged()
  func encode(
    _ pixelBuffer: CVPixelBuffer,
    presentationTimeStamp: CMTime,
    captureWall: TimeInterval
  )
}

private var activeEncoder: DesktopVideoEncoder?
private var activeOutput: ScreenOutput?
private var activeStream: SCStream?
private var activeAudioOutput: AudioCaptureOutput?
private var activeFilter: SCContentFilter?
private var activeConfiguration: SCStreamConfiguration?
private var activeDelegate: StreamDelegate?
private var captureRestartScheduled = false
private var captureRestartAttempts = 0
private var captureWakePollScheduled = false
private var captureWatchdog: DispatchSourceTimer?
private var captureWatchdogInFlight = false
private var captureWatchdogStaleStreak = 0
private var lastCaptureWatchdogRestartWall: TimeInterval = 0
private var captureWatchdogRestartInterval: TimeInterval = 0
private var lastCaptureWatchdogLogWall: TimeInterval = 0
private var cursorVisible = true
// Diagnostic switch: ScreenCaptureKit screenshot requests and a long-lived
// stream share replayd. Disable screenshots to distinguish a stream stall
// from interference caused by our own watchdog fallback.
private let captureScreenshotFallbackEnabled =
  ProcessInfo.processInfo.environment["ANYTTY_CAPTURE_SCREENSHOTS"] != "0"
private let captureWatchdogEnabled =
  ProcessInfo.processInfo.environment["ANYTTY_CAPTURE_WATCHDOG"] != "0"
private let activeSampleQueue = DispatchQueue(
  label: "com.anytty.screen.capture",
  qos: .userInteractive
)
// System audio is written to child fd 3, never to the video stdout stream.
// The pipe protocol is [uint32 BE length]["ATAU"][uint32 BE frames][PCM].
private let audioSampleQueue = DispatchQueue(
  label: "com.anytty.screen.audio"
)
private let audioOutputWriteLock = NSLock()
private var audioOutputFile: FileHandle?
private let audioOutputSampleRate = 48_000
private let audioOutputChannels = 2
private let audioOutputFrameSamples = 960
private let audioFrameMagic = Data("ATAU".utf8)
private let captureRestartQueue = DispatchQueue(
  label: "com.anytty.screen.restart"
)
private let captureWatchdogQueue = DispatchQueue(
  label: "com.anytty.screen.watchdog"
)
private let captureWatchdogLock = NSLock()
private var capturePower: CapturePowerAssertions?
private var captureStateMonitor: DispatchSourceTimer?
private var lastCaptureScreenLocked: Bool?
private var captureDisplayWasAsleep = false
// requestedCaptureDisplayID is the client's selection (0 keeps the legacy
// main-display behavior). captureDisplayID is the concrete display currently
// feeding the stream; it is re-resolved on every restart.
private var requestedCaptureDisplayID: CGDirectDisplayID = 0
private var captureDisplayID: CGDirectDisplayID = 0
private var captureDisplayBounds: CGRect = .zero
private var lastMissingDisplayLogWall: TimeInterval = 0

struct DisplayDescriptor: Codable {
  let id: UInt32
  let name: String
  let x: Int32
  let y: Int32
  let width: Int32
  let height: Int32
  let pixelWidth: Int32
  let pixelHeight: Int32
  let primary: Bool
  let scale: Double
}

struct DisplayListPayload: Codable {
  let displays: [DisplayDescriptor]
}

/// Enumerate displays with CoreGraphics (available without Screen Recording
/// permission) and enrich them with AppKit's localized name/scale. CG bounds
/// are global points with the main display's top-left origin, which is also the
/// coordinate space CGEvent uses for input.
private func listDisplays() -> [DisplayDescriptor] {
  var screensByID: [CGDirectDisplayID: NSScreen] = [:]
  for screen in NSScreen.screens {
    guard
      let number = screen.deviceDescription[
        NSDeviceDescriptionKey("NSScreenNumber")
      ] as? NSNumber
    else { continue }
    screensByID[CGDirectDisplayID(number.uint32Value)] = screen
  }

  var count: UInt32 = 0
  guard
    CGGetOnlineDisplayList(0, nil, &count) == .success,
    count > 0
  else { return [] }
  var displayIDs = [CGDirectDisplayID](repeating: 0, count: Int(count))
  guard CGGetOnlineDisplayList(count, &displayIDs, &count) == .success else {
    return []
  }

  var result: [DisplayDescriptor] = []
  result.reserveCapacity(Int(count))
  for displayID in displayIDs.prefix(Int(count)) {
    let screen = screensByID[displayID]
    let bounds = CGDisplayBounds(displayID)
    var pixelWidth = CGDisplayPixelsWide(displayID)
    var pixelHeight = CGDisplayPixelsHigh(displayID)
    if pixelWidth == 0 || pixelHeight == 0, let screen {
      pixelWidth = Int((screen.frame.width * screen.backingScaleFactor).rounded())
      pixelHeight = Int((screen.frame.height * screen.backingScaleFactor).rounded())
    }
    guard bounds.width > 0, bounds.height > 0 else { continue }
    let name: String
    if #available(macOS 10.15, *), let localized = screen?.localizedName,
      !localized.isEmpty
    {
      name = localized
    } else {
      name = "Display \(displayID)"
    }
    result.append(
      DisplayDescriptor(
        id: displayID,
        name: name,
        x: Int32(bounds.origin.x.rounded()),
        y: Int32(bounds.origin.y.rounded()),
        width: Int32(bounds.width.rounded()),
        height: Int32(bounds.height.rounded()),
        pixelWidth: Int32(pixelWidth),
        pixelHeight: Int32(pixelHeight),
        primary: CGDisplayIsMain(displayID) != 0,
        scale: Double(screen?.backingScaleFactor ?? 1)
      )
    )
  }
  return result
}

private func emitDisplayList() -> Bool {
  do {
    let payload = DisplayListPayload(displays: listDisplays())
    let encoder = JSONEncoder()
    encoder.outputFormatting = [.sortedKeys]
    var data = try encoder.encode(payload)
    data.append(0x0A)
    FileHandle.standardOutput.write(data)
    return true
  } catch {
    helperLog("display list encoding failed: \(error)")
    return false
  }
}

/// Resolve the requested display against ScreenCaptureKit's current catalog.
/// A zero request preserves the legacy main-display path. A non-zero request
/// that is missing returns nil so restart can wait for reconnection instead of
/// silently capturing a different display with mismatched input coordinates.
private func resolveCaptureDisplay(
  _ content: SCShareableContent,
  requested: CGDirectDisplayID
) -> SCDisplay? {
  if requested != 0 {
    return content.displays.first(where: { $0.displayID == requested })
  }
  let mainDisplayID = CGMainDisplayID()
  return content.displays.first(where: { $0.displayID == mainDisplayID })
    ?? content.displays.first
}

private func activeCaptureDisplayID() -> CGDirectDisplayID {
  if captureDisplayID != 0 {
    return captureDisplayID
  }
  return requestedCaptureDisplayID != 0
    ? requestedCaptureDisplayID
    : CGMainDisplayID()
}

enum VideoCodec: String {
  case h264
  case hevc
  case pyrowave

  var codecType: CMVideoCodecType {
    switch self {
    case .h264: return kCMVideoCodecType_H264
    case .hevc, .pyrowave: return kCMVideoCodecType_HEVC
    }
  }

  var isHEVC: Bool { self == .hevc }

  var profileLevel: CFString {
    switch self {
    case .h264: return kVTProfileLevel_H264_High_AutoLevel
    case .hevc, .pyrowave: return kVTProfileLevel_HEVC_Main_AutoLevel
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
  let displayID: UInt32
  let audio: Bool
  // 0 runs until the host closes the pipe. A positive value is a self-terminating
  // benchmark/smoke-test mode, used to exercise the encoder without a host.
  let duration: TimeInterval

  static func parse() -> CaptureOptions? {
    var width: Int32 = 1280
    var height: Int32 = 720
    var fps: Int32 = 30
    var bitrateKbps: Int32 = 8000
    var codec: VideoCodec = .h264
    var framed = false
    var displayID: UInt32 = 0
    var audio = false
    var duration: TimeInterval = 0
    var arguments = Array(CommandLine.arguments.dropFirst())
    while !arguments.isEmpty {
      let key = arguments.removeFirst()
      if key == "-framed" {
        framed = true
        continue
      }
      if key == "-audio" {
        audio = true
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
      case "-display-id":
        guard let parsed = UInt32(value), parsed > 0 else { return nil }
        displayID = parsed
      case "-duration":
        guard let parsed = TimeInterval(value), parsed > 0 else { return nil }
        duration = parsed
      case "-codec":
        switch value.lowercased() {
        case "h264", "avc":
          codec = .h264
        case "h265", "hevc":
          codec = .hevc
        case "pyrowave", "pyro":
          codec = .pyrowave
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
      framed: framed,
      displayID: displayID,
      audio: audio,
      duration: duration
    )
  }
}

@main
struct AnyTTYScreenCapture {
  static func main() async {
    // Display discovery must not require Screen Recording permission or start
    // a capture stream: the endpoint calls it while building its SDP offer.
    if CommandLine.arguments.contains("-list-displays") {
      if emitDisplayList() {
        return
      }
      exit(1)
    }
    guard let options = CaptureOptions.parse() else {
      fail("usage: anytty-screen-capture -width W -height H -fps F -bitrate KBPS [-codec h264|hevc|pyrowave] [-framed] [-display-id ID] [-audio] [-duration SECONDS] | -list-displays")
      return
    }
    requestedCaptureDisplayID = CGDirectDisplayID(options.displayID)
    do {
      let preflight = CGPreflightScreenCaptureAccess()
      if !preflight {
        let granted = CGRequestScreenCaptureAccess()
        if !granted {
          fail("Screen Recording permission is required for anytty-screen-capture")
          return
        }
      }
      // INVARIANT: an idle display is not capturable, and a display that sleeps
      // due to inactivity also locks the session on many Macs. Hold the same
      // power assertions a native remote-desktop host does for the lifetime of
      // this capture helper, and periodically declare user activity so an idle
      // screen does not silently turn a live session into a frozen still.
      // Removing these assertions reintroduces the "video frozen, input works"
      // state after the first idle timeout.
      capturePower = CapturePowerAssertions()
      lastCaptureScreenLocked = captureScreenIsLocked()
      helperLog("capture state: screenLocked=\(lastCaptureScreenLocked == true)")
      startCaptureStateMonitor()
      let content = try await SCShareableContent.current
      guard
        let display = resolveCaptureDisplay(
          content,
          requested: requestedCaptureDisplayID
        )
      else {
        if requestedCaptureDisplayID != 0 {
          fail("selected display \(requestedCaptureDisplayID) is not available")
        } else {
          fail("no display is available for capture")
        }
        return
      }
      captureDisplayID = display.displayID
      captureDisplayBounds = CGDisplayBounds(display.displayID)
      helperLog(
        "capturing display id=\(captureDisplayID) bounds=" +
          "\(Int(captureDisplayBounds.width))x\(Int(captureDisplayBounds.height)) " +
          "origin=\(Int(captureDisplayBounds.minX)),\(Int(captureDisplayBounds.minY))"
      )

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
      configuration.scalesToFit = true
      if #available(macOS 14.0, *) {
        // Avoid unnecessary 2x Retina supersampling + downscale inside replayd
        // when the requested output fits within the display's logical points.
        let logicalWidth = Int(display.width)
        configuration.captureResolution = Int(options.width) > logicalWidth ? .best : .nominal
      }
      // INVARIANT: keep free-buffer headroom. Do not lower this back to 2 to
      // "save latency": VideoToolbox retains captured buffers asynchronously,
      // and a two-buffer pool made ScreenCaptureKit stop delivering complete
      // samples after idle periods while the input channel stayed alive.
      // queueDepth is pool capacity, not a FIFO: the live path keeps only the
      // newest frame. Measured at 30 fps: callback -> encoder submit p50 0.1 ms
      // / p95 6 ms; seven queued frames would be 233 ms and is not observed.
      configuration.queueDepth = 7

      // System audio is opt-in from the endpoint command. It uses a separate
      // child pipe (fd 3) so audio writes can never block the video stdout
      // path. A missing fd or a missing permission is logged explicitly and
      // leaves video capture running.
      var audioOutput: AudioCaptureOutput?
      if options.audio {
        if !options.framed {
          log("audio capture disabled: -framed is required for the fd 3 frame protocol")
        } else if fcntl(3, F_GETFD) == -1 {
          log("audio capture disabled: child fd 3 is not connected")
        } else {
          audioOutputFile = FileHandle(fileDescriptor: 3, closeOnDealloc: false)
          let output = AudioCaptureOutput()
          activeAudioOutput = output
          audioOutput = output
          configuration.capturesAudio = true
          configuration.excludesCurrentProcessAudio = true
          configuration.sampleRate = audioOutputSampleRate
          configuration.channelCount = audioOutputChannels
          log(
            "audio capture enabled: 48000 Hz stereo s16, 20 ms frames, " +
              "excludesCurrentProcessAudio=true"
          )
        }
      }
      if audioOutput == nil {
        configuration.capturesAudio = false
      }

      let encoder: DesktopVideoEncoder
      if options.codec == .pyrowave {
        encoder = try PyroWaveEncoder(
          width: options.width,
          height: options.height,
          fps: options.fps,
          bitrateKbps: options.bitrateKbps,
          framed: options.framed
        )
      } else {
        encoder = try VideoEncoder(
          width: options.width,
          height: options.height,
          fps: options.fps,
          bitrateKbps: options.bitrateKbps,
          codec: options.codec,
          framed: options.framed
        )
      }
      startKeyframeReader(encoder)
      let output = ScreenOutput(encoder: encoder, fps: options.fps)
      if captureScreenshotFallbackEnabled {
        if let seed = await captureScreenshot(
          filter: filter,
          configuration: configuration
        ) {
          activeSampleQueue.sync { output.seed(seed) }
        } else {
          // A live SCStream frame will seed the cadence shortly after start.
          log("initial screenshot unavailable or timed out")
        }
      }
      let delegate = StreamDelegate()
      let stream = SCStream(
        filter: filter,
        configuration: configuration,
        delegate: delegate
      )
      activeEncoder = encoder
      activeOutput = output
      activeFilter = filter
      activeConfiguration = configuration
      activeDelegate = delegate
      activeStream = stream
      activeSampleQueue.sync { output.setStream(stream) }
      try stream.addStreamOutput(
        output,
        type: .screen,
        sampleHandlerQueue: activeSampleQueue
      )
      if let audioOutput {
        audioOutput.setStream(stream)
        do {
          try stream.addStreamOutput(
            audioOutput,
            type: .audio,
            sampleHandlerQueue: audioSampleQueue
          )
        } catch {
          log("audio output unavailable: \(error)")
          audioOutput.disable("addStreamOutput failed: \(error)")
        }
      }
      try await stream.startCapture()
      audioOutput?.expectBuffers(for: stream)
      installCaptureRecoveryObservers()
      startCaptureWatchdog()
      let application = NSApplication.shared
      application.setActivationPolicy(.accessory)
      if options.duration > 0 {
        log("capture duration=\(options.duration)s")
        // AppKit's run loop does not reliably drain the main dispatch queue in
        // this process, so use a run-loop timer for the benchmark deadline.
        let timer = Timer(timeInterval: options.duration, repeats: false) { _ in
          log("capture duration reached; exiting")
          exit(0)
        }
        RunLoop.main.add(timer, forMode: .common)
      }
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
    NSWorkspace.screensDidSleepNotification,
    NSWorkspace.didWakeNotification,
    NSWorkspace.sessionDidBecomeActiveNotification,
    NSWorkspace.sessionDidResignActiveNotification,
    // Switching Spaces can leave the display stream attached to the old
    // compositor surface without delivering an error. Restarting on the
    // notification loses a few frames, but avoids a permanently stale image.
    NSWorkspace.activeSpaceDidChangeNotification,
  ]
  for name in wakeNames {
    center.addObserver(forName: name, object: nil, queue: nil) { note in
      requestCaptureRestart("workspace \(note.name.rawValue)")
    }
  }
  CGDisplayRegisterReconfigurationCallback(displayReconfigured, nil)
}

/// ScreenCaptureKit has a second silent failure mode that is not covered by
/// the delegate or the wake notifications: it can keep the last complete frame
/// while the display content changes. The cadence timer then repeats that old
/// image at the idle heartbeat rate, so the phone looks frozen even though the
/// input channel still works.
///
/// Take a cheap screenshot every couple of seconds only when no new live frame
/// has arrived. If the screenshot differs from the last encoded pixels, feed it
/// into the normal encoder immediately and restart the stream to restore the
/// full frame rate. If it is identical the desktop is genuinely static and the
/// existing idle heartbeat is correct.
private func beginCaptureWatchdogCheck() -> Bool {
  captureWatchdogLock.lock()
  defer { captureWatchdogLock.unlock() }
  if captureWatchdogInFlight { return false }
  captureWatchdogInFlight = true
  return true
}

private func endCaptureWatchdogCheck() {
  captureWatchdogLock.lock()
  captureWatchdogInFlight = false
  captureWatchdogLock.unlock()
}

private func resetCaptureWatchdogBackoff() {
  captureWatchdogLock.lock()
  captureWatchdogStaleStreak = 0
  captureWatchdogRestartInterval = 0
  captureWatchdogLock.unlock()
}

/// Returns the stale streak and whether this refresh is allowed to restart the
/// stream. Repeated restarts cannot beat another application that holds an
/// exclusive display capture, so keep a screenshot fallback alive and back off
/// instead of forcing an IDR every two seconds.
private func noteCaptureWatchdogStale(
  now: TimeInterval,
  canRestart: Bool
) -> (Int, Bool) {
  captureWatchdogLock.lock()
  defer { captureWatchdogLock.unlock() }
  captureWatchdogStaleStreak += 1
  guard canRestart,
        now - lastCaptureWatchdogRestartWall >= captureWatchdogRestartInterval
  else {
    return (captureWatchdogStaleStreak, false)
  }
  lastCaptureWatchdogRestartWall = now
  captureWatchdogRestartInterval = captureWatchdogRestartInterval == 0
    ? 60
    : min(300, captureWatchdogRestartInterval * 2)
  return (captureWatchdogStaleStreak, true)
}

private func startCaptureStateMonitor() {
  guard captureStateMonitor == nil else { return }
  let timer = DispatchSource.makeTimerSource(queue: captureWatchdogQueue)
  timer.schedule(
    deadline: .now() + 0.5,
    repeating: .seconds(1),
    leeway: .milliseconds(100)
  )
  timer.setEventHandler {
    captureStateTick()
  }
  captureStateMonitor = timer
  timer.resume()
}

private func captureStateTick() {
  let displayID = activeCaptureDisplayID()
  if CGDisplayIsAsleep(displayID) != 0 {
    if !captureDisplayWasAsleep {
      captureDisplayWasAsleep = true
      helperLog("display asleep; requesting wake for the remote session")
    }
    capturePower?.declareActivity(force: true)
    return
  }
  if captureDisplayWasAsleep {
    captureDisplayWasAsleep = false
    helperLog("display awake")
    capturePower?.declareActivity(force: true)
    requestCaptureRestart("display wake monitor")
  }
  let locked = captureScreenIsLocked()
  if lastCaptureScreenLocked != locked {
    lastCaptureScreenLocked = locked
    helperLog("screen lock state changed locked=\(locked)")
    // ScreenCaptureKit can keep the old surface after the lock transition and
    // never deliver another complete frame. Rebuild rather than waiting for a
    // notification that may arrive after the stream has already gone silent.
    capturePower?.declareActivity(force: true)
    requestCaptureRestart(locked ? "screen locked" : "screen unlocked")
    return
  }
  capturePower?.declareActivity()
}

private func captureScreenIsLocked() -> Bool {
  guard let session = CGSessionCopyCurrentDictionary() as? [String: Any] else {
    return false
  }
  return session["CGSSessionScreenIsLocked"] as? Bool ?? false
}

private func startCaptureWatchdog() {
  guard captureScreenshotFallbackEnabled,
        captureWatchdogEnabled,
        captureWatchdog == nil
  else { return }
  let timer = DispatchSource.makeTimerSource(queue: captureWatchdogQueue)
  timer.schedule(
    deadline: .now() + 1.0,
    repeating: .seconds(2),
    leeway: .milliseconds(200)
  )
  timer.setEventHandler {
    captureWatchdogTick()
  }
  captureWatchdog = timer
  timer.resume()
}

private func captureWatchdogTick() {
  guard CGDisplayIsAsleep(activeCaptureDisplayID()) == 0 else { return }
  guard let output = activeOutput else { return }
  let now = Date().timeIntervalSince1970
  // GATE: a healthy static desktop can be silent for seconds. Only a frame
  // older than 1.5 s starts watchdog work, and a stream with a callback in the
  // last 5 s is still live, so it must be refreshed rather than restarted.
  // Tightening these values turns normal pauses into keyframe restarts.
  let (stale, streamLive) = activeSampleQueue.sync {
    (
      output.isStale(now: now, after: 1.5),
      // A static desktop can legitimately produce no callbacks for several
      // seconds. Only treat a long silent period as a dead stream; otherwise
      // a normal pause between user actions would force a keyframe restart.
      output.hasRecentStreamCallback(now: now, within: 5.0)
    )
  }
  guard stale else {
    resetCaptureWatchdogBackoff()
    return
  }

  guard beginCaptureWatchdogCheck() else { return }
  guard let filter = activeFilter, let configuration = activeConfiguration else {
    endCaptureWatchdogCheck()
    return
  }
  Task {
    defer { endCaptureWatchdogCheck() }
    do {
      guard let shot = await captureScreenshot(
        filter: filter,
        configuration: configuration
      ) else {
        throw NSError(
          domain: "AnyTTYCapture",
          code: -2,
          userInfo: [NSLocalizedDescriptionKey: "screenshot timed out"]
        )
      }
      let refreshed = activeSampleQueue.sync {
        output.refreshIfStale(
          shot,
          after: 1.5,
          now: Date().timeIntervalSince1970
        )
      }
      if refreshed {
        let refreshedAt = Date().timeIntervalSince1970
        let (streak, shouldRestart) = noteCaptureWatchdogStale(
          now: refreshedAt,
          canRestart: !streamLive
        )
        if refreshedAt - lastCaptureWatchdogLogWall >= 15 || shouldRestart {
          lastCaptureWatchdogLogWall = refreshedAt
          helperLog(
            "capture watchdog refreshed stale frame (streak=\(streak), " +
              "streamLive=\(streamLive)); " +
              (streamLive
                ? "stream is alive, screenshot-only refresh"
                : "another screen-capture app may be blocking ScreenCaptureKit")
          )
        }
        if shouldRestart {
          requestCaptureRestart("capture watchdog silent stream")
        }
      } else if now - lastCaptureWatchdogLogWall >= 15 {
        lastCaptureWatchdogLogWall = now
        let age = activeSampleQueue.sync {
          output.liveFrameAge(now: Date().timeIntervalSince1970)
        }
        helperLog(
          "capture watchdog: no live frame for \(String(format: "%.1f", age))s, screenshot unchanged"
        )
      }
    } catch {
      helperLog("capture watchdog screenshot failed: \(error)")
      requestCaptureRestart("capture watchdog screenshot failed")
    }
  }
}

private let displayReconfigured: CGDisplayReconfigurationCallBack = { _, flags, _ in
  // A moved/resized/retargeted display changes the SCContentFilter surface and
  // the input point bounds. Restart for geometry changes too, not just for
  // plug/unplug; otherwise the stream can keep a stale compositor surface.
  let relevant: CGDisplayChangeSummaryFlags = [
    .addFlag, .removeFlag, .movedFlag, .setMainFlag, .setModeFlag,
    .desktopShapeChangedFlag,
  ]
  if !flags.intersection(relevant).isEmpty {
    requestCaptureRestart("display reconfiguration")
  }
}

private func requestCaptureRestart(_ reason: String) {
  captureRestartQueue.async {
    guard activeOutput != nil else { return }
    // While the display is asleep SCShareableContent can fail or block for the
    // whole sleep interval. Poll for wake instead of occupying the restart
    // slot with a task that cannot create a display filter yet.
    if CGDisplayIsAsleep(activeCaptureDisplayID()) != 0 {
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
  if CGDisplayIsAsleep(activeCaptureDisplayID()) != 0 {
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
    // A selected display can disappear between offer creation and a restart.
    // Keep the last frame and retry; silently switching to the main display
    // would stream a different screen while input still maps to the selected
    // display's bounds.
    guard
      let display = resolveCaptureDisplay(
        content,
        requested: requestedCaptureDisplayID
      )
    else {
      let now = Date().timeIntervalSince1970
      if now - lastMissingDisplayLogWall >= 5 {
        lastMissingDisplayLogWall = now
        helperLog(
          "capture restart deferred: selected display " +
            "\(requestedCaptureDisplayID) is unavailable"
        )
      }
      scheduleCaptureRestartRetry()
      return
    }
    captureDisplayID = display.displayID
    captureDisplayBounds = CGDisplayBounds(display.displayID)
    let filter = SCContentFilter(display: display, excludingWindows: [])
    activeFilter = filter
    let stream = SCStream(
      filter: filter,
      configuration: configuration,
      delegate: delegate
    )
    // From this point on the old stream's late callbacks are ignored, so a
    // seed or a new live frame cannot be overwritten by the previous surface.
    activeSampleQueue.sync { output.setStream(stream) }
    let audioOutput = activeAudioOutput
    audioOutput?.setStream(stream)
    // Seed the cadence from the current compositor image before starting the
    // new stream. If ScreenCaptureKit starts on a blank/old surface (common
    // immediately after a display wake or Space switch), the client gets a
    // current frame now instead of waiting for the watchdog to notice.
    if captureScreenshotFallbackEnabled {
      if let seed = await captureScreenshot(
        filter: filter,
        configuration: configuration
      ) {
        activeSampleQueue.sync { output.seed(seed) }
        helperLog("capture restart seeded fresh frame")
      } else {
        helperLog("capture restart seed unavailable or timed out")
      }
    }
    try stream.addStreamOutput(
      output,
      type: .screen,
      sampleHandlerQueue: activeSampleQueue
    )
    if let audioOutput {
      do {
        try stream.addStreamOutput(
          audioOutput,
          type: .audio,
          sampleHandlerQueue: audioSampleQueue
        )
      } catch {
        helperLog("audio output unavailable after restart: \(error)")
        audioOutput.disable("addStreamOutput after restart failed: \(error)")
      }
    }
    try await stream.startCapture()
    audioOutput?.expectBuffers(for: stream)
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
private func startKeyframeReader(_ encoder: DesktopVideoEncoder) {
  Thread.detachNewThread {
    while let line = readLine(strippingNewline: true) {
      let trimmed = line.trimmingCharacters(in: .whitespacesAndNewlines)
      if trimmed == "keyframe" {
        encoder.requestKeyframe()
        activeOutput?.triggerImmediateEncode()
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
  private let encoder: DesktopVideoEncoder
  private let fps: Int32
  private let stateLock = NSLock()
  private let encodeQueue = DispatchQueue(
    label: "com.anytty.screen.encode",
    qos: .userInteractive
  )
  private let cursorQueue = DispatchQueue(
    label: "com.anytty.screen.cursor",
    qos: .utility
  )
  private var timer: DispatchSourceTimer?
  private var cursorTimer: DispatchSourceTimer?
  private var currentStream: SCStream?
  // latestPixelBuffer / hasNewFrame / capture timing are shared between the
  // ScreenCaptureKit callback queue and the independent encoder cadence queue.
  private var latestPixelBuffer: CVPixelBuffer?
  private var latestCaptureWall: TimeInterval = 0
  private var lastStreamCallbackWall: TimeInterval = 0
  private var latestCursorPoint: CGPoint?
  private var hasNewFrame = false
  private var forceEncodePending = false
  private var delayedEncodeScheduled = false
  private var frameIndex: Int64 = 0
  private var lastLiveFrameWall: TimeInterval = 0
  private var captureAgeSamples: [Double] = []
  private var lastCaptureAgeLogWall: TimeInterval = 0
  private var lastEncodedWall: TimeInterval = 0
  private var nextEncodeWall: TimeInterval = 0
  private var streamStartWall: TimeInterval = 0
  private var loggedLiveFormat = false
  private var streamCallbackCount: Int64 = 0
  private var ignoredStreamCallbackCount: Int64 = 0
  private var streamCompleteCount: Int64 = 0
  private var streamStatusCounts: [Int: Int] = [:]
  private var lastStreamStatusLogWall: TimeInterval = 0

  init(encoder: DesktopVideoEncoder, fps: Int32) {
    self.encoder = encoder
    self.fps = max(fps, 1)
    super.init()
    // Event-driven capture mirrors Windows DXGI: live .complete callbacks drive
    // encoding directly via encodeQueue. This calm 100 ms timer only emits a
    // low-overhead idle keepalive (2 fps) when the desktop is static so we
    // don't waste GPU/CPU or wake the encoder 60 times/sec on an idle screen.
    let timer = DispatchSource.makeTimerSource(queue: encodeQueue)
    timer.schedule(
      deadline: .now() + .milliseconds(100),
      repeating: .milliseconds(100),
      leeway: .milliseconds(10)
    )
    timer.setEventHandler { [weak self] in
      self?.encodeLatestFrame()
    }
    self.timer = timer
    timer.resume()

    // Poll cursor artwork on a separate utility queue so AppKit/PNG conversion
    // never stalls video frame submission on encodeQueue.
    let cTimer = DispatchSource.makeTimerSource(queue: cursorQueue)
    cTimer.schedule(
      deadline: .now() + .milliseconds(250),
      repeating: .milliseconds(500),
      leeway: .milliseconds(50)
    )
    cTimer.setEventHandler { [weak self] in
      self?.encoder.sendCursorStyleIfChanged()
    }
    self.cursorTimer = cTimer
    cTimer.resume()
  }

  deinit {
    timer?.cancel()
    cursorTimer?.cancel()
  }

  func triggerImmediateEncode() {
    stateLock.lock()
    forceEncodePending = true
    stateLock.unlock()
    encodeQueue.async { [weak self] in
      self?.encodeLatestFrame()
    }
  }

  // Stream identity and diagnostics are confined to activeSampleQueue.
  // Frame/cadence state shared with the encoder timer is protected by stateLock.
  func setStream(_ stream: SCStream?) {
    currentStream = stream
    streamCallbackCount = 0
    ignoredStreamCallbackCount = 0
    streamCompleteCount = 0
    streamStatusCounts = [:]
    lastStreamStatusLogWall = 0
    stateLock.lock()
    lastStreamCallbackWall = 0
    stateLock.unlock()
  }

  func seed(_ sampleBuffer: CMSampleBuffer?) {
    guard let sampleBuffer, let pixelBuffer = CMSampleBufferGetImageBuffer(sampleBuffer) else {
      return
    }
    let now = Date().timeIntervalSince1970
    let cursor = captureCursorPoint(for: pixelBuffer)
    helperLog("seed pixel format=\(CVPixelBufferGetPixelFormatType(pixelBuffer))")
    stateLock.lock()
    latestPixelBuffer = pixelBuffer
    latestCaptureWall = now
    latestCursorPoint = cursor
    lastLiveFrameWall = now
    hasNewFrame = true
    stateLock.unlock()
  }

  func isStale(now: TimeInterval, after threshold: TimeInterval) -> Bool {
    stateLock.lock()
    defer { stateLock.unlock() }
    guard latestPixelBuffer != nil else { return true }
    return lastLiveFrameWall == 0 || now - lastLiveFrameWall >= threshold
  }

  func liveFrameAge(now: TimeInterval) -> TimeInterval {
    stateLock.lock()
    defer { stateLock.unlock() }
    guard lastLiveFrameWall > 0 else { return .infinity }
    return max(0, now - lastLiveFrameWall)
  }

  /// A stream that still sends idle/blank samples is alive even when the
  /// desktop is static, so a changed screenshot is only cursor/clock noise.
  /// Restarting in that case used to force an IDR every few seconds at 60 fps.
  func hasRecentStreamCallback(now: TimeInterval, within: TimeInterval) -> Bool {
    stateLock.lock()
    defer { stateLock.unlock() }
    return lastStreamCallbackWall > 0 && now - lastStreamCallbackWall <= within
  }

  /// Used by the watchdog after taking a current screenshot. A live stream
  /// frame may have arrived while the screenshot was in flight, in which case
  /// the screenshot is redundant and must not cause a restart.
  func refreshIfStale(
    _ sampleBuffer: CMSampleBuffer,
    after threshold: TimeInterval,
    now: TimeInterval
  ) -> Bool {
    guard let pixelBuffer = CMSampleBufferGetImageBuffer(sampleBuffer) else {
      return false
    }
    stateLock.lock()
    let previous = latestPixelBuffer
    let previousCursor = latestCursorPoint
    let wasStale = previous == nil ||
      lastLiveFrameWall == 0 ||
      now - lastLiveFrameWall >= threshold
    stateLock.unlock()
    guard wasStale else { return false }

    // Ignore the pointer region. A real desktop update (a new terminal line,
    // a window change, scrolling) moves far more of the sampled grid than a
    // cursor. This distinction matters at 60 fps: ScreenCaptureKit can stop
    // emitting even idle callbacks for a static display, and a hash-only
    // comparison would restart the stream forever on cursor motion.
    let currentCursor = captureCursorPoint(for: pixelBuffer)
    var excluded: [CGPoint] = []
    if let previousCursor { excluded.append(previousCursor) }
    if let currentCursor { excluded.append(currentCursor) }
    let difference = previous.map {
      pixelDifference($0, pixelBuffer, excluding: excluded)
    } ?? 1.0
    guard difference >= 0.0005 else { return false }
    helperLog("capture watchdog content difference=\(String(format: "%.4f", difference))")

    stateLock.lock()
    defer { stateLock.unlock() }
    // Re-check after the comparison: a live stream frame may have arrived in
    // the meantime.
    guard latestPixelBuffer == nil ||
      lastLiveFrameWall == 0 ||
      now - lastLiveFrameWall >= threshold
    else {
      return false
    }
    latestPixelBuffer = pixelBuffer
    latestCaptureWall = now
    latestCursorPoint = currentCursor
    lastLiveFrameWall = now
    hasNewFrame = true
    return true
  }

  @objc(stream:didOutputSampleBuffer:ofType:)
  func stream(
    _ stream: SCStream,
    didOutputSampleBuffer sampleBuffer: CMSampleBuffer,
    of type: SCStreamOutputType
  ) {
    // A stopped stream's final callbacks can arrive after the replacement has
    // been seeded and started. Ignoring them prevents an old surface from
    // overwriting the fresh frame with stale pixels.
    streamCallbackCount += 1
    let statusNow = Date().timeIntervalSince1970
    if stream !== currentStream {
      ignoredStreamCallbackCount += 1
      logStreamStatusIfDue(statusNow)
      return
    }
    stateLock.lock()
    lastStreamCallbackWall = statusNow
    stateLock.unlock()
    guard type == .screen, CMSampleBufferIsValid(sampleBuffer) else { return }
    // GATE: only .complete samples may replace the live image. ScreenCaptureKit
    // emits idle/blank buffers when the display has not changed; feeding those
    // to the encoder would blank the desktop. Static cadence is handled later
    // by the heartbeat, never by accepting an incomplete surface.
    if let attachments = CMSampleBufferGetSampleAttachmentsArray(
      sampleBuffer,
      createIfNecessary: false
    ) as? [[SCStreamFrameInfo: Any]],
       let rawStatus = attachments.first?[.status] as? NSNumber,
       let status = SCFrameStatus(rawValue: rawStatus.intValue),
       status != .complete {
      streamStatusCounts[status.rawValue, default: 0] += 1
      logStreamStatusIfDue(statusNow)
      return
    }
    streamCompleteCount += 1
    guard let pixelBuffer = CMSampleBufferGetImageBuffer(sampleBuffer) else { return }
    if !loggedLiveFormat {
      loggedLiveFormat = true
      helperLog("live pixel format=\(CVPixelBufferGetPixelFormatType(pixelBuffer))")
    }
    // INVARIANT: a complete sample is the only signal ScreenCaptureKit gives
    // us that the display changed. Never reintroduce sampled-pixel-hash
    // dropping: a small terminal line or scrollbar can change the visible
    // desktop while the hash grid stays identical, which leaves the encoder
    // repeating an old frame forever. Static mode is driven by the absence of
    // complete samples, not by a synthetic fingerprint.
    // Avoid per-frame CGEvent IPC calls on the hot ScreenCaptureKit callback;
    // the watchdog computes cursor exclusions on demand only when stale.
    stateLock.lock()
    latestPixelBuffer = pixelBuffer
    latestCaptureWall = statusNow
    lastLiveFrameWall = statusNow
    hasNewFrame = true
    stateLock.unlock()
    // INVARIANT: encode from the capture callback through encodeQueue; the
    // timer is heartbeat-only. Waiting for the next timer tick cost 16-19 ms
    // p50 (33 ms p95) at 30 fps. Encoding inline on the capture queue instead
    // silences ScreenCaptureKit when VideoToolbox blocks. Measured with this
    // split: capture callback -> submit p50 0.1 ms, p95 6 ms.
    encodeQueue.async { [weak self] in
      self?.encodeLatestFrame()
    }
    logStreamStatusIfDue(statusNow)
  }

  private func logStreamStatusIfDue(_ now: TimeInterval) {
    guard now - lastStreamStatusLogWall >= 5 else { return }
    lastStreamStatusLogWall = now
    helperLog(
      "capture stream callbacks=\(streamCallbackCount) ignored=\(ignoredStreamCallbackCount) " +
        "complete=\(streamCompleteCount) statuses=\(streamStatusCounts)"
    )
  }

  /// Ratio of sampled pixels that changed materially between two frames.
  /// This is deliberately coarse: the watchdog only needs to distinguish a
  /// real desktop update from cursor/clock noise before spending a keyframe.
  private func captureCursorPoint(for pixelBuffer: CVPixelBuffer) -> CGPoint? {
    // The cursor point is in capture pixels, so use the bounds of the display
    // actually feeding this stream. Using the main display would misplace the
    // masked cursor region (and the watchdog comparison) on a secondary screen.
    let bounds = captureDisplayBounds.width > 0 && captureDisplayBounds.height > 0
      ? captureDisplayBounds
      : CGDisplayBounds(CGMainDisplayID())
    guard bounds.width > 0, bounds.height > 0,
          let event = CGEvent(source: nil)
    else {
      return nil
    }
    let point = event.location
    guard bounds.contains(point) else { return nil }
    return CGPoint(
      x: (point.x - bounds.minX) / bounds.width * CGFloat(CVPixelBufferGetWidth(pixelBuffer)),
      y: (point.y - bounds.minY) / bounds.height * CGFloat(CVPixelBufferGetHeight(pixelBuffer))
    )
  }

  private func pixelDifference(
    _ first: CVPixelBuffer,
    _ second: CVPixelBuffer,
    excluding cursorPoints: [CGPoint]
  ) -> Double {
    guard CVPixelBufferGetWidth(first) == CVPixelBufferGetWidth(second),
          CVPixelBufferGetHeight(first) == CVPixelBufferGetHeight(second),
          CVPixelBufferGetPlaneCount(first) == CVPixelBufferGetPlaneCount(second)
    else {
      return 1
    }
    guard CVPixelBufferLockBaseAddress(first, .readOnly) == kCVReturnSuccess else {
      return 1
    }
    guard CVPixelBufferLockBaseAddress(second, .readOnly) == kCVReturnSuccess else {
      CVPixelBufferUnlockBaseAddress(first, .readOnly)
      return 1
    }
    defer {
      CVPixelBufferUnlockBaseAddress(second, .readOnly)
      CVPixelBufferUnlockBaseAddress(first, .readOnly)
    }

    var changed = 0
    var total = 0
    if CVPixelBufferGetPlaneCount(first) > 0 {
      guard let baseA = CVPixelBufferGetBaseAddressOfPlane(first, 0),
            let baseB = CVPixelBufferGetBaseAddressOfPlane(second, 0)
      else {
        return 1
      }
      let width = min(
        CVPixelBufferGetWidthOfPlane(first, 0),
        CVPixelBufferGetWidthOfPlane(second, 0)
      )
      let height = min(
        CVPixelBufferGetHeightOfPlane(first, 0),
        CVPixelBufferGetHeightOfPlane(second, 0)
      )
      let strideA = CVPixelBufferGetBytesPerRowOfPlane(first, 0)
      let strideB = CVPixelBufferGetBytesPerRowOfPlane(second, 0)
      let stepX = max(1, width / 160)
      let stepY = max(1, height / 120)
      let bytesA = baseA.assumingMemoryBound(to: UInt8.self)
      let bytesB = baseB.assumingMemoryBound(to: UInt8.self)
      for y in stride(from: 0, to: height, by: stepY) {
        let rowA = bytesA.advanced(by: y * strideA)
        let rowB = bytesB.advanced(by: y * strideB)
        for x in stride(from: 0, to: width, by: stepX) {
          if isMaskedCursorSample(x: x, y: y, by: cursorPoints) { continue }
          total += 1
          if abs(Int(rowA[x]) - Int(rowB[x])) > 8 {
            changed += 1
          }
        }
      }
      return total > 0 ? Double(changed) / Double(total) : 0
    }

    guard let baseA = CVPixelBufferGetBaseAddress(first),
          let baseB = CVPixelBufferGetBaseAddress(second)
    else {
      return 1
    }
    let width = min(CVPixelBufferGetWidth(first), CVPixelBufferGetWidth(second))
    let height = min(CVPixelBufferGetHeight(first), CVPixelBufferGetHeight(second))
    let strideA = CVPixelBufferGetBytesPerRow(first)
    let strideB = CVPixelBufferGetBytesPerRow(second)
    let stepX = max(1, width / 160)
    let stepY = max(1, height / 120)
    let bytesA = baseA.assumingMemoryBound(to: UInt8.self)
    let bytesB = baseB.assumingMemoryBound(to: UInt8.self)
    for y in stride(from: 0, to: height, by: stepY) {
      let rowA = bytesA.advanced(by: y * strideA)
      let rowB = bytesB.advanced(by: y * strideB)
      for x in stride(from: 0, to: width, by: stepX) {
        if isMaskedCursorSample(x: x, y: y, by: cursorPoints) { continue }
        total += 1
        if abs(Int(rowA[x * 4]) - Int(rowB[x * 4])) > 8 {
          changed += 1
        }
      }
    }
    return total > 0 ? Double(changed) / Double(total) : 0
  }

  private func isMaskedCursorSample(
    x: Int,
    y: Int,
    by cursorPoints: [CGPoint]
  ) -> Bool {
    let radius: CGFloat = 56
    for point in cursorPoints {
      let dx = CGFloat(x) - point.x
      let dy = CGFloat(y) - point.y
      if dx * dx + dy * dy <= radius * radius {
        return true
      }
    }
    return false
  }

  private func encodeLatestFrame() {
    let now = Date().timeIntervalSince1970
    stateLock.lock()
    guard let pixelBuffer = latestPixelBuffer else {
      stateLock.unlock()
      return
    }
    let isNewFrame = hasNewFrame
    let isForced = forceEncodePending
    let frameInterval = 1.0 / Double(max(fps, 1))
    if isForced {
      forceEncodePending = false
    } else if isNewFrame {
      lastLiveFrameWall = now
      // Windows-parity deadline pacing: if ScreenCaptureKit delivered slightly
      // early, schedule one coalesced encode right at nextEncodeWall instead
      // of dropping the frame until a coarse timer tick.
      if nextEncodeWall > now {
        let delay = nextEncodeWall - now
        if !delayedEncodeScheduled {
          delayedEncodeScheduled = true
          stateLock.unlock()
          encodeQueue.asyncAfter(deadline: .now() + delay) { [weak self] in
            guard let self else { return }
            self.stateLock.lock()
            self.delayedEncodeScheduled = false
            self.stateLock.unlock()
            self.encodeLatestFrame()
          }
          return
        }
        stateLock.unlock()
        return
      }
    } else if now - lastLiveFrameWall >= 0.5 {
      // Static desktop keepalive (2 fps, matching Windows's low-overhead idle
      // heartbeat) keeps decoders alive without wasting 20 fps of GPU/CPU work.
      if now - lastEncodedWall < 0.5 {
        stateLock.unlock()
        return
      }
    } else {
      // No new frame and not idle yet: the capture callback owns encoding.
      stateLock.unlock()
      return
    }

    let captureWall: TimeInterval
    if isNewFrame {
      captureWall = latestCaptureWall
      hasNewFrame = false
      captureAgeSamples.append(max(0, (now - captureWall) * 1000))
      if captureAgeSamples.count > 300 {
        captureAgeSamples.removeFirst(captureAgeSamples.count - 300)
      }
    } else {
      captureWall = now
    }
    if streamStartWall == 0 {
      streamStartWall = captureWall
    }
    lastEncodedWall = now
    nextEncodeWall = now + frameInterval * 0.85
    let presentationTime = CMTime(
      seconds: max(0, captureWall - streamStartWall),
      preferredTimescale: 90_000
    )
    frameIndex += 1
    stateLock.unlock()
    logCaptureAgeIfDue(now: now)
    // VideoToolbox runs outside the state lock and outside the capture queue.
    encoder.encode(
      pixelBuffer,
      presentationTimeStamp: presentationTime,
      captureWall: captureWall
    )
  }

  private func logCaptureAgeIfDue(now: TimeInterval) {
    guard now - lastCaptureAgeLogWall >= 5,
          captureAgeSamples.count >= 10
    else { return }
    lastCaptureAgeLogWall = now
    let sorted = captureAgeSamples.sorted()
    let p50 = sorted[sorted.count / 2]
    let p95 = sorted[min(sorted.count - 1, Int(Double(sorted.count) * 0.95))]
    helperLog(
      "capture age ms p50=\(String(format: "%.1f", p50)) " +
        "p95=\(String(format: "%.1f", p95)) " +
        "max=\(String(format: "%.1f", sorted.last ?? 0)) " +
        "n=\(captureAgeSamples.count)"
    )
    captureAgeSamples.removeAll(keepingCapacity: true)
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

/// Hold the macOS power assertions used by native remote-desktop hosts while
/// this capture helper is alive. `caffeinate -d -i -u` only declares activity
/// once; a long session then trips the idle display-sleep / lock timer and
/// ScreenCaptureKit stops producing frames. Declaring user activity is also
/// how a sleeping display is woken without injecting a synthetic key.
private final class CapturePowerAssertions {
  private var assertionIDs: [IOPMAssertionID] = []
  private var lastActivityWall: TimeInterval = 0

  init() {
    let types: [CFString] = [
      kIOPMAssertionTypePreventUserIdleDisplaySleep as CFString,
      kIOPMAssertionTypePreventUserIdleSystemSleep as CFString,
      kIOPMAssertionTypePreventSystemSleep as CFString,
    ]
    for type in types {
      var id: IOPMAssertionID = 0
      let status = IOPMAssertionCreateWithName(
        type,
        IOPMAssertionLevel(kIOPMAssertionLevelOn),
        "AnyTTY: remote session active" as CFString,
        &id
      )
      if status == kIOReturnSuccess {
        assertionIDs.append(id)
      } else {
        helperLog("power assertion \(type) failed: \(status)")
      }
    }
    declareActivity(force: true)
  }

  /// Throttled `IOPMAssertionDeclareUserActivity`, equivalent to a local
  /// keyboard/mouse event for the idle timer. It does not unlock a locked
  /// screen; it prevents an idle lock and wakes a sleeping display.
  func declareActivity(force: Bool = false) {
    let now = Date().timeIntervalSince1970
    guard force || now - lastActivityWall >= 30 else { return }
    lastActivityWall = now
    var id: IOPMAssertionID = 0
    let status = IOPMAssertionDeclareUserActivity(
      "AnyTTY: remote session active" as CFString,
      kIOPMUserActiveLocal,
      &id
    )
    if status != kIOReturnSuccess {
      helperLog("declare user activity failed: \(status)")
    }
  }

  deinit {
    for id in assertionIDs {
      IOPMAssertionRelease(id)
    }
    assertionIDs.removeAll()
  }
}

/// GATE: `SCScreenshotManager` is asynchronous and has no built-in deadline.
/// If replayd is already wedged, an unbounded await also wedges the watchdog
/// and prevents recovery. Race it with this 2 s timeout and let the caller
/// restart the stream when no snapshot arrives. Never make this await
/// unbounded.
private func captureScreenshot(
  filter: SCContentFilter,
  configuration: SCStreamConfiguration,
  timeout: TimeInterval = 0.25
) async -> CMSampleBuffer? {
  // SCScreenshotManager has no cancellation parameter. Racing it with a
  // structured-concurrency child is not a deadline: withTaskGroup waits for
  // the screenshot child even after cancelAll(). Use the completion-handler
  // API and a one-shot continuation so a wedged replayd cannot delay first
  // video/recovery. Late completions are deliberately ignored.
  let deadline = DispatchTime.now() + max(0.05, timeout)
  let lock = NSLock()
  var finished = false
  return await withCheckedContinuation {
    (continuation: CheckedContinuation<CMSampleBuffer?, Never>) in
    let finish: (CMSampleBuffer?) -> Void = { sample in
      lock.lock()
      if finished {
        lock.unlock()
        return
      }
      finished = true
      lock.unlock()
      continuation.resume(returning: sample)
    }
    let timer = DispatchWorkItem { finish(nil) }
    DispatchQueue.global(qos: .userInitiated).asyncAfter(
      deadline: deadline,
      execute: timer
    )
    SCScreenshotManager.captureSampleBuffer(
      contentFilter: filter,
      configuration: configuration
    ) { sample, error in
      timer.cancel()
      if let error {
        helperLog("screenshot failed: \(error)")
      }
      finish(sample)
    }
  }
}

private func helperLog(_ message: String) {
  let timestamp = String(format: "%.3f", Date().timeIntervalSince1970)
  FileHandle.standardError.write(Data("anytty-screen-capture: [\(timestamp)] \(message)\n".utf8))
}

/// Converts ScreenCaptureKit system-audio sample buffers to the host's fixed
/// 20 ms / 48 kHz / stereo signed-16 format and writes them to child fd 3.
///
/// ScreenCaptureKit may deliver float32 PCM (interleaved or planar) and buffer
/// sizes that are not multiples of 960 frames, so this class owns both the
/// AVAudioConverter format conversion and the partial-frame accumulator. All
/// mutable state is confined to `audioSampleQueue`.
private final class AudioCaptureOutput: NSObject, SCStreamOutput {
  private let targetFormat = AVAudioFormat(
    commonFormat: .pcmFormatInt16,
    sampleRate: Double(audioOutputSampleRate),
    channels: AVAudioChannelCount(audioOutputChannels),
    interleaved: true
  )!
  private var currentStream: SCStream?
  private var converter: AVAudioConverter?
  private var converterSourceFormat: AVAudioFormat?
  private var pending: [Int16] = []
  private var bufferCount: Int64 = 0
  private var framesEmitted: Int64 = 0
  private var bytesEmitted: Int64 = 0
  private var lastLogWall: TimeInterval = 0
  private var loggedFirstBuffer = false
  private var disabledReason: String?

  func setStream(_ stream: SCStream?) {
    audioSampleQueue.sync {
      currentStream = stream
      pending.removeAll(keepingCapacity: true)
      converter = nil
      converterSourceFormat = nil
      bufferCount = 0
      loggedFirstBuffer = false
      disabledReason = nil
    }
  }

  /// Must already be running on `audioSampleQueue`.
  private func disableOnQueue(_ reason: String) {
    guard disabledReason == nil else { return }
    disabledReason = reason
    helperLog("audio capture disabled: \(reason)")
  }

  func disable(_ reason: String) {
    audioSampleQueue.sync { disableOnQueue(reason) }
  }

  /// ScreenCaptureKit can start successfully but deliver no audio buffers when
  /// the process lacks System Audio Recording permission. Make that failure
  /// explicit instead of leaving the phone silently muted.
  func expectBuffers(for stream: SCStream) {
    var baseline: Int64 = 0
    audioSampleQueue.sync { baseline = bufferCount }
    audioSampleQueue.asyncAfter(deadline: .now() + 3.0) { [weak self, weak stream] in
      guard let self, let stream else { return }
      guard self.currentStream === stream else { return }
      guard self.bufferCount == baseline else { return }
      helperLog(
        "audio capture: no audio buffers after 3s; grant System Audio Recording " +
          "permission in System Settings > Privacy & Security (screen recording " +
          "alone may not include system audio)"
      )
    }
  }

  @objc(stream:didOutputSampleBuffer:ofType:)
  func stream(
    _ stream: SCStream,
    didOutputSampleBuffer sampleBuffer: CMSampleBuffer,
    of type: SCStreamOutputType
  ) {
    guard type == .audio else { return }
    guard stream === currentStream else { return }
    guard disabledReason == nil else { return }
    guard CMSampleBufferIsValid(sampleBuffer),
          CMSampleBufferDataIsReady(sampleBuffer)
    else { return }
    let frameCount = CMSampleBufferGetNumSamples(sampleBuffer)
    guard frameCount > 0,
          frameCount <= Int(Int32.max),
          let formatDescription = CMSampleBufferGetFormatDescription(sampleBuffer)
    else { return }
    let sourceFormat = AVAudioFormat(cmAudioFormatDescription: formatDescription)
    guard sourceFormat.channelCount > 0, sourceFormat.sampleRate > 0 else {
      return
    }
    guard let input = AVAudioPCMBuffer(
      pcmFormat: sourceFormat,
      frameCapacity: AVAudioFrameCount(frameCount)
    ) else {
      helperLog("audio capture: could not allocate input PCM buffer")
      return
    }
    input.frameLength = AVAudioFrameCount(frameCount)
    let copyStatus = CMSampleBufferCopyPCMDataIntoAudioBufferList(
      sampleBuffer,
      at: 0,
      frameCount: Int32(frameCount),
      into: input.mutableAudioBufferList
    )
    guard copyStatus == noErr else {
      helperLog("audio capture: PCM copy failed status=\(copyStatus)")
      return
    }

    if sourceFormat.commonFormat == .pcmFormatInt16,
       sourceFormat.sampleRate == Double(audioOutputSampleRate),
       sourceFormat.channelCount == AVAudioChannelCount(audioOutputChannels),
       sourceFormat.isInterleaved,
       let data = input.int16ChannelData?[0] {
      appendSamples(data, count: Int(input.frameLength) * audioOutputChannels)
    } else {
      guard convertAndAppend(input, sourceFormat: sourceFormat) else { return }
    }

    bufferCount += 1
    if !loggedFirstBuffer {
      loggedFirstBuffer = true
      helperLog(
        "audio capture active format=\(sourceFormat.commonFormat.rawValue) " +
          "rate=\(Int(sourceFormat.sampleRate)) " +
          "channels=\(sourceFormat.channelCount) " +
          "interleaved=\(sourceFormat.isInterleaved) " +
          "frames=\(frameCount)"
      )
    }
    logStatsIfDue()
  }

  private func convertAndAppend(
    _ input: AVAudioPCMBuffer,
    sourceFormat: AVAudioFormat
  ) -> Bool {
    if converter == nil || converterSourceFormat?.isEqual(sourceFormat) != true {
      guard let created = AVAudioConverter(from: sourceFormat, to: targetFormat) else {
        disableOnQueue("AVAudioConverter could not convert \(sourceFormat) to 48 kHz stereo s16")
        return false
      }
      converter = created
      converterSourceFormat = sourceFormat
      helperLog("audio capture converter created for \(sourceFormat)")
    }
    guard let converter else { return false }
    let ratio = targetFormat.sampleRate / sourceFormat.sampleRate
    let capacity = AVAudioFrameCount(
      (Double(input.frameLength) * ratio).rounded(.up)
    ) + 64
    guard let output = AVAudioPCMBuffer(
      pcmFormat: targetFormat,
      frameCapacity: capacity
    ) else {
      helperLog("audio capture: could not allocate converted PCM buffer")
      return false
    }
    var supplied = false
    var conversionError: NSError?
    let status = converter.convert(to: output, error: &conversionError) { _, outStatus in
      if supplied {
        outStatus.pointee = .noDataNow
        return nil
      }
      supplied = true
      outStatus.pointee = .haveData
      return input
    }
    if status == .error || conversionError != nil {
      helperLog(
        "audio capture conversion failed: " +
          (conversionError?.localizedDescription ?? "\(status)")
      )
      return false
    }
    guard output.frameLength > 0, let data = output.int16ChannelData?[0] else {
      return false
    }
    appendSamples(data, count: Int(output.frameLength) * audioOutputChannels)
    return true
  }

  private func appendSamples(_ data: UnsafePointer<Int16>, count: Int) {
    guard count > 0 else { return }
    pending.append(contentsOf: UnsafeBufferPointer(start: data, count: count))
    let frameInterleaved = audioOutputFrameSamples * audioOutputChannels
    while pending.count >= frameInterleaved {
      let chunk = Array(pending[0..<frameInterleaved])
      pending.removeFirst(frameInterleaved)
      writeFrame(chunk)
    }
  }

  private func writeFrame(_ samples: [Int16]) {
    guard let file = audioOutputFile, disabledReason == nil else { return }
    var payload = audioFrameMagic
    var frames = UInt32(audioOutputFrameSamples).bigEndian
    withUnsafeBytes(of: &frames) { payload.append(contentsOf: $0) }
    var pcm = Data(count: samples.count * MemoryLayout<Int16>.size)
    pcm.withUnsafeMutableBytes { destination in
      samples.withUnsafeBytes { source in
        destination.copyBytes(from: source)
      }
    }
    payload.append(pcm)

    var length = UInt32(payload.count).bigEndian
    var framed = Data()
    withUnsafeBytes(of: &length) { framed.append(contentsOf: $0) }
    framed.append(payload)
    audioOutputWriteLock.lock()
    file.write(framed)
    audioOutputWriteLock.unlock()
    framesEmitted += 1
    bytesEmitted += Int64(payload.count)
  }

  private func logStatsIfDue() {
    let now = Date().timeIntervalSince1970
    guard now - lastLogWall >= 5 else { return }
    lastLogWall = now
    helperLog(
      "audio stats buffers=\(bufferCount) frames=\(framesEmitted) " +
        "bytes=\(bytesEmitted) pending_samples=\(pending.count)"
    )
  }
}

private final class PyroWaveEncoder: DesktopVideoEncoder {
  private enum EncodePath: String {
    case gpu
    case cpu
  }

  private enum GPUEncodeOutcome {
    case success(submitMs: Double, waitMs: Double, packetCount: Int)
    case unavailable(String)
    case failure(String)
  }

  private var device: pyrowave_device?
  private var encoder: pyrowave_encoder?
  private let framed: Bool
  private let fps: Int32
  private let width: Int32
  private let height: Int32
  private let forceCPU: Bool
  private let outputLock = NSLock()
  private let stateLock = NSLock()
  private var bitrateKbps: Int32
  private var framedHeaderWritten = false
  private var frameCount: Int64 = 0
  private var statsFrames: Int64 = 0
  private var statsBytes: Int64 = 0
  private var statsMaxFrame = 0
  private var statsGPU = 0
  private var statsCPU = 0
  private var statsGPUSubmitMs = 0.0
  private var statsGPUWaitMs = 0.0
  private var statsPacketizeMs = 0.0
  private var statsStartedWall = Date().timeIntervalSince1970
  private var statsLastWall = Date().timeIntervalSince1970
  private var encodeAgeSamples: [Double] = []
  private var lastEncodeAgeLogWall: TimeInterval = 0
  private let packetBoundary = 4 << 20
  private let outputMagic = Data("PYW1".utf8)
  private var gpuDisabledReason: String?
  private var loggedInputFormat = false
  private var loggedCPUFallback = false
  private var loggedFirstFrames = 0

  init(width: Int32, height: Int32, fps: Int32, bitrateKbps: Int32, framed: Bool) throws {
    self.width = width
    self.height = height
    self.fps = max(fps, 1)
    self.bitrateKbps = max(bitrateKbps, 1)
    self.framed = framed
    // Escape hatch for A/B measurements. The default is the zero-copy path:
    // ScreenCaptureKit's NV12 IOSurface is imported as Metal textures and read
    // directly by the encoder, with no CPU readback or upload.
    self.forceCPU = ProcessInfo.processInfo.environment["ANYTTY_PYROWAVE_CPU"] == "1"

    let mtl = MTLCreateSystemDefaultDevice()
    guard let mtl, pyrowave_device_is_supported(Unmanaged.passUnretained(mtl).toOpaque()) else {
      throw NSError(
        domain: "AnyTTYCapture",
        code: -1,
        userInfo: [NSLocalizedDescriptionKey: "PyroWave Metal device is unavailable"]
      )
    }
    var create = pyrowave_device_create_info()
    create.mtl_device = Unmanaged.passUnretained(mtl).toOpaque()
    var createdDevice: pyrowave_device?
    let deviceStatus = pyrowave_device_create(&create, &createdDevice)
    guard deviceStatus == PYROWAVE_SUCCESS, let createdDevice else {
      throw NSError(
        domain: "AnyTTYCapture",
        code: Int(deviceStatus.rawValue),
        userInfo: [NSLocalizedDescriptionKey: "PyroWave device create failed \(deviceStatus.rawValue)"]
      )
    }
    device = createdDevice

    var info = pyrowave_encoder_create_info()
    info.device = createdDevice
    info.width = width
    info.height = height
    info.chroma = PYROWAVE_CHROMA_SUBSAMPLING_420
    var createdEncoder: pyrowave_encoder?
    let encoderStatus = pyrowave_encoder_create(&info, &createdEncoder)
    guard encoderStatus == PYROWAVE_SUCCESS, let createdEncoder else {
      pyrowave_device_destroy(createdDevice)
      device = nil
      throw NSError(
        domain: "AnyTTYCapture",
        code: Int(encoderStatus.rawValue),
        userInfo: [NSLocalizedDescriptionKey: "PyroWave encoder create failed \(encoderStatus.rawValue)"]
      )
    }
    encoder = createdEncoder
    helperLog(
      "PyroWave encoder ready width=\(width) height=\(height) fps=\(fps) " +
        "path=\(forceCPU ? "cpu-forced" : "gpu-zero-copy")"
    )
  }

  deinit {
    if let encoder {
      pyrowave_encoder_destroy(encoder)
    }
    if let device {
      pyrowave_device_destroy(device)
    }
  }

  func requestKeyframe() {
    // Every PyroWave frame is intra-coded, so recovery is automatic.
  }

  func sendCursorStyleIfChanged() {
    // PyroWave carries video only; the Android client draws its own pointer.
  }

  func setBitrate(_ kbps: Int32) {
    stateLock.lock()
    bitrateKbps = max(1, min(kbps, 100_000))
    stateLock.unlock()
    helperLog("PyroWave bitrate -> \(max(1, min(kbps, 100_000))) kbps")
  }

  private func maximumBitstreamSize() -> Int {
    stateLock.lock()
    let kbps = bitrateKbps
    stateLock.unlock()
    let fps = max(Int(self.fps), 1)
    let bytesPerFrame = (Int(kbps) * 1000 / 8) / fps
    return max(64 << 10, min(4 << 20, bytesPerFrame * 2))
  }

  private func pixelFormatName(_ format: OSType) -> String {
    let bytes = [
      UInt8((format >> 24) & 0xff),
      UInt8((format >> 16) & 0xff),
      UInt8((format >> 8) & 0xff),
      UInt8(format & 0xff),
    ]
    return String(bytes: bytes, encoding: .ascii) ?? "0x\(String(format: "%08x", format))"
  }

  private func logInputFormat(_ pixelBuffer: CVPixelBuffer) {
    guard !loggedInputFormat else { return }
    loggedInputFormat = true
    let format = CVPixelBufferGetPixelFormatType(pixelBuffer)
    let fullRange = format == kCVPixelFormatType_420YpCbCr8BiPlanarFullRange
    var detail = "PyroWave input pixel_format=\(pixelFormatName(format)) (\(format)) " +
      "full_range=\(fullRange) planes=\(CVPixelBufferGetPlaneCount(pixelBuffer)) " +
      "\(CVPixelBufferGetWidth(pixelBuffer))x\(CVPixelBufferGetHeight(pixelBuffer))"
    if let surfaceRef = CVPixelBufferGetIOSurface(pixelBuffer) {
      let surface = surfaceRef.takeUnretainedValue()
      let planes = IOSurfaceGetPlaneCount(surface)
      detail += " surface_planes=\(planes)"
      for plane in 0..<planes {
        detail += " plane\(plane)=\(IOSurfaceGetWidthOfPlane(surface, plane))x" +
          "\(IOSurfaceGetHeightOfPlane(surface, plane))@" +
          "\(IOSurfaceGetBytesPerRowOfPlane(surface, plane))" +
          "/bpe\(IOSurfaceGetBytesPerElementOfPlane(surface, plane))"
      }
    } else {
      detail += " surface=missing"
    }
    if let matrix = CVBufferCopyAttachment(pixelBuffer, kCVImageBufferYCbCrMatrixKey, nil) {
      detail += " ycbcr_matrix=\(matrix)"
    }
    helperLog(detail)
    if !fullRange {
      helperLog(
        "PyroWave warning: capture surface is not full-range 420f; " +
          "the Android decoder assumes full-range BT.601"
      )
    }
  }

  /// Submits one frame from ScreenCaptureKit's NV12 IOSurface. The pixel buffer
  /// and its IOSurface are kept alive across submission and the packet query;
  /// an earlier version passed an unretained/incorrect pointer here and crashed
  /// in IOSurfaceGetPlaneCount on the first live frame.
  private func encodeGPUFrame(
    _ encoder: pyrowave_encoder,
    _ pixelBuffer: CVPixelBuffer
  ) -> GPUEncodeOutcome {
    guard let surfaceRef = CVPixelBufferGetIOSurface(pixelBuffer) else {
      return .unavailable("screen capture buffer has no IOSurface")
    }
    let surface = surfaceRef.takeUnretainedValue()

    // Validate the biplanar layout the Metal wrapper is about to assume. A
    // mismatch here used to be discovered inside PyroWave with an invalid
    // pointer, so keep these checks explicit and fail over to CPU.
    let planeCount = IOSurfaceGetPlaneCount(surface)
    guard planeCount == 2 else {
      return .failure("expected biplanar NV12 surface, got \(planeCount) planes")
    }
    let lumaWidth = IOSurfaceGetWidthOfPlane(surface, 0)
    let lumaHeight = IOSurfaceGetHeightOfPlane(surface, 0)
    let chromaWidth = IOSurfaceGetWidthOfPlane(surface, 1)
    let chromaHeight = IOSurfaceGetHeightOfPlane(surface, 1)
    guard lumaWidth == Int(width), lumaHeight == Int(height),
          chromaWidth == Int(width) / 2, chromaHeight == Int(height) / 2
    else {
      return .failure(
        "surface planes are \(lumaWidth)x\(lumaHeight)/\(chromaWidth)x\(chromaHeight), " +
          "encoder expects \(width)x\(height)/\(width / 2)x\(height / 2)"
      )
    }
    let lumaStride = IOSurfaceGetBytesPerRowOfPlane(surface, 0)
    let chromaStride = IOSurfaceGetBytesPerRowOfPlane(surface, 1)
    guard IOSurfaceGetBytesPerElementOfPlane(surface, 0) == 1,
          IOSurfaceGetBytesPerElementOfPlane(surface, 1) == 2,
          lumaStride >= Int(width),
          chromaStride >= chromaWidth * 2
    else {
      return .failure(
        "surface is not 8-bit NV12 (luma bpe=\(IOSurfaceGetBytesPerElementOfPlane(surface, 0)) " +
          "stride=\(lumaStride), chroma bpe=\(IOSurfaceGetBytesPerElementOfPlane(surface, 1)) " +
          "stride=\(chromaStride))"
      )
    }

    var input = pyrowave_gpu_input()
    input.planes.0 = Unmanaged.passUnretained(surface).toOpaque()
    input.planes.1 = nil
    input.planes.2 = nil
    var rate = pyrowave_rate_control()
    rate.maximum_bitstream_size = maximumBitstreamSize()

    // `surface` is only read to form the pointer above, so explicitly extend
    // both its lifetime and the pixel buffer's through the blocking packet
    // query. Metal retains the wrapping textures, and the pixel buffer retains
    // the IOSurface, but making that contract explicit prevents ARC from
    // releasing the last reference before the GPU has consumed it.
    return withExtendedLifetime((pixelBuffer, surface)) {
      let submitStart = Date().timeIntervalSince1970
      let encodeStatus = pyrowave_encoder_encode_gpu(encoder, &input, &rate)
      let submitMs = (Date().timeIntervalSince1970 - submitStart) * 1000
      guard encodeStatus == PYROWAVE_SUCCESS else {
        return .failure("encode_gpu status=\(encodeStatus.rawValue)")
      }

      var packetCount = 0
      let waitStart = Date().timeIntervalSince1970
      let countStatus = pyrowave_encoder_compute_num_packets(
        encoder,
        packetBoundary,
        &packetCount
      )
      let waitMs = (Date().timeIntervalSince1970 - waitStart) * 1000
      guard countStatus == PYROWAVE_SUCCESS, packetCount > 0 else {
        return .failure(
          "packet count status=\(countStatus.rawValue) count=\(packetCount)"
        )
      }
      return .success(submitMs: submitMs, waitMs: waitMs, packetCount: packetCount)
    }
  }

  private func encodeCPUFrame(
    _ encoder: pyrowave_encoder,
    _ pixelBuffer: CVPixelBuffer
  ) -> Int? {
    guard CVPixelBufferLockBaseAddress(pixelBuffer, .readOnly) == kCVReturnSuccess else {
      helperLog("PyroWave CPU fallback: CVPixelBufferLockBaseAddress failed")
      return nil
    }
    defer { CVPixelBufferUnlockBaseAddress(pixelBuffer, .readOnly) }
    guard
      let luma = CVPixelBufferGetBaseAddressOfPlane(pixelBuffer, 0),
      let chroma = CVPixelBufferGetBaseAddressOfPlane(pixelBuffer, 1)
    else {
      helperLog("PyroWave CPU fallback: missing plane base address")
      return nil
    }
    let lumaStride = CVPixelBufferGetBytesPerRowOfPlane(pixelBuffer, 0)
    let chromaStride = CVPixelBufferGetBytesPerRowOfPlane(pixelBuffer, 1)
    var cpu = pyrowave_cpu_buffer()
    cpu.format = PYROWAVE_CPU_BUFFER_FORMAT_NV12
    cpu.width = width
    cpu.height = height
    cpu.data.0 = luma
    cpu.data.1 = chroma
    cpu.data.2 = nil
    cpu.row_stride_in_bytes.0 = lumaStride
    cpu.row_stride_in_bytes.1 = chromaStride
    cpu.row_stride_in_bytes.2 = 0
    cpu.plane_size_in_bytes.0 = lumaStride * Int(height)
    cpu.plane_size_in_bytes.1 = chromaStride * Int(height / 2)
    cpu.plane_size_in_bytes.2 = 0

    var rate = pyrowave_rate_control()
    rate.maximum_bitstream_size = maximumBitstreamSize()
    let encodeStatus = pyrowave_encoder_encode_cpu(encoder, &cpu, &rate)
    guard encodeStatus == PYROWAVE_SUCCESS else {
      helperLog("PyroWave CPU encode failed status=\(encodeStatus.rawValue)")
      return nil
    }
    var packetCount = 0
    let countStatus = pyrowave_encoder_compute_num_packets(
      encoder,
      packetBoundary,
      &packetCount
    )
    guard countStatus == PYROWAVE_SUCCESS, packetCount > 0 else {
      helperLog(
        "PyroWave CPU packet count failed status=\(countStatus.rawValue) " +
          "count=\(packetCount)"
      )
      return nil
    }
    return packetCount
  }

  func encode(
    _ pixelBuffer: CVPixelBuffer,
    presentationTimeStamp: CMTime,
    captureWall: TimeInterval
  ) {
    guard let encoder else { return }
    guard CVPixelBufferIsPlanar(pixelBuffer), CVPixelBufferGetPlaneCount(pixelBuffer) >= 2 else {
      helperLog("PyroWave frame is not biplanar NV12; skipping")
      return
    }
    guard CVPixelBufferGetWidth(pixelBuffer) == Int(width),
          CVPixelBufferGetHeight(pixelBuffer) == Int(height)
    else {
      helperLog(
        "PyroWave frame is \(CVPixelBufferGetWidth(pixelBuffer))x" +
          "\(CVPixelBufferGetHeight(pixelBuffer)), encoder expects \(width)x\(height); skipping"
      )
      return
    }
    logInputFormat(pixelBuffer)

    let started = Date().timeIntervalSince1970
    var path: EncodePath = .cpu
    var packetCount = 0
    var gpuSubmitMs = 0.0
    var gpuWaitMs = 0.0

    let gpuBlocked = forceCPU || gpuDisabledReason != nil
    if !gpuBlocked {
      switch encodeGPUFrame(encoder, pixelBuffer) {
      case .success(let submitMs, let waitMs, let count):
        path = .gpu
        gpuSubmitMs = submitMs
        gpuWaitMs = waitMs
        packetCount = count
      case .unavailable(let reason):
        if !loggedCPUFallback {
          loggedCPUFallback = true
          helperLog("PyroWave GPU path unavailable (\(reason)); using CPU upload")
        }
      case .failure(let reason):
        gpuDisabledReason = reason
        helperLog("PyroWave GPU path disabled: \(reason); using CPU upload")
      }
    }

    if path == .cpu {
      guard let count = encodeCPUFrame(encoder, pixelBuffer) else { return }
      packetCount = count
    }

    // The packed payload is bounded by the rate-control target plus the
    // sequence header. The previous `packetCount * packetBoundary` allocation
    // reserved 4 MiB per frame at the common single-packet setting.
    let target = maximumBitstreamSize()
    var bitstream = [UInt8](repeating: 0, count: min(16 << 20, max(128 << 10, target * 2 + 4096)))
    let packets = UnsafeMutablePointer<pyrowave_packet>.allocate(capacity: packetCount)
    defer { packets.deallocate() }
    var outPackets = 0
    var packetStatus = PYROWAVE_ERROR_GENERIC
    let packetizeStart = Date().timeIntervalSince1970
    for _ in 0..<2 {
      outPackets = packetCount
      packetStatus = bitstream.withUnsafeMutableBytes { raw in
        pyrowave_encoder_packetize(
          encoder,
          packets,
          packetBoundary,
          &outPackets,
          raw.baseAddress,
          raw.count
        )
      }
      if packetStatus == PYROWAVE_SUCCESS, outPackets == packetCount {
        break
      }
      // A partial result means the destination was too small; retry once with
      // twice the room. The envelope and packet boundaries are unchanged.
      if bitstream.count >= 16 << 20 {
        break
      }
      bitstream = [UInt8](repeating: 0, count: min(16 << 20, bitstream.count * 2))
    }
    let packetizeMs = (Date().timeIntervalSince1970 - packetizeStart) * 1000
    guard packetStatus == PYROWAVE_SUCCESS, outPackets == packetCount else {
      helperLog(
        "PyroWave packetize incomplete status=\(packetStatus.rawValue) " +
          "packets=\(outPackets)/\(packetCount)"
      )
      return
    }

    var packetBytes = 0
    for index in 0..<outPackets {
      let packet = packets[index]
      let offset = Int(packet.offset)
      let size = Int(packet.size)
      guard offset >= 0, size > 0, offset + size <= bitstream.count else {
        helperLog(
          "PyroWave packet \(index) is out of range offset=\(offset) " +
            "size=\(size) buffer=\(bitstream.count)"
        )
        return
      }
      packetBytes += size
    }

    var payload = Data()
    payload.reserveCapacity(8 + outPackets * 4 + packetBytes)
    payload.append(outputMagic)
    appendBigEndian(UInt32(outPackets), to: &payload)
    for index in 0..<outPackets {
      let packet = packets[index]
      appendBigEndian(UInt32(packet.size), to: &payload)
      let offset = Int(packet.offset)
      let size = Int(packet.size)
      bitstream.withUnsafeBytes { raw in
        payload.append(
          raw.baseAddress!.assumingMemoryBound(to: UInt8.self).advanced(by: offset),
          count: size
        )
      }
    }

    let frameCount = self.frameCount
    self.frameCount += 1
    let encodeWall = Date().timeIntervalSince1970
    let totalMs = (encodeWall - started) * 1000
    if loggedFirstFrames < 3 {
      loggedFirstFrames += 1
      helperLog(
        "PyroWave frame \(frameCount) path=\(path.rawValue) " +
          "packets=\(outPackets) bytes=\(payload.count) " +
          "gpu_submit_ms=\(String(format: "%.2f", gpuSubmitMs)) " +
          "gpu_wait_ms=\(String(format: "%.2f", gpuWaitMs)) " +
          "packetize_ms=\(String(format: "%.2f", packetizeMs)) " +
          "total_ms=\(String(format: "%.2f", totalMs))"
      )
    }
    let age = max(0, (encodeWall - captureWall) * 1000)
    encodeAgeSamples.append(age)
    if encodeAgeSamples.count > 300 {
      encodeAgeSamples.removeFirst(encodeAgeSamples.count - 300)
    }
    if encodeWall - lastEncodeAgeLogWall >= 5, encodeAgeSamples.count >= 10 {
      lastEncodeAgeLogWall = encodeWall
      let sorted = encodeAgeSamples.sorted()
      helperLog(
        "PyroWave encode age ms p50=\(String(format: "%.1f", sorted[sorted.count / 2])) " +
          "p95=\(String(format: "%.1f", sorted[min(sorted.count - 1, Int(Double(sorted.count) * 0.95))])) " +
          "max=\(String(format: "%.1f", sorted.last ?? 0)) n=\(sorted.count)"
      )
      encodeAgeSamples.removeAll(keepingCapacity: true)
    }

    var frame = Data()
    frame.reserveCapacity(payload.count + 4)
    if framed {
      appendBigEndian(UInt32(payload.count), to: &frame)
    }
    frame.append(payload)
    outputLock.lock()
    // H.264/H.265 already emit the ATF1 stream marker before their first
    // access unit. PyroWave uses the same framed protocol; without this marker
    // StreamVideo falls back to the Annex-B parser and shreds PYW1 at arbitrary
    // start-code-like bytes, producing the Android status=-3 black screen.
    if framed && !framedHeaderWritten {
      FileHandle.standardOutput.write(Data("ATF1".utf8))
      framedHeaderWritten = true
    }
    FileHandle.standardOutput.write(frame)
    outputLock.unlock()

    statsFrames += 1
    statsBytes += Int64(payload.count)
    statsMaxFrame = max(statsMaxFrame, payload.count)
    if path == .gpu {
      statsGPU += 1
      statsGPUSubmitMs += gpuSubmitMs
      statsGPUWaitMs += gpuWaitMs
    } else {
      statsCPU += 1
    }
    statsPacketizeMs += packetizeMs
    let now = Date().timeIntervalSince1970
    if now - statsLastWall >= 5 {
      let elapsed = max(0.001, now - statsStartedWall)
      let frames = max(statsFrames, 1)
      helperLog(
        "PyroWave frames=\(statsFrames) gpu=\(statsGPU) cpu=\(statsCPU) " +
          "avg_fps=\(String(format: "%.1f", Double(statsFrames) / elapsed)) " +
          "avg_bytes=\(statsBytes / frames) max_frame=\(statsMaxFrame) " +
          "gpu_submit_ms=\(String(format: "%.2f", statsGPUSubmitMs / Double(max(statsGPU, 1)))) " +
          "gpu_wait_ms=\(String(format: "%.2f", statsGPUWaitMs / Double(max(statsGPU, 1)))) " +
          "packetize_ms=\(String(format: "%.2f", statsPacketizeMs / Double(frames))) " +
          "encode_ms=\(String(format: "%.2f", totalMs)) frame_index=\(frameCount)"
      )
      statsStartedWall = now
      statsLastWall = now
      statsFrames = 0
      statsBytes = 0
      statsMaxFrame = 0
      statsGPU = 0
      statsCPU = 0
      statsGPUSubmitMs = 0
      statsGPUWaitMs = 0
      statsPacketizeMs = 0
    }
  }

  private func appendBigEndian(_ value: UInt32, to data: inout Data) {
    var big = value.bigEndian
    withUnsafeBytes(of: &big) { data.append(contentsOf: $0) }
  }
}

private final class VideoEncoder: DesktopVideoEncoder {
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
  private let keyframeLock = NSLock()
  private var keyframeRequested = false
  private var lastCursorSignature = 0
  private var lastCursorSentAt: TimeInterval = 0
  private var cursorProbeLogged = false
  private var encodeAgeSamples: [Double] = []
  private var lastEncodeAgeLogWall: TimeInterval = 0
  private var lastEncodeErrorLogWall: TimeInterval = 0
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
      var frameCaptureWall: TimeInterval?
      if let sourceFrameRefCon {
        let ptr = sourceFrameRefCon.assumingMemoryBound(to: Double.self)
        frameCaptureWall = ptr.pointee
        ptr.deallocate()
      }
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
        .handle(sampleBuffer, frameCaptureWall: frameCaptureWall)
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
    var usingHardware: CFTypeRef?
    let hardwareStatus = VTSessionCopyProperty(
      created,
      key: kVTCompressionPropertyKey_UsingHardwareAcceleratedVideoEncoder,
      allocator: kCFAllocatorDefault,
      valueOut: &usingHardware
    )
    if hardwareStatus == noErr, let using = usingHardware as? Bool {
      helperLog("encoder hardware accelerated=\(using)")
    }
    // INVARIANT: real-time, no reordering, zero frame delay. These settings are
    // why callback -> compressed sample is ~6 ms p50; frame reordering or a
    // nonzero MaxFrameDelayCount adds a full frame of latency for no desktop
    // benefit.
    VTSessionSetProperty(created, key: kVTCompressionPropertyKey_RealTime, value: kCFBooleanTrue)
    if #available(macOS 14.0, *) {
      VTSessionSetProperty(
        created,
        key: kVTCompressionPropertyKey_PrioritizeEncodingSpeedOverQuality,
        value: kCFBooleanTrue
      )
    }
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
    // INVARIANT: no periodic IDR. Low-latency desktop recovery is driven by the
    // client's loss/decoder feedback; the encoder's implicit ~4 s GOP emitted a
    // 40-120 KB burst that disturbed GCC pacing and looked like periodic
    // stutter. Keyframes stay on-demand only.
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
    if now - lastKeyframeRequestWall < 0.25 {
      keyframeLock.unlock()
      return
    }
    lastKeyframeRequestWall = now
    keyframeRequested = true
    keyframeLock.unlock()
    helperLog("client keyframe request received")
  }

  func setBitrate(_ kbps: Int32) {
    let clamped = max(1, min(kbps, 100_000))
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

  // AverageBitRate sets the sustained target; DataRateLimits allows 1.25x
  // short-window burst headroom so high-motion / high-bitrate frames stay sharp
  // without starving VideoToolbox rate control.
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
    let windowBytes = Double(bitrateKbps) * 1000.0 / 8.0 * 1.25 * windowSeconds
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
    let captureWallPtr = UnsafeMutablePointer<Double>.allocate(capacity: 1)
    captureWallPtr.initialize(to: captureWall)
    let encodeStatus = VTCompressionSessionEncodeFrame(
      session,
      imageBuffer: pixelBuffer,
      presentationTimeStamp: presentationTimeStamp,
      duration: .invalid,
      frameProperties: frameProperties,
      sourceFrameRefcon: UnsafeMutableRawPointer(captureWallPtr),
      infoFlagsOut: nil
    )
    if encodeStatus != noErr {
      captureWallPtr.deallocate()
      let now = Date().timeIntervalSince1970
      if now - lastEncodeErrorLogWall >= 2 {
        lastEncodeErrorLogWall = now
        helperLog(
          "VTCompressionSessionEncodeFrame failed status=\(encodeStatus) " +
            "frame=\(frameCount); requesting recovery IDR"
        )
      }
      // A failed submit leaves a hole in the reference chain. Ask for an IDR
      // instead of letting the client display corruption until its own
      // keyframe watchdog fires. An invalid session still needs a process
      // restart, but the log makes that visible.
      requestKeyframe()
    }
  }

  private func logEncodeAgeIfDue(now: TimeInterval) {
    guard now - lastEncodeAgeLogWall >= 5,
          encodeAgeSamples.count >= 10
    else { return }
    lastEncodeAgeLogWall = now
    let sorted = encodeAgeSamples.sorted()
    let p50 = sorted[sorted.count / 2]
    let p95 = sorted[min(sorted.count - 1, Int(Double(sorted.count) * 0.95))]
    helperLog(
      "encode age ms p50=\(String(format: "%.1f", p50)) " +
        "p95=\(String(format: "%.1f", p95)) " +
        "max=\(String(format: "%.1f", sorted.last ?? 0)) " +
        "n=\(encodeAgeSamples.count)"
    )
    encodeAgeSamples.removeAll(keepingCapacity: true)
  }

  private func handle(_ sampleBuffer: CMSampleBuffer, frameCaptureWall: TimeInterval?) {
    guard let format = CMSampleBufferGetFormatDescription(sampleBuffer) else {
      return
    }
    updateParameterSets(format)
    guard let dataBuffer = CMSampleBufferGetDataBuffer(sampleBuffer) else {
      return
    }
    var lengthAtOffset = 0
    var totalLength = 0
    var rawPointer: UnsafeMutablePointer<Int8>?
    guard
      CMBlockBufferGetDataPointer(
        dataBuffer,
        atOffset: 0,
        lengthAtOffsetOut: &lengthAtOffset,
        totalLengthOut: &totalLength,
        dataPointerOut: &rawPointer
      ) == noErr,
      totalLength > 0
    else {
      return
    }

    var copiedStorage: [UInt8]?
    let basePtr: UnsafePointer<UInt8>
    if lengthAtOffset == totalLength, let rawPointer {
      // Zero-copy fast path when CMBlockBuffer is contiguous.
      basePtr = UnsafeRawPointer(rawPointer).assumingMemoryBound(to: UInt8.self)
    } else {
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
      copiedStorage = bytes
      basePtr = copiedStorage!.withUnsafeBufferPointer { $0.baseAddress! }
    }
    let slice = UnsafeBufferPointer(start: basePtr, count: totalLength)

    let keyframe = containsKeyframe(slice)
    let captureWall = frameCaptureWall
    let encodeWall = Date().timeIntervalSince1970
    if let captureWall {
      encodeAgeSamples.append(max(0, (encodeWall - captureWall) * 1000))
      if encodeAgeSamples.count > 300 {
        encodeAgeSamples.removeFirst(encodeAgeSamples.count - 300)
      }
      logEncodeAgeIfDue(now: encodeWall)
    }

    // Build the entire access unit (plus optional ATF1 length prefix) in one
    // pre-sized buffer so stdout takes a single write() syscall per frame.
    let prefixSize = framed ? 4 : 0
    var packet = Data()
    packet.reserveCapacity(prefixSize + totalLength + 160)
    if framed {
      packet.append(contentsOf: [0, 0, 0, 0])
    }
    if keyframe {
      if codec.isHEVC, let vps, let sps, let pps {
        packet.append(startCode)
        packet.append(vps)
        packet.append(startCode)
        packet.append(sps)
        packet.append(startCode)
        packet.append(pps)
      } else if let sps, let pps {
        packet.append(startCode)
        packet.append(sps)
        packet.append(startCode)
        packet.append(pps)
      }
    }
    if let captureWall {
      var payload = Data(capacity: 32)
      payload.append(timingUUID)
      var captureUs = UInt64(max(0, captureWall * 1_000_000)).bigEndian
      var encodeUs = UInt64(max(0, encodeWall * 1_000_000)).bigEndian
      withUnsafeBytes(of: &captureUs) { payload.append(contentsOf: $0) }
      withUnsafeBytes(of: &encodeUs) { payload.append(contentsOf: $0) }
      packet.append(startCode)
      if codec.isHEVC {
        packet.append(UInt8(0x4E))
        packet.append(UInt8(0x01))
      } else {
        packet.append(UInt8(0x06))
      }
      packet.append(UInt8(0x05))
      packet.append(UInt8(payload.count))
      packet.append(payload)
      packet.append(UInt8(0x80))
    }
    var offset = 0
    while offset + 4 <= totalLength {
      let length =
        (UInt32(slice[offset]) << 24)
        | (UInt32(slice[offset + 1]) << 16)
        | (UInt32(slice[offset + 2]) << 8)
        | UInt32(slice[offset + 3])
      offset += 4
      guard length > 0, Int(length) <= totalLength - offset else { break }
      packet.append(startCode)
      packet.append(basePtr.advanced(by: offset), count: Int(length))
      offset += Int(length)
    }
    let payloadCount = packet.count - prefixSize
    guard payloadCount > 0 else { return }
    if framed {
      let len = UInt32(payloadCount)
      packet[0] = UInt8((len >> 24) & 0xFF)
      packet[1] = UInt8((len >> 16) & 0xFF)
      packet[2] = UInt8((len >> 8) & 0xFF)
      packet[3] = UInt8(len & 0xFF)
    }
    outputLock.lock()
    if framed && !framedHeaderWritten {
      FileHandle.standardOutput.write(Data("ATF1".utf8))
      framedHeaderWritten = true
    }
    FileHandle.standardOutput.write(packet)
    outputLock.unlock()

    outputFrames += 1
    statsFrames += 1
    statsBytes += Int64(payloadCount)
    statsMaxBytes = max(statsMaxBytes, payloadCount)
    if keyframe {
      statsKeyframes += 1
      statsKeyBytes += Int64(payloadCount)
      statsKeyMaxBytes = max(statsKeyMaxBytes, payloadCount)
      helperLog("keyframe output at frame \(frameCount) bytes=\(payloadCount)")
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
      "desktopWidth": Double(captureDisplayBounds.width),
      "desktopHeight": Double(captureDisplayBounds.height),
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

  private func containsKeyframe(_ bytes: UnsafeBufferPointer<UInt8>) -> Bool {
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
