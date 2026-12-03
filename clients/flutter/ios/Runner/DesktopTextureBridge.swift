import CoreVideo
import Flutter
import Foundation
import VideoToolbox

/// FlutterTexture bridge for the Go/Pion desktop client.
///
/// SDP, ICE, the input data channel and H.264 depacketization stay in the Go
/// engine. This bridge only polls complete Annex-B access units, decodes them
/// with VideoToolbox and publishes the latest CVPixelBuffer to Flutter.
final class DesktopTextureBridge: NSObject, FlutterTexture {
  private let registry: FlutterTextureRegistry
  private let channel: FlutterMethodChannel
  private var textureId: Int64 = -1

  private let stateLock = NSLock()
  private var operationGeneration: UInt64 = 0
  private var activeEngine: UInt64 = 0

  private let frameLock = NSLock()
  private var latestPixelBuffer: CVPixelBuffer?
  private var decodedFrameCount = 0
  private var receivedByteCount: Int64 = 0
  private var lastFrameAt: Date?

  private let readerQueue = DispatchQueue(
    label: "com.anytty.desktop.reader",
    qos: .userInitiated
  )

  init(registrar: FlutterPluginRegistrar) {
    registry = registrar.textures()
    channel = FlutterMethodChannel(
      name: "com.anytty.app/desktop-texture",
      binaryMessenger: registrar.messenger()
    )
    super.init()
    textureId = registry.register(self)
    channel.setMethodCallHandler { [weak self] call, result in
      self?.handle(call, result: result)
    }
  }

  deinit {
    stateLock.lock()
    operationGeneration &+= 1
    stateLock.unlock()
    stopActiveSession()
    if textureId != -1 {
      registry.unregisterTexture(textureId)
    }
    channel.setMethodCallHandler(nil)
  }

  func copyPixelBuffer() -> Unmanaged<CVPixelBuffer>? {
    frameLock.lock()
    guard let buffer = latestPixelBuffer else {
      frameLock.unlock()
      return nil
    }
    frameLock.unlock()
    return Unmanaged.passRetained(buffer)
  }

  private func handle(_ call: FlutterMethodCall, result: @escaping FlutterResult) {
    switch call.method {
    case "start":
      start(call, result: result)
    case "sendInput":
      sendInput(call, result: result)
    case "close":
      close(result: result)
    case "stats":
      stats(result: result)
    default:
      result(FlutterMethodNotImplemented)
    }
  }

  private func start(_ call: FlutterMethodCall, result: @escaping FlutterResult) {
    guard
      let arguments = call.arguments as? [String: Any],
      let handleNumber = arguments["engineHandle"] as? NSNumber,
      let offer = arguments["offer"] as? String,
      !offer.isEmpty
    else {
      result(flutterError("start requires engineHandle and offer"))
      return
    }
    let engine = handleNumber.uint64Value
    guard engine != 0 else {
      result(flutterError("engine handle is invalid"))
      return
    }

    stateLock.lock()
    operationGeneration &+= 1
    let generation = operationGeneration
    stateLock.unlock()
    stopActiveSession()

    DispatchQueue.global(qos: .userInitiated).async { [weak self] in
      guard let self else { return }
      do {
        let answer = try self.startSession(engine: engine, offer: offer)
        DispatchQueue.main.async {
          self.stateLock.lock()
          let current = self.operationGeneration == generation
          if current {
            self.activeEngine = engine
          }
          self.stateLock.unlock()
          guard current else {
            _ = anytty_desktop_close(engine)
            result(self.flutterError("desktop start was cancelled"))
            return
          }
          self.startReader(engine: engine, generation: generation)
          result([
            "textureId": self.textureId,
            "answer": answer,
          ])
        }
      } catch {
        DispatchQueue.main.async {
          result(self.flutterError("desktop start failed: \(error.localizedDescription)"))
        }
      }
    }
  }

