import 'dart:async';
import 'dart:convert';
import 'dart:isolate';

import 'package:flutter/foundation.dart';
import 'package:flutter/gestures.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';

import '../../../native/anytty_client_engine.dart';
import 'desktop_texture_platform.dart';
import '../domain/desktop_transport.dart';

/// Android desktop texture platform.
///
/// The Go/Pion client owns signaling, RTP depacketization and the input data
/// channel. This class talks to the Go engine through Dart FFI:
///
/// * SDP start/close run in short-lived worker isolates.
/// * A long-lived worker owns input FFI, so pointer/keyboard events do not
///   execute on the Flutter UI isolate while video frames are scheduled.
/// * Kotlin's JNI reader pulls Annex-B frames directly from the Go queue and
///   decodes them with MediaCodec into a Flutter `SurfaceProducer`; the Dart
///   per-frame frame pump is not used.
///
/// Pointer input stays on the Go data channel: [sendInput] posts to the input
/// worker, which calls `anytty_desktop_send_input`; no platform channel is
/// involved.
final class AndroidDesktopTexturePlatform
    implements
        DesktopTexturePlatform,
        DesktopTextureCodecs,
        DesktopTextureMetrics,
        DesktopCursorStyleSource,
        DesktopPointerCapture,
        DesktopAudioSink,
        DesktopSurfaceVideo,
        DesktopFrameRateCapabilities {
  AndroidDesktopTexturePlatform(
    this.engineHandle, {
    MethodChannel? channel,
    AnyttyClientEngine Function(int handle)? attachEngine,
    this.directSurface = false,
  }) : _channel = channel ?? const MethodChannel(_channelName),
       _attachEngine = attachEngine ?? AnyttyClientEngine.attach {
    _channel.setMethodCallHandler(_handleNativeMethod);
  }

  static const _channelName = 'com.anytty.app/desktop-texture';
  static const _framePollTimeoutMillis = 10;

  @override
  ValueListenable<DesktopCursorStyle?> get cursorStyle => _cursorStyle;

  final int engineHandle;
  final MethodChannel _channel;
  final AnyttyClientEngine Function(int handle) _attachEngine;

  /// Direct SurfaceView decoding is lower latency, but on some Android
  /// compositors a moving Flutter overlay leaves stale pixels around the
  /// platform-view surface. The texture path keeps all controls in Flutter's
  /// scene graph and is the safe default until the device compositor is known
  /// to be reliable.
  final bool directSurface;

  AnyttyClientEngine? _inputEngine;
  Isolate? _inputPump;
  ReceivePort? _inputEvents;
  Completer<_InputPumpEndpoints>? _inputPumpReady;
  Completer<void>? _inputPumpDone;
  SendPort? _inputSendPort;
  SendPort? _inputPumpStop;
  Isolate? _framePump;
  ReceivePort? _frameEvents;
  Completer<SendPort>? _framePumpReady;
  Completer<void>? _framePumpDone;
  SendPort? _framePumpStop;
  bool _started = false;
  bool _closed = false;
  bool _disposed = false;
  final ValueNotifier<DesktopCursorStyle?> _cursorStyle =
      ValueNotifier<DesktopCursorStyle?>(null);
  DesktopTextureEventHandler? _eventHandler;
  int _decodedFrames = 0;
  int _receivedBytes = 0;
  DateTime? _lastFrameAt;
  int _lastSourceFrameCount = 0;
  int _lastDecodedFrameCount = 0;
  DateTime? _lastStatsSampleAt;
  int _frameWidth = 1280;
  int _frameHeight = 720;
  int _surfaceEngineHandle = 0;
  String _surfaceCodec = 'h264';
  int _surfaceFps = 30;
  int _surfaceGeneration = 0;

  @override
  bool get usesSurfaceView => directSurface;

  @override
  Widget buildSurfaceView(BuildContext context) {
    if (_surfaceEngineHandle == 0) {
      return const ColoredBox(color: Color(0xFF000000));
    }
    return IgnorePointer(
      child: _DesktopSurfaceView(
        key: ValueKey(
          'desktop-surface-${_surfaceGeneration}_$_surfaceEngineHandle',
        ),
        engineHandle: _surfaceEngineHandle,
        codec: _surfaceCodec,
        width: _frameWidth,
        height: _frameHeight,
        fps: _surfaceFps,
      ),
    );
  }

  @override
  Future<List<int>> supportedFrameRates() async {
    try {
      final raw = await _channel.invokeMethod<Object?>('displayRefreshRates');
      if (raw is List) {
        final rates = raw.whereType<num>().map((v) => v.toInt()).toList();
        if (rates.isNotEmpty) return rates;
      }
    } catch (_) {
      // Keep the default 30/60 choices on older bridges.
    }
    return const <int>[30, 60];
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
    if (_disposed) {
      throw StateError('Android desktop texture platform is disposed');
    }
    if (_started) {
      throw StateError('Android desktop texture platform is already started');
    }
    // close() tears down one session so the transport can reconnect after a
    // settings change; only dispose() makes the platform unusable.
    _closed = false;
    _started = true;
    _frameWidth = width;
    _frameHeight = height;
    _decodedFrames = 0;
    _receivedBytes = 0;
    _lastFrameAt = null;

    try {
      _surfaceEngineHandle = engineHandle;
      _surfaceCodec = codec;
      _surfaceFps = fps;
      _surfaceGeneration += 1;
      var textureId = -1;
      if (!directSurface) {
        final texture = await _channel.invokeMethod<Object?>('createTexture', {
          'width': width,
          'height': height,
        });
        if (texture is Map && texture['textureId'] is num) {
          textureId = (texture['textureId'] as num).toInt();
        }
        if (textureId < 0) {
          throw StateError('Android desktop texture was not created');
        }
      }
      // Legacy SDP mode answers the offer and gathers ICE here. The
      // resource-stream path already attached the unified access stream in Go,
      // so it only creates the decoder/surface.
      var answer = '';
      if (nativePeer) {
        final handle = engineHandle;
        answer = await Isolate.run(() => _startDesktopSession(handle, offer));
      }
      if (_closed) {
        throw StateError('Android desktop texture platform was closed');
      }

      final inputPump = await _startInputPump();
      if (!inputPump) {
        throw StateError('Android desktop input pump did not start');
      }

      if (!directSurface) {
        await _channel.invokeMethod<void>('startDecoder', {
          'engineHandle': engineHandle,
          'width': width,
          'height': height,
          'fps': fps,
          'codec': codec,
        });
      }

      // Android consumes frames on the native JNI reader thread started by
      // startDecoder. Do not start the Dart frame pump: a per-frame MethodChannel
      // hop is exactly the source of the 150-250 ms delivery stalls.
      return DesktopTextureStart(textureId: textureId, answer: answer);
    } catch (_) {
      await close();
      rethrow;
    }
  }

  @override
  Future<List<String>> supportedVideoCodecs() async {
    try {
      final raw = await _channel.invokeMethod<Object?>('supportedCodecs', {
        'engineHandle': engineHandle,
      });
      if (raw is List) {
        final codecs = raw.whereType<String>().toList(growable: false);
        if (codecs.isNotEmpty) return codecs;
      }
    } catch (_) {
      // Keep the baseline H.264 path working on an older bridge.
    }
    return const <String>['h264'];
  }

  @override
  Future<bool> setPointerCapture({
    required bool enabled,
    String mode = 'relative',
    double sensitivity = 1.0,
  }) async {
    if (_closed) return false;
    try {
      final captured = await _channel.invokeMethod<bool>('setPointerCapture', {
        'enabled': enabled,
        'engineHandle': engineHandle,
        'mode': mode,
        'sensitivity': sensitivity,
      });
      return captured ?? false;
    } catch (error) {
      debugPrint('Android pointer capture failed: $error');
      return false;
    }
  }

  @override
  Future<bool> startAudio({required int engineHandle}) async {
    if (_closed) return false;
    try {
      final started = await _channel.invokeMethod<bool>('startAudio', {
        'engineHandle': engineHandle,
      });
      return started ?? false;
    } on PlatformException catch (error) {
      debugPrint('Android desktop audio start failed: ${error.message}');
      return false;
    } catch (error) {
      debugPrint('Android desktop audio start failed: $error');
      return false;
    }
  }

  @override
  Future<void> stopAudio() async {
    try {
      await _channel.invokeMethod<void>('stopAudio');
    } catch (error) {
      debugPrint('Android desktop audio stop failed: $error');
    }
  }

  @override
  Future<void> setAudioMuted(bool muted) async {
    try {
      await _channel.invokeMethod<void>('setAudioMuted', {'muted': muted});
    } catch (error) {
      debugPrint('Android desktop audio mute failed: $error');
    }
  }

  @override
  Future<void> setAudioVolume(double volume) async {
    try {
      await _channel.invokeMethod<void>('setAudioVolume', {
        'volume': volume.clamp(0.0, 1.0),
      });
    } catch (error) {
      debugPrint('Android desktop audio volume failed: $error');
    }
  }

  @override
  Future<void> sendInput(Uint8List message) async {
    if (_closed) {
      throw StateError('Android desktop texture platform is closed');
    }
    final port = _inputSendPort;
    if (port != null) {
      port.send(Uint8List.fromList(message));
      return;
    }
    // Very early input (before the worker starts) still works, but is rare:
    // the transport sends its control frame after the platform start returns.
    final engine = _inputEngine ??= _attachEngine(engineHandle);
    engine.sendDesktopInput(message);
  }

  @override
  Future<void> close() async {
    if (_closed) return;
    _closed = true;
    _started = false;
    _surfaceEngineHandle = 0;
    _cursorStyle.value = null;

    await _stopInputPump();
    await _stopFramePump();
    try {
      await _channel.invokeMethod<void>('stop');
    } catch (error) {
      debugPrint('Android desktop decoder close failed: $error');
    }
    try {
      // Capture the scalar handle, not `this`: the platform owns a
      // DynamicLibrary-backed FFI wrapper that cannot cross isolates.
      final handle = engineHandle;
      await Isolate.run(() => _closeDesktopSession(handle));
    } catch (error) {
      debugPrint('Android desktop session close failed: $error');
    }
    _inputEngine = null;
  }

  Future<bool> _startInputPump() async {
    final events = ReceivePort();
    final ready = Completer<_InputPumpEndpoints>();
    final done = Completer<void>();
    _inputEvents = events;
    _inputPumpReady = ready;
    _inputPumpDone = done;
    events.listen(_handleInputEvent);

    try {
      _inputPump = await Isolate.spawn(
        _desktopInputPump,
        _InputPumpRequest(engineHandle: engineHandle, events: events.sendPort),
      );
    } catch (error) {
      events.close();
      _inputEvents = null;
      _inputPumpReady = null;
      _inputPumpDone = null;
      debugPrint('Android desktop input pump failed to start: $error');
      return false;
    }

    try {
      final endpoints = await ready.future.timeout(const Duration(seconds: 2));
      _inputSendPort = endpoints.commands;
      _inputPumpStop = endpoints.stop;
      return true;
    } catch (error) {
      debugPrint('Android desktop input pump did not become ready: $error');
      return false;
    }
  }

  void _handleInputEvent(Object? event) {
    if (event is _InputPumpReady) {
      final ready = _inputPumpReady;
      if (ready != null && !ready.isCompleted) {
        ready.complete(
          _InputPumpEndpoints(commands: event.commands, stop: event.stop),
        );
      }
      return;
    }
    if (event is _InputPumpFailure) {
      debugPrint('Android desktop input send failed: ${event.message}');
      return;
    }
    if (event is _InputPumpDone) {
      final done = _inputPumpDone;
      if (done != null && !done.isCompleted) done.complete();
    }
  }

  Future<void> _stopInputPump() async {
    final ready = _inputPumpReady;
    if (ready != null && !ready.isCompleted) {
      try {
        final endpoints = await ready.future.timeout(
          const Duration(seconds: 1),
        );
        _inputSendPort = endpoints.commands;
        _inputPumpStop = endpoints.stop;
      } catch (_) {}
    }
    _inputPumpStop?.send(const _InputPumpStop());
    final done = _inputPumpDone;
    if (done != null) {
      try {
        await done.future.timeout(const Duration(seconds: 2));
      } catch (_) {}
    }
    _inputPump?.kill(priority: Isolate.immediate);
    _inputPump = null;
    _inputSendPort = null;
    _inputPumpStop = null;
    _inputPumpReady = null;
    _inputPumpDone = null;
    _inputEvents?.close();
    _inputEvents = null;
  }

  // Kept as a diagnostic fallback for platforms without the native JNI reader;
  // the Android path no longer starts it.
  // ignore: unused_element
  Future<bool> _startFramePump() async {
    final events = ReceivePort();
    final ready = Completer<SendPort>();
    final done = Completer<void>();
    _frameEvents = events;
    _framePumpReady = ready;
    _framePumpDone = done;
    events.listen(_handleFrameEvent);

    try {
      _framePump = await Isolate.spawn(
        _desktopFramePump,
        _FramePumpRequest(
          engineHandle: engineHandle,
          events: events.sendPort,
          pollTimeoutMillis: _framePollTimeoutMillis,
          rootIsolateToken: ServicesBinding.rootIsolateToken,
        ),
      );
    } catch (error) {
      events.close();
      _frameEvents = null;
      _framePumpReady = null;
      _framePumpDone = null;
      debugPrint('Android desktop frame pump failed to start: $error');
      return false;
    }

    try {
      _framePumpStop = await ready.future.timeout(const Duration(seconds: 2));
      return true;
    } catch (error) {
      debugPrint('Android desktop frame pump did not become ready: $error');
      return false;
    }
  }

  Future<void> _stopFramePump() async {
    final ready = _framePumpReady;
    if (ready != null && !ready.isCompleted) {
      try {
        _framePumpStop = await ready.future.timeout(const Duration(seconds: 1));
      } catch (_) {}
    }
    _framePumpStop?.send(const _FramePumpStop());
    final done = _framePumpDone;
    if (done != null) {
      try {
        await done.future.timeout(const Duration(seconds: 2));
      } catch (_) {}
    }
    _framePump?.kill(priority: Isolate.immediate);
    _framePump = null;
    _framePumpStop = null;
    _framePumpReady = null;
    _framePumpDone = null;
    _frameEvents?.close();
    _frameEvents = null;
  }

  void _handleFrameEvent(Object? event) {
    if (event is _FramePumpReady) {
      final ready = _framePumpReady;
      if (ready != null && !ready.isCompleted) ready.complete(event.stop);
      return;
    }
    if (event is _FramePumpStats) {
      _decodedFrames += event.frames;
      _receivedBytes += event.bytes;
      _lastFrameAt = DateTime.now();
      return;
    }
    if (event is _FramePumpFailure) {
      debugPrint('Android desktop video poll failed: ${event.message}');
      if (!_closed) {
        _eventHandler?.call(
          DesktopTextureEvent(
            DesktopTextureEndReason.failed,
            message: event.message,
          ),
        );
      }
      return;
    }
    if (event is _FramePumpDone) {
      final done = _framePumpDone;
      if (done != null && !done.isCompleted) done.complete();
      if (!_closed) {
        _eventHandler?.call(
          const DesktopTextureEvent(DesktopTextureEndReason.closed),
        );
      }
    }
  }

  @override
  void setEventHandler(DesktopTextureEventHandler? handler) {
    _eventHandler = handler;
  }

  Future<Object?> _handleNativeMethod(MethodCall call) async {
    if (call.method == 'cursorStyle') {
      _applyCursorStyle(call.arguments);
      return null;
    }
    if (call.method != 'nativeEvent') return null;
    var reason = 'closed';
    String? message;
    final arguments = call.arguments;
    if (arguments is Map) {
      final rawReason = arguments['reason'];
      if (rawReason is String) reason = rawReason;
      final rawMessage = arguments['message'];
      if (rawMessage is String) message = rawMessage;
    }
    _eventHandler?.call(
      DesktopTextureEvent(
        reason == 'failed'
            ? DesktopTextureEndReason.failed
            : DesktopTextureEndReason.closed,
        message: message,
      ),
    );
    return null;
  }

  void _applyCursorStyle(Object? arguments) {
    if (arguments is! String || arguments.isEmpty) return;
    try {
      final decoded = jsonDecode(arguments);
      if (decoded is! Map) return;
      final image = decoded['image'];
      if (image is! String || image.isEmpty) return;
      final width = (decoded['width'] as num?)?.toDouble() ?? 0;
      final height = (decoded['height'] as num?)?.toDouble() ?? 0;
      if (width <= 0 || height <= 0) return;
      _cursorStyle.value = DesktopCursorStyle(
        image: Uint8List.fromList(base64Decode(image)),
        width: width,
        height: height,
        hotspotX: (decoded['hotspotX'] as num?)?.toDouble() ?? 0,
        hotspotY: (decoded['hotspotY'] as num?)?.toDouble() ?? 0,
        desktopWidth: (decoded['desktopWidth'] as num?)?.toDouble() ?? 0,
        desktopHeight: (decoded['desktopHeight'] as num?)?.toDouble() ?? 0,
      );
    } catch (error) {
      debugPrint('Android desktop cursor style ignored: $error');
    }
  }

  @override
  Future<DesktopTextureStats?> readStats() async {
    if (_closed) return null;
    var decodedFrames = _decodedFrames;
    var sourceFrames = _decodedFrames;
    var sourceBytes = _receivedBytes;
    var lastFrameAgeMs = -1;
    var p95FrameIntervalMs = 0;
    var maxFrameIntervalMs = 0;
    var jankFrames = 0;
    var decodeMs = -1;
    var codecDecodeMs = -1;
    var presentMs = -1;
    var hostEncodeMs = -1;
    var transportMs = -1;
    var droppedFrames = 0;
    var lateDrops = 0;
    var jitterDepth = 0;
    var codecName = '';
    var netCaptureMs = -1;
    var netEncodeMs = -1;
    var netRttMs = -1;
    var packetLossPercent = 0;
    var packetLossTenths = 0;
    var nackCount = 0;
    var fecRecovered = 0;
    var jitterMs = 0;
    var bufferMs = 0;
    var duplicatePackets = 0;
    var duplicateRecovered = 0;
    var recoveredPackets = 0;
    var engineVideoDrops = 0;
    var jitterDrops = 0;
    var decoderInputFrames = 0;
    var decoderInputDrops = 0;
    var decoderInputTimeouts = 0;
    var decoderQueueDepth = 0;
    var presentationDepth = 0;
    var presentationDrops = 0;
    var presentedFrames = 0;
    var keyframeCount = 0;
    var lastKeyframeAgeMs = -1;
    var bufferFrames = 0;
    var frameFps = 30;
    var audioActive = false;
    var audioPlaying = false;
    var audioMuted = false;
    var audioVolume = 1.0;
    var audioTrackReceived = false;
    var audioPacketsReceived = 0;
    var audioPacketsLost = 0;
    var audioPacketsLate = 0;
    var audioPacketsDropped = 0;
    var audioFramesDecoded = 0;
    var audioFramesPlayed = 0;
    var audioPlcFrames = 0;
    var audioDecodeErrors = 0;
    var audioJitterDepth = 0;
    var audioJitterMs = 0;
    var audioBytes = 0;
    var audioBitrateKbps = 0;
    var audioWriteErrors = 0;
    var audioSawPCM = false;
    var engineAudioDrops = 0;
    var audioClientError = '';
    var audioOutputError = '';
    try {
      final raw = await _channel.invokeMethod<Object?>('stats');
      if (raw is Map) {
        if (raw['decodedFrames'] is int) {
          decodedFrames = raw['decodedFrames'] as int;
        }
        if (raw['sourceFrames'] is int) {
          sourceFrames = raw['sourceFrames'] as int;
        }
        if (raw['sourceBytes'] is int) {
          sourceBytes = raw['sourceBytes'] as int;
        }
        if (raw['lastFrameAgeMs'] is int) {
          lastFrameAgeMs = raw['lastFrameAgeMs'] as int;
        }
        if (raw['p95FrameIntervalMs'] is int) {
          p95FrameIntervalMs = raw['p95FrameIntervalMs'] as int;
        }
        if (raw['maxFrameIntervalMs'] is int) {
          maxFrameIntervalMs = raw['maxFrameIntervalMs'] as int;
        }
        if (raw['jankFrames'] is int) {
          jankFrames = raw['jankFrames'] as int;
        }
        if (raw['decodeMs'] is int) {
          decodeMs = raw['decodeMs'] as int;
        }
        if (raw['codecDecodeMs'] is int) {
          codecDecodeMs = raw['codecDecodeMs'] as int;
        }
        if (raw['presentMs'] is int) {
          presentMs = raw['presentMs'] as int;
        }
        if (raw['hostEncodeMs'] is int) {
          hostEncodeMs = raw['hostEncodeMs'] as int;
        }
        if (raw['transportMs'] is int) {
          transportMs = raw['transportMs'] as int;
        }
        if (raw['droppedFrames'] is int) {
          droppedFrames = raw['droppedFrames'] as int;
        }
        if (raw['lateDrops'] is int) {
          lateDrops = raw['lateDrops'] as int;
        }
        if (raw['jitterDepth'] is int) {
          jitterDepth = raw['jitterDepth'] as int;
        }
        if (raw['codecName'] is String) {
          codecName = raw['codecName'] as String;
        }
        if (raw['captureToLocalMs'] is int) {
          netCaptureMs = raw['captureToLocalMs'] as int;
        }
        if (raw['encodeToLocalMs'] is int) {
          netEncodeMs = raw['encodeToLocalMs'] as int;
        }
        if (raw['clockRttMs'] is int) {
          netRttMs = raw['clockRttMs'] as int;
        }
        if (raw['packetLossPercent'] is int) {
          packetLossPercent = raw['packetLossPercent'] as int;
        }
        if (raw['packetLossTenths'] is int) {
          packetLossTenths = raw['packetLossTenths'] as int;
        }
        if (raw['nackRequests'] is int) {
          nackCount = raw['nackRequests'] as int;
        }
        if (raw['fecRecovered'] is int) {
          fecRecovered = raw['fecRecovered'] as int;
        }
        if (raw['jitterMs'] is int) {
          jitterMs = raw['jitterMs'] as int;
        }
        if (raw['bufferMs'] is int) {
          bufferMs = raw['bufferMs'] as int;
        }
        if (raw['duplicatePackets'] is int) {
          duplicatePackets = raw['duplicatePackets'] as int;
        }
        if (raw['duplicateRecovered'] is int) {
          duplicateRecovered = raw['duplicateRecovered'] as int;
        }
        if (raw['recoveredPackets'] is int) {
          recoveredPackets = raw['recoveredPackets'] as int;
        }
        if (raw['engineVideoDrops'] is int) {
          engineVideoDrops = raw['engineVideoDrops'] as int;
        }
        if (raw['jitterDrops'] is int) {
          jitterDrops = raw['jitterDrops'] as int;
        }
        if (raw['decoderInputFrames'] is int) {
          decoderInputFrames = raw['decoderInputFrames'] as int;
        }
        if (raw['decoderInputDrops'] is int) {
          decoderInputDrops = raw['decoderInputDrops'] as int;
        }
        if (raw['decoderInputTimeouts'] is int) {
          decoderInputTimeouts = raw['decoderInputTimeouts'] as int;
        }
        if (raw['decoderQueueDepth'] is int) {
          decoderQueueDepth = raw['decoderQueueDepth'] as int;
        }
        if (raw['presentationDepth'] is int) {
          presentationDepth = raw['presentationDepth'] as int;
        }
        if (raw['presentationDrops'] is int) {
          presentationDrops = raw['presentationDrops'] as int;
        }
        if (raw['presentedFrames'] is int) {
          presentedFrames = raw['presentedFrames'] as int;
        }
        if (raw['keyframeCount'] is int) {
          keyframeCount = raw['keyframeCount'] as int;
        }
        if (raw['lastKeyframeAgeMs'] is int) {
          lastKeyframeAgeMs = raw['lastKeyframeAgeMs'] as int;
        }
        if (raw['bufferFrames'] is int) {
          bufferFrames = raw['bufferFrames'] as int;
        }
        if (raw['frameFps'] is int) {
          frameFps = raw['frameFps'] as int;
        }
        if (raw['audioStarted'] is bool) {
          audioActive = raw['audioStarted'] as bool;
        }
        if (raw['audioPlaying'] is bool) {
          audioPlaying = raw['audioPlaying'] as bool;
        }
        if (raw['audioMuted'] is bool) {
          audioMuted = raw['audioMuted'] as bool;
        }
        if (raw['audioVolume'] is num) {
          audioVolume = (raw['audioVolume'] as num).toDouble();
        }
        if (raw['audioTrackReceived'] is bool) {
          audioTrackReceived = raw['audioTrackReceived'] as bool;
        }
        if (raw['audioPacketsReceived'] is int) {
          audioPacketsReceived = raw['audioPacketsReceived'] as int;
        }
        if (raw['audioPacketsLost'] is int) {
          audioPacketsLost = raw['audioPacketsLost'] as int;
        }
        if (raw['audioPacketsLate'] is int) {
          audioPacketsLate = raw['audioPacketsLate'] as int;
        }
        if (raw['audioPacketsDropped'] is int) {
          audioPacketsDropped = raw['audioPacketsDropped'] as int;
        }
        if (raw['audioFramesDecoded'] is int) {
          audioFramesDecoded = raw['audioFramesDecoded'] as int;
        }
        if (raw['audioFramesPlayed'] is int) {
          audioFramesPlayed = raw['audioFramesPlayed'] as int;
        }
        if (raw['audioPlcFrames'] is int) {
          audioPlcFrames = raw['audioPlcFrames'] as int;
        }
        if (raw['audioDecodeErrors'] is int) {
          audioDecodeErrors = raw['audioDecodeErrors'] as int;
        }
        if (raw['audioJitterDepth'] is int) {
          audioJitterDepth = raw['audioJitterDepth'] as int;
        }
        if (raw['audioJitterMs'] is int) {
          audioJitterMs = raw['audioJitterMs'] as int;
        }
        if (raw['audioBytes'] is int) {
          audioBytes = raw['audioBytes'] as int;
        }
        if (raw['audioBitrateKbps'] is int) {
          audioBitrateKbps = raw['audioBitrateKbps'] as int;
        }
        if (raw['audioWriteErrors'] is int) {
          audioWriteErrors = raw['audioWriteErrors'] as int;
        }
        if (raw['audioSawPCM'] is bool) {
          audioSawPCM = raw['audioSawPCM'] as bool;
        }
        if (raw['engineAudioDrops'] is int) {
          engineAudioDrops = raw['engineAudioDrops'] as int;
        }
        if (raw['audioClientError'] is String) {
          audioClientError = raw['audioClientError'] as String;
        }
        if (raw['audioOutputError'] is String) {
          audioOutputError = raw['audioOutputError'] as String;
        }
      }
    } catch (_) {
      // The native bridge may be between sessions; source counts still work
      // as a fallback for the diagnostics overlay.
    }
    final now = DateTime.now();
    final previousAt = _lastStatsSampleAt;
    if (previousAt != null) {
      final seconds = now.difference(previousAt).inMicroseconds / 1000000;
      if (seconds >= 0.5) {
        final source = sourceFrames - _lastSourceFrameCount;
        final decoded = decodedFrames - _lastDecodedFrameCount;
        debugPrint(
          'Android desktop pipeline source=${(source / seconds).round()}fps '
          'decoded=${(decoded / seconds).round()}fps',
        );
      }
    }
    _lastSourceFrameCount = sourceFrames;
    _lastDecodedFrameCount = decodedFrames;
    _lastStatsSampleAt = now;
    final lastFrameAge = lastFrameAgeMs >= 0
        ? Duration(milliseconds: lastFrameAgeMs)
        : (_lastFrameAt == null ? null : now.difference(_lastFrameAt!));
    return DesktopTextureStats(
      decodedFrames: decodedFrames,
      sourceFrames: sourceFrames,
      receivedBytes: sourceBytes,
      width: decodedFrames > 0 ? _frameWidth : null,
      height: decodedFrames > 0 ? _frameHeight : null,
      lastFrameAge: lastFrameAge,
      p95FrameIntervalMs: p95FrameIntervalMs,
      maxFrameIntervalMs: maxFrameIntervalMs,
      jankFrames: jankFrames,
      decodeMs: decodeMs,
      codecDecodeMs: codecDecodeMs,
      presentMs: presentMs,
      hostEncodeMs: hostEncodeMs,
      transportMs: transportMs,
      droppedFrames: droppedFrames,
      lateDrops: lateDrops,
      jitterDepth: jitterDepth,
      codecName: codecName,
      netCaptureMs: netCaptureMs,
      netEncodeMs: netEncodeMs,
      netRttMs: netRttMs,
      packetLossPercent: packetLossPercent,
      packetLossTenths: packetLossTenths,
      nackCount: nackCount,
      fecRecovered: fecRecovered,
      jitterMs: jitterMs,
      bufferMs: bufferMs,
      duplicatePackets: duplicatePackets,
      duplicateRecovered: duplicateRecovered,
      recoveredPackets: recoveredPackets,
      engineVideoDrops: engineVideoDrops,
      jitterDrops: jitterDrops,
      decoderInputFrames: decoderInputFrames,
      decoderInputDrops: decoderInputDrops,
      decoderInputTimeouts: decoderInputTimeouts,
      decoderQueueDepth: decoderQueueDepth,
      presentationDepth: presentationDepth,
      presentationDrops: presentationDrops,
      presentedFrames: presentedFrames,
      keyframeCount: keyframeCount,
      lastKeyframeAgeMs: lastKeyframeAgeMs,
      bufferFrames: bufferFrames,
      frameFps: frameFps,
      audioActive: audioActive,
      audioPlaying: audioPlaying,
      audioMuted: audioMuted,
      audioVolume: audioVolume,
      audioTrackReceived: audioTrackReceived,
      audioPacketsReceived: audioPacketsReceived,
      audioPacketsLost: audioPacketsLost,
      audioPacketsLate: audioPacketsLate,
      audioPacketsDropped: audioPacketsDropped,
      audioFramesDecoded: audioFramesDecoded,
      audioFramesPlayed: audioFramesPlayed,
      audioPlcFrames: audioPlcFrames,
      audioDecodeErrors: audioDecodeErrors,
      audioJitterDepth: audioJitterDepth,
      audioJitterMs: audioJitterMs,
      audioBytes: audioBytes,
      audioBitrateKbps: audioBitrateKbps,
      audioWriteErrors: audioWriteErrors,
      audioSawPCM: audioSawPCM,
      engineAudioDrops: engineAudioDrops,
      audioClientError: audioClientError,
      audioOutputError: audioOutputError,
    );
  }

  @override
  Future<void> dispose() async {
    if (_disposed) return;
    _disposed = true;
    _eventHandler = null;
    await close();
    _cursorStyle.dispose();
  }
}

