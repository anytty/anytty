import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';

import '../domain/desktop_display.dart';
import '../domain/desktop_session.dart';
import '../domain/desktop_transport.dart';
import '../../../native/anytty_client_engine.dart';
import 'desktop_signaling.dart';
import 'endpoint_desktop_signaling.dart';
import 'desktop_texture_platform.dart';

/// Desktop transport with a native video texture.
///
/// Production uses the authenticated access resource stream: encoded access
/// units arrive in the Go engine and only decode/render happen in
/// VideoToolbox/MediaCodec behind [DesktopTexturePlatform]. The dev HTTP
/// harness may still use the legacy Pion/SDP path.
///
/// Platforms that opt into [DesktopTextureMetrics] also provide real
/// decoder/meter values and an unexpected-close event. The transport polls the
/// meters once a second, hides the texture as soon as the session stops, and
/// turns peer close/failure into a retryable [DesktopSessionPhase.failed] state.
final class NativeDesktopTransport
    implements
        DesktopTransport,
        DesktopStreamSettingsTransport,
        DesktopCursorStyleSource,
        DesktopPointerCapture,
        DesktopAudioControls,
        DesktopFrameRateCapabilities,
        DesktopVideoCodecCapabilities {
  NativeDesktopTransport({
    required this.engineHandle,
    this.sessionHandle = 0,
    required this.signaling,
    DesktopTexturePlatform? platform,
    this.statsPollInterval = const Duration(seconds: 1),
    this.frameStallTimeout = const Duration(seconds: 8),
    this.autoReconnect = false,
  }) : _platform =
           platform ??
           createDesktopTexturePlatform(engineHandle: engineHandle) {
    if (_platform case final DesktopTextureMetrics metrics) {
      metrics.setEventHandler(_onPlatformEvent);
    }
  }

  final int engineHandle;
  final int sessionHandle;
  final DesktopSignaling signaling;
  final Duration statsPollInterval;

  /// Fails the session when the decoder has produced a frame but no newer one
  /// arrives for this long. This is the safety net for peers that go silent
  /// without firing a native event. Set to [Duration.zero] to disable.
  final Duration frameStallTimeout;

  /// Re-open the endpoint session after a peer/decoder failure. Production
  /// routes enable this; widget tests keep it off so they can assert a stable
  /// failed state.
  final bool autoReconnect;

  final DesktopTexturePlatform _platform;
  final ValueNotifier<DesktopCursorStyle?> _fallbackCursorStyle =
      ValueNotifier<DesktopCursorStyle?>(null);

  @override
  ValueListenable<DesktopCursorStyle?> get cursorStyle {
    final platform = _platform;
    if (platform is DesktopCursorStyleSource) {
      return (platform as DesktopCursorStyleSource).cursorStyle;
    }
    return _fallbackCursorStyle;
  }

  DesktopTextureMetrics? get _metrics => _platform is DesktopTextureMetrics
      ? _platform as DesktopTextureMetrics
      : null;

  DesktopAudioSink? get _audioSink =>
      _platform is DesktopAudioSink ? _platform as DesktopAudioSink : null;

  @override
  ValueListenable<DesktopAudioState> get audioState => _audioState;

  final ValueNotifier<DesktopSessionState> _state = ValueNotifier(
    const DesktopSessionState(),
  );
  final ValueNotifier<DesktopAudioState> _audioState = ValueNotifier(
    const DesktopAudioState(),
  );
  bool _audioMuted = false;
  double _audioVolume = 1.0;
  bool _audioSupported = false;
  String _audioStartError = '';
  int? _textureId;
  DesktopSignalingOffer? _offer;
  DesktopStreamSettings _streamSettings = const DesktopStreamSettings();
  Timer? _statsTimer;
  Timer? _reconnectTimer;
  int _reconnectAttempts = 0;
  bool _forceH264 = false;
  bool _disablePyroWave = false;
  bool _fallbackFpsApplied = false;
  bool _fallbackResolutionApplied = false;
  DesktopTextureStats? _lastPlatformStats;
  DateTime? _lastStatsAt;
  DateTime? _connectedAt;
  DateTime? _lastKeyframeRequestAt;
  Future<void>? _cleanup;
  bool _disposed = false;
  int _generation = 0;

  @override
  ValueListenable<DesktopSessionState> get state => _state;

  @override
  Future<List<int>> supportedFrameRates() async {
    final platform = _platform;
    if (platform is DesktopFrameRateCapabilities) {
      return (platform as DesktopFrameRateCapabilities).supportedFrameRates();
    }
    return const <int>[30, 60];
  }

  @override
  Future<List<String>> supportedVideoCodecs() => _supportedCodecs();

  @override
  Widget buildVideo(BuildContext context) {
    // Direct SurfaceView path: keep it below Flutter's gesture/HUD overlay.
    // It is rebuilt only when the widget tree reconnects; the platform view
    // owns the native MediaCodec surface.
    final surface = _platform;
    if (!_state.value.isConnected) {
      return const ColoredBox(color: Color(0xFF000000));
    }
    if (surface is DesktopSurfaceVideo) {
      final direct = surface as DesktopSurfaceVideo;
      if (direct.usesSurfaceView) return direct.buildSurfaceView(context);
    }
    final textureId = _textureId;
    // Never keep a stale Texture visible after a failure/close: the texture
    // still holds the last decoded frame even when the peer is gone.
    if (textureId == null || textureId < 0) {
      return const ColoredBox(color: Color(0xFF000000));
    }
    return Texture(textureId: textureId);
  }

  @override
  Future<void> connect() async {
    if (_disposed) return;
    _reconnectTimer?.cancel();
    _reconnectTimer = null;
    final cleanup = _cleanup;
    if (cleanup != null) {
      try {
        await cleanup;
      } catch (_) {
        // A failed teardown must not prevent the reconnect attempt.
      }
    }
    if (_state.value.isConnected || _state.value.isBusy) return;

    _statsTimer?.cancel();
    _statsTimer = null;
    _lastPlatformStats = null;
    _lastStatsAt = null;
    _connectedAt = null;
    _lastKeyframeRequestAt = null;
    _textureId = null;
    _audioSupported = false;
    _resetAudioState();
    final previous = _offer;
    _offer = null;
    if (previous != null) {
      await _closeNativeSession();
      await signaling.close(previous);
    }
    if (_disposed) return;

    final generation = ++_generation;
    _state.value = _state.value.copyWith(
      phase: DesktopSessionPhase.connecting,
      clearError: true,
    );

    DesktopSignalingOffer? offer;
    var started = false;
    try {
      final supportedCodecs = await _supportedCodecs();
      final requestedCodecs = _requestedCodecs(supportedCodecs);
      offer = await signaling.open(
        viewOnly: _state.value.controlMode == DesktopControlMode.viewOnly,
        settings: _streamSettings,
        codecs: requestedCodecs,
      );
      if (_disposed || generation != _generation) {
        await signaling.close(offer);
        return;
      }
      _offer = offer;

      final streamed = offer.sdp.isEmpty;
      if (streamed) {
        final endpointOffer = offer;
        if (sessionHandle == 0 ||
            endpointOffer is! EndpointDesktopSignalingOffer) {
          throw StateError('desktop stream session/resource is unavailable');
        }
        final engine = AnyttyClientEngine.attach(engineHandle);
        engine.startDesktopStream(
          sessionHandle,
          endpointOffer.resource.writeToBuffer(),
        );
      }
      final startedTexture = await _platform.start(
        engineHandle: engineHandle,
        offer: offer.sdp,
        width: offer.width,
        height: offer.height,
        fps: _streamSettings.fps,
        codec: offer.codec,
        nativePeer: !streamed,
      );
      started = true;
      if (_disposed || generation != _generation) {
        await _closeNativeSession();
        await signaling.close(offer);
        return;
      }
      if (!streamed) {
        await signaling.answer(offer, startedTexture.answer);
      }
      if (_disposed || generation != _generation) {
        await _closeNativeSession();
        await signaling.close(offer);
        return;
      }

      // Negotiate audio from the host offer, not from a device capability:
      // `test` and `ffmpeg-screen` sources deliberately have no audio m-line.
      // The m-line is authoritative even before the first RTP packet, so the
      // AudioTrack can be ready when the Opus stream starts.
      final audioSink = _audioSink;
      final hasAudio =
          !streamed &&
          RegExp(r'^m=audio ', multiLine: true).hasMatch(offer.sdp);
      if (audioSink != null && hasAudio) {
        _audioSupported = true;
        final startedAudio = await audioSink.startAudio(
          engineHandle: engineHandle,
        );
        if (startedAudio) {
          // AudioTrack starts at full volume/unmuted; re-apply the user's
          // preferences so mute/volume survive reconnects and codec fallback.
          await audioSink.setAudioMuted(_audioMuted);
          await audioSink.setAudioVolume(_audioVolume);
        }
        if (_disposed || generation != _generation) {
          await audioSink.stopAudio();
          await _closeNativeSession();
          await signaling.close(offer);
          return;
        }
        _audioStartError = startedAudio
            ? ''
            : 'Android audio output could not be started.';
        _audioState.value = DesktopAudioState(
          supported: true,
          active: startedAudio,
          playing: startedAudio,
          muted: _audioMuted,
          volume: _audioVolume,
          outputError: _audioStartError,
        );
        debugPrint(
          startedAudio
              ? 'desktop audio sink started'
              : 'desktop audio sink failed to start',
        );
      }

      _textureId = startedTexture.textureId;
      _connectedAt = DateTime.now();
      _state.value = _state.value.copyWith(
        phase: DesktopSessionPhase.connected,
        controlMode: offer.viewOnly
            ? DesktopControlMode.viewOnly
            : DesktopControlMode.control,
        // Resolution is real (the endpoint reports its capture size). fps,
        // bitrate and latency are filled by the decoder meter; until then they
        // stay unknown instead of showing invented defaults.
        stats: DesktopSessionStats(width: offer.width, height: offer.height),
        codec: offer.codec,
        displays: List<DesktopDisplay>.unmodifiable(offer.displays),
        selectedDisplayId: offer.selectedDisplayId,
        clearError: true,
      );
      _startStatsPolling(generation);
      await _sendControlMode(_state.value.controlMode);
    } catch (error) {
      if (_disposed || generation != _generation) return;
      if (started) {
        await _closeNativeSession();
      }
      if (offer != null) {
        await signaling.close(offer);
      }
      _offer = null;
      if (!_disposed) {
        _textureId = null;
        _state.value = _state.value.copyWith(
          phase: DesktopSessionPhase.failed,
          error: _describe(error),
        );
      }
    }
  }

  @override
  Future<void> disconnect() async {
    _generation += 1;
    _reconnectTimer?.cancel();
    _reconnectTimer = null;
    _statsTimer?.cancel();
    _statsTimer = null;
    _lastPlatformStats = null;
    _lastStatsAt = null;
    _connectedAt = null;
    _lastKeyframeRequestAt = null;
    _textureId = null;
    _audioSupported = false;
    _resetAudioState();
    final previous = _offer;
    _offer = null;
    if (!_disposed) {
      _state.value = _state.value.copyWith(
        phase: DesktopSessionPhase.closed,
        clearError: true,
      );
    }
    await _closeNativeSession();
    if (previous != null) {
      await signaling.close(previous);
    }
  }

  @override
  Future<void> dispose() async {
    if (_disposed) return;
    // Mark the transport dead before awaiting teardown. A pending input event
    // or stats callback from the popped desktop route must not touch the
    // ValueNotifier after dispose.
    _disposed = true;
    _reconnectTimer?.cancel();
    _reconnectTimer = null;
    await disconnect();
    final cleanup = _cleanup;
    if (cleanup != null) await cleanup;
    _metrics?.setEventHandler(null);
    _fallbackCursorStyle.dispose();
    _state.dispose();
    _audioState.dispose();
  }

  @override
  void setStreamSettings(DesktopStreamSettings settings) {
    _streamSettings = settings;
    // An explicit settings change is a fresh codec choice. Allow Auto to try
    // PyroWave/H.265 again after an automatic fallback.
    _forceH264 = false;
    _disablePyroWave = false;
    _fallbackFpsApplied = false;
    _fallbackResolutionApplied = false;
  }

  Future<List<String>> _supportedCodecs() async {
    final platform = _platform;
    if (platform is! DesktopTextureCodecs) return const <String>['h264'];
    try {
      final codecs = await (platform as DesktopTextureCodecs)
          .supportedVideoCodecs();
      if (codecs.isNotEmpty) return codecs;
    } catch (_) {
      // Capability probing is advisory; H.264 is always available.
    }
    return const <String>['h264'];
  }

  List<String> _requestedCodecs(List<String> supported) {
    if (_forceH264 ||
        _streamSettings.codecPreference == DesktopVideoCodecPreference.h264) {
      return const <String>['h264'];
    }
    var hasPyroWave = false;
    var hasH265 = false;
    var hasH264 = false;
    for (final codec in supported) {
      final normalized = codec.toLowerCase();
      if (normalized == 'pyrowave' || normalized == 'pyro') {
        hasPyroWave = true;
      } else if (normalized == 'h265' || normalized == 'hevc') {
        hasH265 = true;
      } else if (normalized == 'h264' || normalized == 'avc') {
        hasH264 = true;
      }
    }
    final ordered = <String>[];
    // PyroWave is manual opt-in only (requires hardware Metal/Vulkan on both
    // sides and is recommended on high-bandwidth links). Auto always prefers
    // hardware H.265 -> H.264.
    final wantPyroWave =
        _streamSettings.codecPreference ==
            DesktopVideoCodecPreference.pyrowave &&
        !_disablePyroWave &&
        hasPyroWave;
    if (wantPyroWave) {
      ordered.add('pyrowave');
    }
    if (hasH265) {
      ordered.add('h265');
    }
    if (hasH264 || !ordered.contains('h264')) {
      ordered.add('h264');
    }
    return ordered;
  }

  @override
  Future<bool> setPointerCapture({
    required bool enabled,
    String mode = 'relative',
    double sensitivity = 1.0,
  }) async {
    final platform = _platform;
    final capture = platform is DesktopPointerCapture
        ? platform as DesktopPointerCapture
        : null;
    if (capture != null) {
      return capture.setPointerCapture(
        enabled: enabled,
        mode: mode,
        sensitivity: sensitivity,
      );
    }
    return false;
  }

  @override
  Future<void> sendInput(DesktopInputEvent event) async {
    if (_disposed || !_state.value.canControl) return;
    final wire = event.toJson()
      ..['sentAt'] = DateTime.now().millisecondsSinceEpoch;
    final payload = Uint8List.fromList(utf8.encode(jsonEncode(wire)));
    try {
      await _platform.sendInput(payload);
    } catch (error) {
      await _fail('The input channel stopped responding: ${_describe(error)}');
    }
  }

  @override
  Future<void> sendText(String text) async {
    if (_disposed || !_state.value.canControl || text.isEmpty) return;
    await sendInput(DesktopTextEvent(text));
  }

  @override
  Future<void> setControlMode(DesktopControlMode mode) async {
    if (_disposed) return;
    _state.value = _state.value.copyWith(controlMode: mode);
    final offer = _offer;
    if (!_state.value.isConnected || offer == null) return;

    // The authenticated command is authoritative for the endpoint. The
    // data-channel control frame remains for the dev HTTP host and is ignored
    // by the access endpoint.
    try {
      await signaling.setViewOnly(offer, mode == DesktopControlMode.viewOnly);
    } catch (_) {
      // The peer may be closing; the endpoint keeps its previous mode.
    }
    await _sendControlMode(mode);
  }

  void _startStatsPolling(int generation) {
    _statsTimer?.cancel();
    _statsTimer = null;
    _lastPlatformStats = null;
    _lastStatsAt = null;
    final metrics = _metrics;
    if (metrics == null || statsPollInterval <= Duration.zero) return;
    _statsTimer = Timer.periodic(statsPollInterval, (_) {
      unawaited(_pollStats(metrics, generation));
    });
  }

  Future<void> _pollStats(DesktopTextureMetrics metrics, int generation) async {
    if (_disposed || generation != _generation || !_state.value.isConnected) {
      return;
    }
    DesktopTextureStats? sample;
    try {
      sample = await metrics.readStats();
    } catch (_) {
      // Stats are diagnostic: a transient method-channel failure must not
      // tear down a healthy media session.
      return;
    }
    if (_disposed ||
        generation != _generation ||
        !_state.value.isConnected ||
        sample == null) {
      return;
    }

    final now = DateTime.now();
    final previous = _lastPlatformStats;
    final previousAt = _lastStatsAt;
    int? fps;
    int? sourceFps;
    double? bitrate;
    if (previous != null && previousAt != null) {
      final seconds = now.difference(previousAt).inMicroseconds / 1000000;
      if (seconds > 0) {
        final frameDelta = sample.decodedFrames - previous.decodedFrames;
        final sourceDelta = sample.sourceFrames - previous.sourceFrames;
        final byteDelta = sample.receivedBytes - previous.receivedBytes;
        if (frameDelta >= 0) fps = (frameDelta / seconds).round();
        if (sourceDelta >= 0) sourceFps = (sourceDelta / seconds).round();
        if (byteDelta >= 0) {
          bitrate = byteDelta * 8 / seconds / 1000000;
        }
      }
    }
    final previousDroppedFrames = previous?.droppedFrames ?? 0;
    _lastPlatformStats = sample;
    _lastStatsAt = now;

    // The H.265 hardware decoder on some devices cannot sustain 60 fps at
    // desktop resolution. Once it has dropped a meaningful number of frames,
    // prefer the stable H.264 hardware path for the next session instead of
    // looping through keyframe requests and visible mosaic.
    if (_state.value.codec == 'h265' &&
        !_forceH264 &&
        sample.droppedFrames >= 120 &&
        sample.droppedFrames > previousDroppedFrames &&
        (sample.p95FrameIntervalMs >= 50 || sample.maxFrameIntervalMs >= 200)) {
      _forceH264 = true;
      await _fail(
        'H.265 decoder is dropping frames; switching to H.264 for stability.',
        switchCodec: true,
      );
      return;
    }

    // GATE: request a keyframe only for a drop burst (10+), only after a
    // 200 ms+ frame gap, and at most once per 5 s. A single decoder-queue drop
    // is usually a scheduling hiccup, not a transport hole; the Go reader
    // already asks for an IDR when RTP packets are missing. Requesting a new
    // 270 KB keyframe for every dropped P-frame creates a keyframe storm that
    // feeds the queue it is trying to repair.
    final droppedDelta = sample.droppedFrames - previousDroppedFrames;
    if (droppedDelta >= 10 &&
        sample.maxFrameIntervalMs >= 200 &&
        _state.value.isConnected) {
      final lastRequest = _lastKeyframeRequestAt;
      if (lastRequest == null ||
          now.difference(lastRequest) >= const Duration(seconds: 5)) {
        _lastKeyframeRequestAt = now;
        unawaited(_requestKeyframe());
      }
    }

    final current = _state.value.stats;
    _state.value = _state.value.copyWith(
      stats: DesktopSessionStats(
        fps: fps ?? current.fps,
        sourceFps: sourceFps ?? current.sourceFps,
        latencyMs: current.latencyMs,
        bitrateMbps: bitrate ?? current.bitrateMbps,
        width: sample.width ?? current.width,
        height: sample.height ?? current.height,
        p95FrameIntervalMs: sample.p95FrameIntervalMs,
        maxFrameIntervalMs: sample.maxFrameIntervalMs,
        jankFrames: sample.jankFrames,
        decodeMs: sample.decodeMs,
        codecDecodeMs: sample.codecDecodeMs,
        presentMs: sample.presentMs,
        hostEncodeMs: sample.hostEncodeMs,
        transportMs: sample.transportMs,
        droppedFrames: sample.droppedFrames,
        lateDrops: sample.lateDrops,
        jitterDepth: sample.jitterDepth,
        codecName: sample.codecName,
        netCaptureMs: sample.netCaptureMs,
        netEncodeMs: sample.netEncodeMs,
        netRttMs: sample.netRttMs,
        packetLossPercent: sample.packetLossPercent,
        packetLossTenths: sample.packetLossTenths,
        nackCount: sample.nackCount,
        fecRecovered: sample.fecRecovered,
        jitterMs: sample.jitterMs,
        bufferMs: sample.bufferMs,
        duplicatePackets: sample.duplicatePackets,
        duplicateRecovered: sample.duplicateRecovered,
        recoveredPackets: sample.recoveredPackets,
        engineVideoDrops: sample.engineVideoDrops,
        jitterDrops: sample.jitterDrops,
        decoderInputFrames: sample.decoderInputFrames,
        decoderInputDrops: sample.decoderInputDrops,
        decoderInputTimeouts: sample.decoderInputTimeouts,
        decoderQueueDepth: sample.decoderQueueDepth,
        presentationDepth: sample.presentationDepth,
        presentationDrops: sample.presentationDrops,
        presentedFrames: sample.presentedFrames,
        keyframeCount: sample.keyframeCount,
        lastKeyframeAgeMs: sample.lastKeyframeAgeMs,
        bufferFrames: sample.bufferFrames,
        frameFps: sample.frameFps,
      ),
    );

    if (_audioSupported) {
      final audioTotal = sample.audioPacketsReceived + sample.audioPacketsLost;
      final audioLossPercent = audioTotal > 0
          ? (sample.audioPacketsLost * 100 / audioTotal).round()
          : 0;
      _audioState.value = DesktopAudioState(
        supported: true,
        active: sample.audioActive,
        playing: sample.audioPlaying,
        muted: _audioMuted,
        volume: _audioVolume,
        trackReceived: sample.audioTrackReceived,
        bitrateKbps: sample.audioBitrateKbps,
        jitterBufferMs: sample.audioJitterMs,
        jitterDepth: sample.audioJitterDepth,
        framesDecoded: sample.audioFramesDecoded,
        framesPlayed: sample.audioFramesPlayed,
        packetsReceived: sample.audioPacketsReceived,
        packetsLost: sample.audioPacketsLost,
        packetsLate: sample.audioPacketsLate,
        packetsDropped: sample.audioPacketsDropped,
        packetLossPercent: audioLossPercent,
        plcFrames: sample.audioPlcFrames,
        decodeErrors: sample.audioDecodeErrors,
        engineDrops: sample.engineAudioDrops,
        writeErrors: sample.audioWriteErrors,
        clientError: sample.audioClientError,
        outputError: sample.audioOutputError.isNotEmpty
            ? sample.audioOutputError
            : _audioStartError,
      );
    }

    final age = sample.lastFrameAge;
    final connectedAt = _connectedAt;
    if (age != null && age < const Duration(seconds: 2)) {
      _reconnectAttempts = 0;
    }
    final connectedLongEnough =
        connectedAt == null ||
        DateTime.now().difference(connectedAt) > frameStallTimeout;
    if (frameStallTimeout > Duration.zero &&
        connectedLongEnough &&
        age != null &&
        age > frameStallTimeout) {
      await _fail(
        'Desktop video stalled for ${age.inSeconds}s; the host may be gone.',
        switchCodec: true,
      );
    }
  }

  void _onPlatformEvent(DesktopTextureEvent event) {
    if (_disposed) return;
    final phase = _state.value.phase;
    if (phase != DesktopSessionPhase.connected && !_state.value.isBusy) {
      return;
    }
    if (event.reason == DesktopTextureEndReason.failed) {
      unawaited(
        _fail(
          event.message ?? 'The native desktop decoder stopped unexpectedly.',
          switchCodec: true,
        ),
      );
      return;
    }
    unawaited(_fail(event.message ?? 'The host closed the desktop session.'));
  }

  Future<void> _fail(String message, {bool switchCodec = false}) {
    if (_disposed) return Future<void>.value();
    final pending = _cleanup;
    if (pending != null) return pending;
    final cleanup = _finishFailure(message, switchCodec: switchCodec);
    _cleanup = cleanup;
    return cleanup.whenComplete(() {
      if (identical(_cleanup, cleanup)) _cleanup = null;
    });
  }

  /// Lower the next request when a decoder/transport failure is not caused
  /// by the codec alone. The order is FPS, then capture resolution, so a
  /// 4K/90 request degrades to a known-good 720p/30 path instead of looping.
  void _lowerMediaFallback() {
    if (!_fallbackFpsApplied && _streamSettings.fps > 30) {
      _fallbackFpsApplied = true;
      _streamSettings = _streamSettings.copyWith(
        fps: _streamSettings.fps > 60 ? 60 : 30,
      );
      debugPrint('desktop fallback: lowering fps to ${_streamSettings.fps}');
      return;
    }
    if (!_fallbackResolutionApplied &&
        (_streamSettings.width > 1280 || _streamSettings.height > 832)) {
      _fallbackResolutionApplied = true;
      _streamSettings = _streamSettings.copyWith(width: 1280, height: 832);
      debugPrint('desktop fallback: lowering resolution to 1280x832');
    }
  }

  Future<void> _finishFailure(
    String message, {
    bool switchCodec = false,
  }) async {
    // Invalidate an in-flight connect so a late answer cannot resurrect a
    // session that has already failed.
    _generation += 1;
    _statsTimer?.cancel();
    _statsTimer = null;
    _lastPlatformStats = null;
    _lastStatsAt = null;
    _connectedAt = null;
    _lastKeyframeRequestAt = null;
    // Drop the texture before notifying listeners so the next frame can never
    // paint the last image of a dead session under a "connected" header.
    _textureId = null;
    _audioSupported = false;
    _resetAudioState();
    final offer = _offer;
    _offer = null;
    if (switchCodec) {
      final failedCodec = offer?.codec ?? _state.value.codec;
      if (failedCodec == 'pyrowave' || failedCodec == 'pyro') {
        // A black PyroWave decoder must not keep receiving intra frames.
        // Reconnect through the H.265/H.264 path and remember the choice for
        // this session so an immediate retry cannot loop back to PyroWave.
        _disablePyroWave = true;
      } else if (failedCodec == 'h265') {
        // Do not keep retrying a codec/decoder combination that just failed.
        // A peer close or transport disconnect is not a decoder failure and
        // should reconnect with H.265 when the host still offers it.
        _forceH264 = true;
      } else {
        _lowerMediaFallback();
      }
    }
    if (!_disposed) {
      _state.value = _state.value.copyWith(
        phase: DesktopSessionPhase.failed,
        error: message,
      );
    }
    // Schedule before awaiting best-effort teardown. Some platform close
    // paths can block for seconds; the reconnect must not depend on them.
    _scheduleReconnect();
    await _closeNativeSession();
    if (offer != null) {
      try {
        await signaling.close(offer);
      } catch (_) {
        // The access session may already be gone.
      }
    }
  }

  void _scheduleReconnect() {
    if (!autoReconnect || _disposed) return;
    _reconnectTimer?.cancel();
    _reconnectAttempts += 1;
    final delay = switch (_reconnectAttempts) {
      1 => const Duration(seconds: 1),
      2 => const Duration(seconds: 2),
      3 => const Duration(seconds: 5),
      _ => const Duration(seconds: 10),
    };
    debugPrint(
      'desktop reconnect scheduled in ${delay.inSeconds}s '
      '(attempt $_reconnectAttempts, h264=$_forceH264)',
    );
    _reconnectTimer = Timer(delay, () {
      if (!_disposed) unawaited(connect());
    });
  }

  Future<void> _requestKeyframe() async {
    if (_disposed || !_state.value.isConnected) return;
    final payload = Uint8List.fromList(
      utf8.encode(jsonEncode({'type': 'keyframe'})),
    );
    try {
      await _platform.sendInput(payload);
      debugPrint('desktop decoder drop: requested keyframe');
    } catch (_) {
      // The data channel may be reconnecting; the native decoder's stall
      // watchdog still prevents a permanently frozen texture.
    }
  }

  @override
  Future<void> setAudioMuted(bool muted) async {
    if (_disposed || _audioMuted == muted) return;
    _audioMuted = muted;
    _audioState.value = _audioState.value.copyWith(muted: muted);
    try {
      await _audioSink?.setAudioMuted(muted);
    } catch (error) {
      debugPrint('desktop audio mute failed: $error');
      _audioState.value = _audioState.value.copyWith(
        outputError: 'Android audio mute failed: $error',
      );
    }
  }

  @override
  Future<void> setAudioVolume(double volume) async {
    if (_disposed) return;
    final clamped = volume.clamp(0.0, 1.0);
    if ((_audioVolume - clamped).abs() < 0.001) return;
    _audioVolume = clamped;
    _audioState.value = _audioState.value.copyWith(volume: clamped);
    try {
      await _audioSink?.setAudioVolume(clamped);
    } catch (error) {
      debugPrint('desktop audio volume failed: $error');
      _audioState.value = _audioState.value.copyWith(
        outputError: 'Android audio volume failed: $error',
      );
    }
  }

  /// Returns audio to its unsupported/idle state while preserving the user's
  /// mute/volume preference for the next session.
  void _resetAudioState() {
    _audioStartError = '';
    _audioState.value = DesktopAudioState(
      muted: _audioMuted,
      volume: _audioVolume,
    );
  }

  Future<void> _sendControlMode(DesktopControlMode mode) async {
    final payload = Uint8List.fromList(
      utf8.encode(
        jsonEncode({
          'type': 'control',
          'mode': mode == DesktopControlMode.viewOnly ? 'viewOnly' : 'control',
        }),
      ),
    );
    try {
      await _platform.sendInput(payload);
    } catch (_) {
      // The data channel may not be open yet; the host defaults to control and
      // the mode is re-sent when the session connects.
    }
  }

  Future<void> _closeNativeSession() async {
    try {
      await _audioSink?.stopAudio();
    } catch (_) {
      // The output device may already be gone after a peer failure.
    }
    try {
      await _platform.close();
    } catch (_) {
      // The native bridge may already have torn the session down after a peer
      // failure; closing is best-effort.
    }
  }

  String _describe(Object error) {
    final text = error.toString();
    return text.startsWith('Exception: ')
        ? text.substring('Exception: '.length)
        : text;
  }
}