  private func close(result: @escaping FlutterResult) {
    stateLock.lock()
    operationGeneration &+= 1
    stateLock.unlock()
    stopActiveSession()
    result(nil)
  }

  private func stats(result: @escaping FlutterResult) {
    stateLock.lock()
    let active = activeEngine != 0
    stateLock.unlock()
    guard active else {
      result(nil)
      return
    }

    frameLock.lock()
    let frames = decodedFrameCount
    let bytes = receivedByteCount
    let lastFrame = lastFrameAt
    let pixelBuffer = latestPixelBuffer
    frameLock.unlock()

    var payload: [String: Any] = [
      "decodedFrames": frames,
      "receivedBytes": bytes,
    ]
    if let pixelBuffer {
      payload["width"] = CVPixelBufferGetWidth(pixelBuffer)
      payload["height"] = CVPixelBufferGetHeight(pixelBuffer)
    }
    if let lastFrame {
      payload["lastFrameAgeMs"] = max(
        0,
        Int(Date().timeIntervalSince(lastFrame) * 1000)
      )
    }
    result(payload)
  }

  private func sendInput(_ call: FlutterMethodCall, result: @escaping FlutterResult) {
    guard
      let typed = call.arguments as? FlutterStandardTypedData,
      !typed.data.isEmpty
    else {
      result(flutterError("sendInput requires a byte payload"))
      return
    }
    stateLock.lock()
    let engine = activeEngine
    stateLock.unlock()
    guard engine != 0 else {
      result(flutterError("desktop session is not active"))
      return
    }
    let status = typed.data.withUnsafeBytes { raw -> anytty_status_v1 in
      anytty_desktop_send_input(
        engine,
        raw.bindMemory(to: UInt8.self).baseAddress,
        typed.data.count
      )
    }
    guard status.rawValue == 0 else {
      result(flutterError("desktop_send_input failed with status \(status.rawValue)"))
      return
    }
    result(nil)
  }

  private func startSession(engine: UInt64, offer: String) throws -> String {
    let offerData = Data(offer.utf8)
    var answerBuffer = anytty_buffer_v1(
      buffer_handle: 0,
      data: nil,
      length: 0
    )
    defer {
      if answerBuffer.buffer_handle != 0 {
        _ = anytty_buffer_free(answerBuffer.buffer_handle)
      }
    }
    let status = offerData.withUnsafeBytes { raw -> anytty_status_v1 in
      anytty_desktop_start(
        engine,
        raw.bindMemory(to: UInt8.self).baseAddress,
        offerData.count,
        &answerBuffer
      )
    }
    guard status.rawValue == 0 else {
      throw NSError(
        domain: "AnyTTYDesktop",
        code: Int(status.rawValue),
        userInfo: [
          NSLocalizedDescriptionKey:
            "desktop_start failed with status \(status.rawValue)"
        ]
      )
    }
    guard
      let data = answerBuffer.data,
      answerBuffer.length > 0
    else {
      throw NSError(
        domain: "AnyTTYDesktop",
        code: -1,
        userInfo: [NSLocalizedDescriptionKey: "desktop_start returned no answer"]
      )
    }
    let answer = String(
      data: Data(bytes: data, count: Int(answerBuffer.length)),
      encoding: .utf8
    ) ?? ""
    guard !answer.isEmpty else {
      throw NSError(
        domain: "AnyTTYDesktop",
        code: -1,
        userInfo: [NSLocalizedDescriptionKey: "desktop answer is not UTF-8"]
      )
    }
    return answer
  }

