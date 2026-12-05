import AppKit
import AVFoundation
import CoreGraphics
import CoreMedia
import CoreVideo
import Darwin
import Foundation
import IOKit.pwr_mgt
import ScreenCaptureKit
import VideoToolbox

// Load-bearing constraints are tagged INVARIANT (must not be changed casually)
// and GATE (a guard that protects recovery or latency). Each tag records the
// failure or measurement that established it; re-run the matching scenario in
// clients/flutter/docs/remote-desktop.md before changing one.
private var activeEncoder: VideoEncoder?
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
  label: "com.anytty.screen.capture"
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
  let displayID: UInt32
  let audio: Bool

  static func parse() -> CaptureOptions? {
    var width: Int32 = 1280
    var height: Int32 = 720
    var fps: Int32 = 30
    var bitrateKbps: Int32 = 8000
    var codec: VideoCodec = .h264
    var framed = false
    var displayID: UInt32 = 0
    var audio = false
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
      framed: framed,
      displayID: displayID,
      audio: audio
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
      fail("usage: anytty-screen-capture -width W -height H -fps F -bitrate KBPS [-codec h264|hevc] [-framed] [-display-id ID] [-audio] | -list-displays")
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
  private let stateLock = NSLock()
  private let encodeQueue = DispatchQueue(
    label: "com.anytty.screen.encode"
  )
  private var timer: DispatchSourceTimer?
  private var currentStream: SCStream?
  // latestPixelBuffer / hasNewFrame / capture timing are shared between the
  // ScreenCaptureKit callback queue and the independent encoder cadence queue.
  private var latestPixelBuffer: CVPixelBuffer?
  private var latestCaptureWall: TimeInterval = 0
  private var lastStreamCallbackWall: TimeInterval = 0
  private var latestCursorPoint: CGPoint?
  private var hasNewFrame = false
  private var lastFrameSignature: UInt64 = 0
  private var frameIndex: Int64 = 0
  private var cursorPollTicks: Int64 = 0
  private var lastLiveFrameWall: TimeInterval = 0
  private var captureAgeSamples: [Double] = []
  private var lastCaptureAgeLogWall: TimeInterval = 0
  private var lastEncodedWall: TimeInterval = 0
  private var streamStartWall: TimeInterval = 0
  private var loggedLiveFormat = false
  private var streamCallbackCount: Int64 = 0
  private var ignoredStreamCallbackCount: Int64 = 0
  private var streamCompleteCount: Int64 = 0
  private var streamSignatureDropCount: Int64 = 0
  private var streamStatusCounts: [Int: Int] = [:]
  private var lastStreamStatusLogWall: TimeInterval = 0

  init(encoder: VideoEncoder, fps: Int32) {
    self.encoder = encoder
    self.fps = max(fps, 1)
    super.init()
    let intervalNanos = max(1_000_000, Int(1_000_000_000 / Double(self.fps)))
    // Keep the encoder cadence off the ScreenCaptureKit callback queue. A
    // blocking VideoToolbox call must never starve capture delivery; otherwise
    // the stream can go silent after the first frame while the idle heartbeat
    // keeps repeating that first image.
    let timer = DispatchSource.makeTimerSource(queue: encodeQueue)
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

  // Stream identity and diagnostics are confined to activeSampleQueue.
  // Frame/cadence state shared with the encoder timer is protected by stateLock.
  func setStream(_ stream: SCStream?) {
    currentStream = stream
    streamCallbackCount = 0
    ignoredStreamCallbackCount = 0
    streamCompleteCount = 0
    streamSignatureDropCount = 0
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
    let signature = pixelSignature(pixelBuffer)
    let cursor = captureCursorPoint(for: pixelBuffer)
    helperLog("seed pixel format=\(CVPixelBufferGetPixelFormatType(pixelBuffer))")
    stateLock.lock()
    latestPixelBuffer = pixelBuffer
    latestCaptureWall = now
    latestCursorPoint = cursor
    lastFrameSignature = signature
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
    let signature = pixelSignature(pixelBuffer)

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
    lastFrameSignature = signature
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
    let cursor = captureCursorPoint(for: pixelBuffer)
    stateLock.lock()
    latestPixelBuffer = pixelBuffer
    latestCaptureWall = statusNow
    latestCursorPoint = cursor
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
        "complete=\(streamCompleteCount) same=\(streamSignatureDropCount) " +
        "statuses=\(streamStatusCounts)"
    )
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
    // Cursor shape changes at human speed. Poll independently of output
    // cadence: during a static desktop the video timer intentionally drops to
    // a heartbeat, but the pointer artwork should still follow the host.
    cursorPollTicks += 1
    if cursorPollTicks % Int64(max(fps / 2, 1)) == 0 {
      encoder.sendCursorStyleIfChanged()
    }

    let now = Date().timeIntervalSince1970
    stateLock.lock()
    guard let pixelBuffer = latestPixelBuffer else {
      stateLock.unlock()
      return
    }
    let isNewFrame = hasNewFrame
    let frameInterval = 1.0 / Double(max(fps, 1))
    if isNewFrame {
      lastLiveFrameWall = now
      // GATE: cap live encodes at 0.75 * frameInterval. Capture can run faster
      // than the session (60 fps display, 30 fps session). The suppressed frame
      // is replaced by the newest one and the next callback encodes it, so this
      // caps the rate without queueing; do not turn it into a FIFO backlog.
      if lastEncodedWall > 0, now - lastEncodedWall < frameInterval * 0.75 {
        stateLock.unlock()
        return
      }
    } else if now - lastLiveFrameWall > 0.2 {
      // GATE: never drop the idle heartbeat below 20 fps. A 1 fps heartbeat
      // looks attractive for bandwidth, but it exceeds the client's 200 ms
      // sample-builder stall threshold: the receiver flushes fragments and
      // starts requesting recovery IDRs, which looks like a multi-second
      // freeze followed by one-frame-at-a-time video. Twenty frames per second
      // leaves headroom for Wi-Fi jitter, still cuts encode work by 3x on a
      // 60 fps session, and sends only tiny P frames.
      let interval = 0.05
      if now - lastEncodedWall < interval {
        stateLock.unlock()
        return
      }
    } else {
      // No new frame and not idle yet: the capture callback owns encoding.
      // Re-encoding here would only duplicate the previous frame.
      stateLock.unlock()
      return
    }

    let captureWall: TimeInterval
    if isNewFrame {
      captureWall = latestCaptureWall
      hasNewFrame = false
      // Age from the ScreenCaptureKit callback to the encoder tick. This is
      // the number that matters for playout latency; queueDepth is only the
      // buffer-pool capacity, not a fixed seven-frame delay.
      captureAgeSamples.append(max(0, (now - captureWall) * 1000))
      if captureAgeSamples.count > 300 {
        captureAgeSamples.removeFirst(captureAgeSamples.count - 300)
      }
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
    stateLock.unlock()
    logCaptureAgeIfDue(now: now)
    // VideoToolbox runs outside the state lock and outside the capture queue.
    // A slow encode can drop/lag frames, but it can no longer silence the
    // ScreenCaptureKit stream.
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
    let encodeStatus = VTCompressionSessionEncodeFrame(
      session,
      imageBuffer: pixelBuffer,
      presentationTimeStamp: presentationTimeStamp,
      duration: .invalid,
      frameProperties: frameProperties,
      sourceFrameRefcon: nil,
      infoFlagsOut: nil
    )
    if encodeStatus != noErr {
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
    if let captureWall {
      // Capture callback -> compressed sample available. This includes the
      // ScreenCaptureKit buffer pool and VideoToolbox, so it is the honest
      // answer to "does queueDepth add frames of latency?".
      encodeAgeSamples.append(max(0, (encodeWall - captureWall) * 1000))
      if encodeAgeSamples.count > 300 {
        encodeAgeSamples.removeFirst(encodeAgeSamples.count - 300)
      }
      logEncodeAgeIfDue(now: encodeWall)
    }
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
