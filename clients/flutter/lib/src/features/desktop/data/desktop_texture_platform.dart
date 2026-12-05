import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';

import 'android_desktop_texture_platform.dart';

/// Result of starting a native desktop texture session.
final class DesktopTextureStart {
  const DesktopTextureStart({required this.textureId, required this.answer});

  final int textureId;
  final String answer;
}

/// Decoder/meter values reported by the native video decoder.
final class DesktopTextureStats {
  const DesktopTextureStats({
    required this.decodedFrames,
    required this.receivedBytes,
    this.sourceFrames = 0,
    this.width,
    this.height,
    this.lastFrameAge,
    this.p95FrameIntervalMs = 0,
    this.maxFrameIntervalMs = 0,
    this.jankFrames = 0,
    this.decodeMs = -1,
    this.codecDecodeMs = -1,
    this.presentMs = -1,
    this.hostEncodeMs = -1,
    this.transportMs = -1,
    this.droppedFrames = 0,
    this.lateDrops = 0,
    this.jitterDepth = 0,
    this.codecName = '',
    this.netCaptureMs = -1,
    this.netEncodeMs = -1,
    this.netRttMs = -1,
    this.packetLossPercent = 0,
    this.packetLossTenths = 0,
    this.nackCount = 0,
    this.fecRecovered = 0,
    this.jitterMs = 0,
    this.bufferMs = 0,
    this.duplicatePackets = 0,
    this.duplicateRecovered = 0,
    this.recoveredPackets = 0,
    this.engineVideoDrops = 0,
    this.jitterDrops = 0,
    this.decoderInputFrames = 0,
    this.decoderInputDrops = 0,
    this.decoderInputTimeouts = 0,
    this.decoderQueueDepth = 0,
    this.presentationDepth = 0,
    this.presentationDrops = 0,
    this.presentedFrames = 0,
    this.keyframeCount = 0,
    this.lastKeyframeAgeMs = -1,
    this.bufferFrames = 0,
    this.frameFps = 30,
    this.audioActive = false,
    this.audioPlaying = false,
    this.audioMuted = false,
    this.audioVolume = 1.0,
    this.audioTrackReceived = false,
    this.audioPacketsReceived = 0,
    this.audioPacketsLost = 0,
    this.audioPacketsLate = 0,
    this.audioPacketsDropped = 0,
    this.audioFramesDecoded = 0,
    this.audioFramesPlayed = 0,
    this.audioPlcFrames = 0,
    this.audioDecodeErrors = 0,
    this.audioJitterDepth = 0,
    this.audioJitterMs = 0,
    this.audioBytes = 0,
    this.audioBitrateKbps = 0,
    this.audioWriteErrors = 0,
    this.audioSawPCM = false,
    this.engineAudioDrops = 0,
    this.audioClientError = '',
    this.audioOutputError = '',
  });

  /// Frames delivered by the native video decoder since the session started.
  final int decodedFrames;
  final int sourceFrames;

  /// Encoded H.264 bytes received from the Go/Pion client since start.
  final int receivedBytes;

  /// Decoded frame size, when the decoder has produced a frame.
  final int? width;
  final int? height;

  /// Time since the last decoded frame, or `null` before the first frame.
  final Duration? lastFrameAge;

  /// Recent decoded-frame pacing. p95/max are milliseconds between frames
  /// presented on the platform thread; jank counts intervals above 50ms in
  /// the recent ring buffer.
  final int p95FrameIntervalMs;
  final int maxFrameIntervalMs;
  final int jankFrames;

  /// Last measured client decode / host encode / transport latency in ms.
  /// -1 means unavailable.
  final int decodeMs;

  /// MediaCodec queue -> output portion only. Keep this separate from
  /// [decodeMs]: the difference is release and platform handoff, and collapsing
  /// the two hid the 8 ms output-poll regression during latency tuning.
  final int codecDecodeMs;