  private func startReader(engine: UInt64, generation: UInt64) {
    readerQueue.async { [weak self] in
      guard let self else { return }
      let decoder = DesktopVideoDecoder { [weak self] pixelBuffer in
        self?.handleFrame(pixelBuffer, generation: generation)
      }
      var loggedStatus = false
      var endStatus: anytty_status_v1?
      while self.isActive(generation: generation) {
        var buffer = anytty_buffer_v1(
          buffer_handle: 0,
          data: nil,
          length: 0
        )
        let status = anytty_desktop_next_video(engine, 100, &buffer)
        if status.rawValue != 0 {
          endStatus = status
          if !loggedStatus {
            loggedStatus = true
            NSLog("AnyTTYDesktop next_video status=%u", status.rawValue)
          }
          if buffer.buffer_handle != 0 {
            _ = anytty_buffer_free(buffer.buffer_handle)
          }
          if status.rawValue == 3 {
            break
          }
          Thread.sleep(forTimeInterval: 0.01)
          continue
        }
        if let data = buffer.data, buffer.length > 0 {
          self.recordReceivedBytes(Int64(buffer.length))
          decoder.decode(Data(bytes: data, count: Int(buffer.length)))
        }
        if buffer.buffer_handle != 0 {
          _ = anytty_buffer_free(buffer.buffer_handle)
        }
      }
      decoder.invalidate()
      if let endStatus, endStatus.rawValue != 0 {
        self.reportSessionEnded(generation: generation, status: endStatus)
      }
    }
  }

  /// The Go engine closes NextDesktopVideo when the peer fails or the host
  /// closes the session. Tell Flutter so it can hide the stale texture and show
  /// the retryable failure state instead of a dead "connected" session.
  private func reportSessionEnded(
    generation: UInt64,
    status: anytty_status_v1
  ) {
    guard isActive(generation: generation) else { return }
    clearLatestFrame()
    let closed = status.rawValue == 3
    let reason = closed ? "closed" : "failed"
    let message = closed
      ? "The host closed the desktop session."
      : "The desktop video reader failed with status \(status.rawValue)."
    DispatchQueue.main.async { [weak self] in
      guard let self, self.isActive(generation: generation) else { return }
      self.channel.invokeMethod(
        "sessionEnded",
        arguments: ["reason": reason, "message": message]
      )
    }
  }

  private func isActive(generation: UInt64) -> Bool {
    stateLock.lock()
    defer { stateLock.unlock() }
    return operationGeneration == generation && activeEngine != 0
  }

  private func stopActiveSession() {
    stateLock.lock()
    let engine = activeEngine
    activeEngine = 0
    stateLock.unlock()
    if engine != 0 {
      _ = anytty_desktop_close(engine)
    }
    clearLatestFrame()
    resetMetrics()
  }

  private func handleFrame(_ pixelBuffer: CVPixelBuffer, generation: UInt64) {
    guard isActive(generation: generation) else { return }
    frameLock.lock()
    latestPixelBuffer = pixelBuffer
    decodedFrameCount += 1
    lastFrameAt = Date()
    frameLock.unlock()
    DispatchQueue.main.async { [weak self] in
      guard let self, self.isActive(generation: generation) else { return }
      self.registry.textureFrameAvailable(self.textureId)
    }
  }

  private func recordReceivedBytes(_ count: Int64) {
    frameLock.lock()
    receivedByteCount += count
    frameLock.unlock()
  }

  private func clearLatestFrame() {
    frameLock.lock()
    latestPixelBuffer = nil
    frameLock.unlock()
  }

  private func resetMetrics() {
    frameLock.lock()
    decodedFrameCount = 0
    receivedByteCount = 0
    lastFrameAt = nil
    frameLock.unlock()
  }

  private func flutterError(_ message: String) -> FlutterError {
    FlutterError(code: "desktop_texture", message: message, details: nil)
  }
}

/// Parses Annex-B H.264 access units and decodes them with VideoToolbox.
private final class DesktopVideoDecoder {
  private static var loggedDecodeError = false
  private var formatDescription: CMVideoFormatDescription?
  private var session: VTDecompressionSession?
  private var sps = Data()
  private var pps = Data()
  private var frameIndex: Int64 = 0
  private let onFrame: (CVPixelBuffer) -> Void