String _startDesktopSession(int engineHandle, String offer) {
  final engine = AnyttyClientEngine.attach(engineHandle);
  return utf8.decode(engine.startDesktop(offer));
}

void _closeDesktopSession(int engineHandle) {
  AnyttyClientEngine.attach(engineHandle).closeDesktop();
}

final class _InputPumpRequest {
  const _InputPumpRequest({required this.engineHandle, required this.events});

  final int engineHandle;
  final SendPort events;
}

final class _InputPumpReady {
  const _InputPumpReady({required this.commands, required this.stop});

  final SendPort commands;
  final SendPort stop;
}

final class _InputPumpEndpoints {
  const _InputPumpEndpoints({required this.commands, required this.stop});

  final SendPort commands;
  final SendPort stop;
}

final class _InputPumpStop {
  const _InputPumpStop();
}

final class _InputPumpFailure {
  const _InputPumpFailure(this.message);

  final String message;
}

final class _InputPumpDone {
  const _InputPumpDone();
}

Future<void> _desktopInputPump(_InputPumpRequest request) async {
  final commands = ReceivePort();
  final stop = ReceivePort();
  request.events.send(
    _InputPumpReady(commands: commands.sendPort, stop: stop.sendPort),
  );
  try {
    final engine = AnyttyClientEngine.attach(request.engineHandle);
    var stopped = false;
    stop.listen((message) {
      if (message is _InputPumpStop) {
        stopped = true;
        commands.close();
        stop.close();
        request.events.send(const _InputPumpDone());
      }
    });
    commands.listen((message) {
      if (stopped || message is! Uint8List || message.isEmpty) return;
      try {
        engine.sendDesktopInput(message);
      } catch (error) {
        request.events.send(_InputPumpFailure(error.toString()));
      }
    });
  } catch (error) {
    request.events.send(_InputPumpFailure(error.toString()));
    commands.close();
    stop.close();
    request.events.send(const _InputPumpDone());
  }
}