  /// Time from the decoder output callback to the next Android vsync.
  /// This is display handoff, not MediaCodec decode; -1 means unavailable.
  final int presentMs;
  final int hostEncodeMs;
  final int transportMs;
  final int droppedFrames;
  final int lateDrops;
  final int jitterDepth;
  final String codecName;
  final int netCaptureMs;
  final int netEncodeMs;
  final int netRttMs;
  final int packetLossPercent;
  final int packetLossTenths;
  final int nackCount;
  final int fecRecovered;
  final int jitterMs;
  final int bufferMs;
  final int duplicatePackets;
  final int duplicateRecovered;
  final int recoveredPackets;
  final int engineVideoDrops;
  final int jitterDrops;
  final int decoderInputFrames;
  final int decoderInputDrops;
  final int decoderInputTimeouts;
  final int decoderQueueDepth;
  final int presentationDepth;
  final int presentationDrops;
  final int presentedFrames;
  final int keyframeCount;
  final int lastKeyframeAgeMs;
  final int bufferFrames;
  final int frameFps;

  /// Audio diagnostics. These stay zero when the host did not offer audio;
  /// [audioTrackReceived] is the authoritative signal that the Opus track is
  /// producing decoded PCM. [audioClientError]/[audioOutputError] describe
  /// failures in the Go receiver and the native output device respectively.
  final bool audioActive;
  final bool audioPlaying;
  final bool audioMuted;
  final double audioVolume;
  final bool audioTrackReceived;
  final int audioPacketsReceived;
  final int audioPacketsLost;
  final int audioPacketsLate;
  final int audioPacketsDropped;
  final int audioFramesDecoded;
  final int audioFramesPlayed;
  final int audioPlcFrames;
  final int audioDecodeErrors;
  final int audioJitterDepth;
  final int audioJitterMs;
  final int audioBytes;
  final int audioBitrateKbps;
  final int audioWriteErrors;
  final bool audioSawPCM;
  final int engineAudioDrops;
  final String audioClientError;
  final String audioOutputError;
}

/// Host-rendered pointer artwork used by the local overlay.
///
/// The remote desktop client still positions the pointer locally for latency;
/// only its pixels come from the host. [width]/[height]/[hotspotX]/[hotspotY]
/// are in host cursor points, which match the captured desktop's coordinate
/// space on macOS.
final class DesktopCursorStyle {
  const DesktopCursorStyle({
    required this.image,
    required this.width,
    required this.height,
    required this.hotspotX,
    required this.hotspotY,
    this.desktopWidth = 0,
    this.desktopHeight = 0,
  });

  final Uint8List image;

  /// Cursor artwork dimensions in host cursor coordinates.
  final double width;
  final double height;
  final double hotspotX;
  final double hotspotY;

  /// Captured desktop dimensions in the same coordinate system as the cursor.
  /// The client uses this to scale the local cursor into the encoded-video
  /// coordinate space. Zero means the host did not provide it.
  final double desktopWidth;
  final double desktopHeight;
}

/// Optional native capability for mirroring the host cursor artwork.
abstract interface class DesktopCursorStyleSource {
  ValueListenable<DesktopCursorStyle?> get cursorStyle;
}

enum DesktopTextureEndReason { closed, failed }

/// Reported when the native reader/peer stops without Flutter asking it to.
final class DesktopTextureEvent {
  const DesktopTextureEvent(this.reason, {this.message});

  final DesktopTextureEndReason reason;
  final String? message;
}

typedef DesktopTextureEventHandler = void Function(DesktopTextureEvent event);

/// Native video bridge used by the desktop client.
///
/// In production the Go engine receives encoded access units from the unified
/// access resource stream. Android decodes into a platform-view `SurfaceView`;
/// Apple platforms decode with VideoToolbox and expose a Flutter texture.
abstract interface class DesktopTexturePlatform {
  /// Starts a desktop session and returns its texture id and SDP answer.
  ///
  /// Android reports `-1` because it renders into a platform-view SurfaceView;
  /// Apple platforms return a Flutter texture id. [width] and [height] are the
  /// negotiated video dimensions; iOS takes the final dimensions from the H.264
  /// parameter sets.
  Future<DesktopTextureStart> start({
    required int engineHandle,
    required String offer,
    int width = 1280,
    int height = 720,
    int fps = 30,
    String codec = 'h264',
    bool nativePeer = true,
  });