  init(onFrame: @escaping (CVPixelBuffer) -> Void) {
    self.onFrame = onFrame
  }

  deinit {
    invalidate()
  }

  func decode(_ data: Data) {
    let nals = Self.annexBNALUnits(data)
    guard !nals.isEmpty else { return }

    var hasVCL = false
    var hasIDR = false
    var spsChanged = false
    var ppsChanged = false
    for nal in nals {
      guard let first = nal.first else { continue }
      switch first & 0x1F {
      case 7:
        if sps != nal {
          sps = nal
          spsChanged = true
        }
      case 8:
        if pps != nal {
          pps = nal
          ppsChanged = true
        }
      case 5:
        hasVCL = true
        hasIDR = true
      case 1...4:
        hasVCL = true
      default:
        break
      }
    }

    // A PPS can be repeated with a different trailing byte by the RTP
    // depacketizer. Never rebuild the decoder between an IDR and its P frames;
    // wait for a new SPS/IDR pair or the first session.
    if session == nil || (hasIDR && (spsChanged || ppsChanged)) {
      rebuildSession()
    }
    guard hasVCL, let session, let formatDescription else { return }

    var avcc = Data()
    for nal in nals {
      var length = UInt32(nal.count).bigEndian
      avcc.append(Data(bytes: &length, count: MemoryLayout<UInt32>.size))
      avcc.append(nal)
    }

    var blockBuffer: CMBlockBuffer?
    let blockStatus = CMBlockBufferCreateWithMemoryBlock(
      allocator: kCFAllocatorDefault,
      memoryBlock: nil,
      blockLength: avcc.count,
      blockAllocator: kCFAllocatorDefault,
      customBlockSource: nil,
      offsetToData: 0,
      dataLength: avcc.count,
      flags: 0,
      blockBufferOut: &blockBuffer
    )
    guard blockStatus == noErr, let blockBuffer else { return }
    avcc.withUnsafeBytes { raw in
      _ = CMBlockBufferReplaceDataBytes(
        with: raw.baseAddress!,
        blockBuffer: blockBuffer,
        offsetIntoDestination: 0,
        dataLength: avcc.count
      )
    }

    var sampleBuffer: CMSampleBuffer?
    var sampleSize = avcc.count
    var timing = CMSampleTimingInfo(
      duration: CMTime(value: 1, timescale: 30),
      presentationTimeStamp: CMTime(value: frameIndex, timescale: 30),
      decodeTimeStamp: .invalid
    )
    frameIndex += 1
    let sampleStatus = CMSampleBufferCreate(
      allocator: kCFAllocatorDefault,
      dataBuffer: blockBuffer,
      dataReady: true,
      makeDataReadyCallback: nil,
      refcon: nil,
      formatDescription: formatDescription,
      sampleCount: 1,
      sampleTimingEntryCount: 1,
      sampleTimingArray: &timing,
      sampleSizeEntryCount: 1,
      sampleSizeArray: &sampleSize,
      sampleBufferOut: &sampleBuffer
    )
    guard sampleStatus == noErr, let sampleBuffer else { return }
    let decodeStatus = VTDecompressionSessionDecodeFrame(
      session,
      sampleBuffer: sampleBuffer,
      flags: [],
      frameRefcon: nil,
      infoFlagsOut: nil
    )
    if decodeStatus != noErr && !Self.loggedDecodeError {
      Self.loggedDecodeError = true
      NSLog("AnyTTYDesktop decode status=%d", decodeStatus)
    }
  }

  func invalidate() {
    if let session {
      VTDecompressionSessionWaitForAsynchronousFrames(session)
      VTDecompressionSessionInvalidate(session)
      self.session = nil
    }
    formatDescription = nil
  }