final class _FramePumpRequest {
  const _FramePumpRequest({
    required this.engineHandle,
    required this.events,
    required this.pollTimeoutMillis,
    required this.rootIsolateToken,
  });

  final int engineHandle;
  final SendPort events;
  final int pollTimeoutMillis;
  final RootIsolateToken? rootIsolateToken;
}

final class _FramePumpReady {
  const _FramePumpReady(this.stop);

  final SendPort stop;
}

final class _FramePumpStop {
  const _FramePumpStop();
}

final class _FramePumpStats {
  const _FramePumpStats(this.frames, this.bytes);

  final int frames;
  final int bytes;
}

final class _FramePumpFailure {
  const _FramePumpFailure(this.message);

  final String message;
}

final class _FramePumpDone {
  const _FramePumpDone();
}

Future<void> _desktopFramePump(_FramePumpRequest request) async {
  final stop = ReceivePort();
  var stopped = false;
  stop.listen((message) {
    if (message is _FramePumpStop) stopped = true;
  });
  request.events.send(_FramePumpReady(stop.sendPort));

  final token = request.rootIsolateToken;
  if (token != null) {
    BackgroundIsolateBinaryMessenger.ensureInitialized(token);
  }
  // Decode frames travel on a separate channel whose Android handler runs on
  // a background task queue. The main-thread channel is still used for
  // texture/decoder setup, stats and teardown.
  final channel = MethodChannel('com.anytty.app/desktop-texture-frames');
  final batch = <Uint8List>[];
  var statsFrames = 0;
  var statsBytes = 0;
  var statsAt = DateTime.now();

  void sendStats() {
    if (statsFrames == 0 && statsBytes == 0) return;
    request.events.send(_FramePumpStats(statsFrames, statsBytes));
    statsFrames = 0;
    statsBytes = 0;
    statsAt = DateTime.now();
  }

  void sendBatch() {
    if (batch.isEmpty) return;
    final frames = List<Uint8List>.unmodifiable(batch);
    batch.clear();
    unawaited(
      channel.invokeMethod<void>('decodeFrames', frames).catchError((
        Object error,
      ) {
        request.events.send(_FramePumpFailure(error.toString()));
      }),
    );
  }

  try {
    final engine = AnyttyClientEngine.attach(request.engineHandle);
    while (!stopped) {
      final frame = engine.nextDesktopVideo(
        timeoutMillis: request.pollTimeoutMillis,
      );
      if (stopped) break;
      if (frame.isEmpty) {
        sendBatch();
        sendStats();
        continue;
      }
      batch.add(frame);
      statsFrames += 1;
      statsBytes += frame.length;
      // Send each frame immediately. Batching four 30 fps frames added up to
      // ~130 ms before the first frame reached MediaCodec. The method-channel
      // hop is cheap at 30 fps and latency is the product requirement.
      sendBatch();
      if (DateTime.now().difference(statsAt) >= const Duration(seconds: 1)) {
        sendStats();
      }
    }
    sendBatch();
    sendStats();
  } catch (error) {
    request.events.send(_FramePumpFailure(error.toString()));
  } finally {
    request.events.send(const _FramePumpDone());
    stop.close();
  }
}