  Future<void> sendInput(Uint8List message);

  Future<void> close();
}

/// Optional codec capability probe used before opening the endpoint offer.
///
/// The list is ordered by client preference with hardware decoders first:
/// Android returns ["h265", "h264"] when MediaCodec has a hardware HEVC
/// decoder, while platforms without HEVC return only ["h264"]. The endpoint
/// selects the first mutually supported codec and reports it in the offer.
/// Optional native pointer-capture capability. Android can request captured
/// relative mouse input on the Flutter view; other platforms return false.
abstract interface class DesktopPointerCapture {
  Future<bool> setPointerCapture({
    required bool enabled,
    String mode = 'relative',
    double sensitivity = 1.0,
  });
}

abstract interface class DesktopTextureCodecs {
  Future<List<String>> supportedVideoCodecs();
}

/// Optional native system-audio output implemented by platforms that can play
/// decoded 48 kHz stereo PCM.
///
/// The Go/Pion client owns RTP, Opus decoding and the jitter buffer; the
/// platform owns only the output device and audio focus. The transport starts
/// the sink only when the host SDP contains an audio m-line, so video-only
/// sessions never request audio focus.
abstract interface class DesktopAudioSink {
  /// Starts the output device. Returns false when no usable device could be
  /// opened; the failure is also reported through the stats error fields.
  Future<bool> startAudio({required int engineHandle});

  Future<void> stopAudio();

  Future<void> setAudioMuted(bool muted);

  /// Sets gain in the range 0..1.
  Future<void> setAudioVolume(double volume);
}

/// Optional capabilities implemented by platforms that can meter the decoder
/// and report an unexpected peer/close transition.
///
/// Kept separate from [DesktopTexturePlatform] so a platform that only has the
/// basic texture path still works: the transport shows unknown stats and relies
/// on its own video watchdog instead of native events.
abstract interface class DesktopTextureMetrics {
  Future<DesktopTextureStats?> readStats();

  /// Registers (or clears) the single callback for session-ended events. A
  /// callback avoids a long-lived stream subscription in the transport.
  void setEventHandler(DesktopTextureEventHandler? handler);

  Future<void> dispose();
}

/// Optional renderer that can embed a native SurfaceView directly instead of
/// returning a Flutter texture. The view is placed below Flutter overlays, so
/// pointer gestures, HUD and future controller/shortcut widgets stay in Dart.
abstract interface class DesktopSurfaceVideo {
  bool get usesSurfaceView;

  Widget buildSurfaceView(BuildContext context);
}

typedef DesktopTexturePlatformFactory = DesktopTexturePlatform Function(
  int engineHandle,
);

/// Chooses the texture platform for the current target.
///
/// Android uses Dart FFI to start/poll the Go engine and only uses the method
/// channel for MediaCodec. Apple platforms keep the existing native bridge
/// that owns the VideoToolbox session. The factories are injectable so tests
/// can prove the selection without a device.
DesktopTexturePlatform createDesktopTexturePlatform({
  required int engineHandle,
  TargetPlatform? targetPlatform,
  DesktopTexturePlatformFactory? androidFactory,
  DesktopTexturePlatformFactory? appleFactory,
}) {
  final platform = targetPlatform ?? defaultTargetPlatform;
  if (platform == TargetPlatform.android) {
    final factory =
        androidFactory ?? (handle) => AndroidDesktopTexturePlatform(handle);
    return factory(engineHandle);
  }
  final factory =
      appleFactory ?? (handle) => MethodChannelDesktopTexturePlatform();
  return factory(engineHandle);
}