  private func rebuildSession() {
    guard !sps.isEmpty, !pps.isEmpty else { return }

    var format: CMVideoFormatDescription?
    let spsBytes = [UInt8](sps)
    let ppsBytes = [UInt8](pps)
    spsBytes.withUnsafeBufferPointer { spsBuffer in
      ppsBytes.withUnsafeBufferPointer { ppsBuffer in
        let pointers: [UnsafePointer<UInt8>] = [
          spsBuffer.baseAddress!,
          ppsBuffer.baseAddress!,
        ]
        let sizes: [Int] = [spsBytes.count, ppsBytes.count]
        pointers.withUnsafeBufferPointer { pointerBuffer in
          sizes.withUnsafeBufferPointer { sizeBuffer in
            let status = CMVideoFormatDescriptionCreateFromH264ParameterSets(
              allocator: kCFAllocatorDefault,
              parameterSetCount: pointerBuffer.count,
              parameterSetPointers: pointerBuffer.baseAddress!,
              parameterSetSizes: sizeBuffer.baseAddress!,
              nalUnitHeaderLength: 4,
              formatDescriptionOut: &format
            )
            if status != noErr {
              NSLog("AnyTTYDesktop format status=%d", status)
              format = nil
            }
          }
        }
      }
    }
    guard let format else { return }

    if let session {
      VTDecompressionSessionInvalidate(session)
      self.session = nil
    }
    let attributes: [CFString: Any] = [
      kCVPixelBufferPixelFormatTypeKey: kCVPixelFormatType_32BGRA,
      kCVPixelBufferIOSurfacePropertiesKey: [:] as CFDictionary,
      kCVPixelBufferMetalCompatibilityKey: true,
    ]
    let specification: [CFString: Any] = [
      kVTVideoDecoderSpecification_EnableHardwareAcceleratedVideoDecoder: true,
    ]
    var callback = VTDecompressionOutputCallbackRecord(
      decompressionOutputCallback: {
        refcon, _, status, _, imageBuffer, _, _ in
        guard status == noErr, let imageBuffer, let refcon else { return }
        Unmanaged<DesktopVideoDecoder>
          .fromOpaque(refcon)
          .takeUnretainedValue()
          .onFrame(imageBuffer)
      },
      decompressionOutputRefCon: Unmanaged.passUnretained(self).toOpaque()
    )
    var newSession: VTDecompressionSession?
    let status = VTDecompressionSessionCreate(
      allocator: kCFAllocatorDefault,
      formatDescription: format,
      decoderSpecification: specification as CFDictionary,
      imageBufferAttributes: attributes as CFDictionary,
      outputCallback: &callback,
      decompressionSessionOut: &newSession
    )
    guard status == noErr, let newSession else {
      NSLog("AnyTTYDesktop session status=%d", status)
      return
    }
    self.formatDescription = format
    self.session = newSession
  }

  private struct AnnexBStart {
    let offset: Int
    let headerLength: Int
  }

  private static func annexBNALUnits(_ data: Data) -> [Data] {
    let bytes = [UInt8](data)
    var starts: [AnnexBStart] = []
    var index = 0
    while index + 3 < bytes.count {
      if bytes[index] == 0,
         bytes[index + 1] == 0,
         bytes[index + 2] == 0,
         bytes[index + 3] == 1 {
        starts.append(AnnexBStart(offset: index, headerLength: 4))
        index += 4
      } else if bytes[index] == 0,
                bytes[index + 1] == 0,
                bytes[index + 2] == 1 {
        starts.append(AnnexBStart(offset: index, headerLength: 3))
        index += 3
      } else {
        index += 1
      }
    }
    var nals: [Data] = []
    for (position, start) in starts.enumerated() {
      let startOffset = start.offset + start.headerLength
      let end = position + 1 < starts.count
        ? starts[position + 1].offset
        : bytes.count
      if startOffset < end {
        nals.append(Data(bytes[startOffset..<end]))
      }
    }
    return nals
  }
}