/// Embeds the native MediaCodec SurfaceView in the Flutter tree. Hybrid
/// composition is used deliberately: the video surface must stay a real
/// SurfaceView, while Flutter controls are rendered above it.
final class _DesktopSurfaceView extends StatelessWidget {
  const _DesktopSurfaceView({
    super.key,
    required this.engineHandle,
    required this.codec,
    required this.width,
    required this.height,
    required this.fps,
  });

  final int engineHandle;
  final String codec;
  final int width;
  final int height;
  final int fps;

  @override
  Widget build(BuildContext context) {
    return PlatformViewLink(
      viewType: 'anytty.app/desktop_surface',
      onCreatePlatformView: (params) {
        final controller = PlatformViewsService.initExpensiveAndroidView(
          id: params.id,
          viewType: 'anytty.app/desktop_surface',
          layoutDirection: Directionality.of(context),
          creationParams: <String, Object>{
            'engineHandle': engineHandle,
            'codec': codec,
            'width': width,
            'height': height,
            'fps': fps,
          },
          creationParamsCodec: const StandardMessageCodec(),
          onFocus: () => params.onFocusChanged(true),
        );
        controller.addOnPlatformViewCreatedListener(
          params.onPlatformViewCreated,
        );
        return controller;
      },
      surfaceFactory: (context, controller) => AndroidViewSurface(
        controller: controller as AndroidViewController,
        hitTestBehavior: PlatformViewHitTestBehavior.transparent,
        gestureRecognizers: const <Factory<OneSequenceGestureRecognizer>>{},
      ),
    );
  }
}