/// Method-channel bridge used by the iOS VideoToolbox texture session.
final class MethodChannelDesktopTexturePlatform
    implements
        DesktopTexturePlatform,
        DesktopTextureCodecs,
        DesktopTextureMetrics {
  MethodChannelDesktopTexturePlatform({MethodChannel? channel})
    : _channel = channel ?? const MethodChannel(_channelName) {
    _channel.setMethodCallHandler(_handleMethodCall);
  }

  static const _channelName = 'com.anytty.app/desktop-texture';
  final MethodChannel _channel;
  DesktopTextureEventHandler? _eventHandler;

  Future<Object?> _handleMethodCall(MethodCall call) async {
    if (call.method != 'sessionEnded') return null;
    final arguments = call.arguments;
    final map = arguments is Map ? arguments : const <Object?, Object?>{};
    final failed = map['reason'] == 'failed';
    _eventHandler?.call(
      DesktopTextureEvent(
        failed
            ? DesktopTextureEndReason.failed
            : DesktopTextureEndReason.closed,
        message: map['message'] is String ? map['message'] as String : null,
      ),
    );
    return null;
  }

  @override
  void setEventHandler(DesktopTextureEventHandler? handler) {
    _eventHandler = handler;
  }

  @override
  Future<DesktopTextureStats?> readStats() async {
    final raw = await _channel.invokeMethod<Object?>('stats');
    if (raw is! Map) return null;
    final decodedFrames = raw['decodedFrames'];
    final receivedBytes = raw['receivedBytes'];
    final width = raw['width'];
    final height = raw['height'];
    final lastFrameAgeMs = raw['lastFrameAgeMs'];
    return DesktopTextureStats(
      decodedFrames: decodedFrames is int ? decodedFrames : 0,
      receivedBytes: receivedBytes is int ? receivedBytes : 0,
      width: width is int && width > 0 ? width : null,
      height: height is int && height > 0 ? height : null,
      lastFrameAge: lastFrameAgeMs is int && lastFrameAgeMs >= 0
          ? Duration(milliseconds: lastFrameAgeMs)
          : null,
    );
  }

  @override
  Future<List<String>> supportedVideoCodecs() async {
    try {
      final raw = await _channel.invokeMethod<Object?>('supportedCodecs');
      if (raw is List) {
        final codecs = raw.whereType<String>().toList(growable: false);
        if (codecs.isNotEmpty) return codecs;
      }
    } catch (_) {
      // Older Apple/Android bridges do not expose the probe. H.264 is the
      // guaranteed fallback, so keep the session usable.
    }
    return const <String>['h264'];
  }

  @override
  Future<DesktopTextureStart> start({
    required int engineHandle,
    required String offer,
    int width = 1280,
    int height = 720,
    int fps = 30,
    String codec = 'h264',
    bool nativePeer = true,
  }) async {
    final raw = await _channel.invokeMethod<Object?>('start', {
      'engineHandle': engineHandle,
      'offer': offer,
      'width': width,
      'height': height,
      'codec': codec,
    });
    if (raw is! Map) {
      throw PlatformException(
        code: 'desktop_texture_invalid_response',
        message: 'Native desktop texture start returned no map',
      );
    }
    final textureId = raw['textureId'];
    final answer = raw['answer'];
    if (textureId is! int || answer is! String) {
      throw PlatformException(
        code: 'desktop_texture_invalid_response',
        message: 'Native desktop texture start is missing textureId/answer',
      );
    }
    return DesktopTextureStart(textureId: textureId, answer: answer);
  }

  @override
  Future<void> sendInput(Uint8List message) {
    return _channel.invokeMethod<void>('sendInput', message);
  }

  @override
  Future<void> close() {
    return _channel.invokeMethod<void>('close');
  }

  @override
  Future<void> dispose() async {
    _eventHandler = null;
    _channel.setMethodCallHandler(null);
  }
}
