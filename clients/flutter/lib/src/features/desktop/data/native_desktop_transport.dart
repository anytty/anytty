import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';
import 'package:http/http.dart' as http;

import '../domain/desktop_session.dart';
import '../domain/desktop_transport.dart';
import 'desktop_texture_platform.dart';

/// Desktop transport with the Go/Pion client and a native video texture.
///
/// Signaling is a development HTTP harness for Phase 1. SDP/ICE, the input
/// data channel and H.264 depacketization stay in the Go engine; only decode
/// and render happen in VideoToolbox/MediaCodec behind [DesktopTexturePlatform].
///
/// Platforms that opt into [DesktopTextureMetrics] also provide real
/// decoder/meter values and an unexpected-close event. The transport polls the
/// meters once a second, hides the texture as soon as the session stops, and
/// turns peer close/failure into a retryable [DesktopSessionPhase.failed] state.
final class NativeDesktopTransport implements DesktopTransport {
  NativeDesktopTransport({
    required this.engineHandle,
    required this.host,
    this.token = '',
    DesktopTexturePlatform? platform,
    http.Client? httpClient,
    this.requestTimeout = const Duration(seconds: 20),
    this.statsPollInterval = const Duration(seconds: 1),
    this.frameStallTimeout = const Duration(seconds: 8),
  }) : _platform = platform ?? MethodChannelDesktopTexturePlatform(),
       _http = httpClient ?? http.Client() {
    if (_platform case final DesktopTextureMetrics metrics) {
      metrics.setEventHandler(_onPlatformEvent);
    }
  }

  final int engineHandle;
  final Uri host;
  final String token;
  final Duration requestTimeout;
  final Duration statsPollInterval;

  /// Fails the session when the decoder has produced a frame but no newer one
  /// arrives for this long. This is the safety net for peers that go silent
  /// without firing a native event. Set to [Duration.zero] to disable.
  final Duration frameStallTimeout;

  final DesktopTexturePlatform _platform;
  final http.Client _http;

  DesktopTextureMetrics? get _metrics => _platform is DesktopTextureMetrics
      ? _platform as DesktopTextureMetrics
      : null;

  final ValueNotifier<DesktopSessionState> _state = ValueNotifier(
    const DesktopSessionState(),
  );
  int? _textureId;
  String? _sessionId;
  Timer? _statsTimer;
  DesktopTextureStats? _lastPlatformStats;
  DateTime? _lastStatsAt;
  Future<void>? _cleanup;
  bool _disposed = false;
  int _generation = 0;

  @override
  ValueListenable<DesktopSessionState> get state => _state;

  @override
  Widget buildVideo(BuildContext context) {
    final textureId = _textureId;
    // Never keep a stale Texture visible after a failure/close: the texture
    // still holds the last decoded frame even when the peer is gone.
    if (textureId == null || !_state.value.isConnected) {
      return const ColoredBox(color: Color(0xFF000000));
    }
    return Texture(textureId: textureId);
  }

  @override
  Future<void> connect() async {
    if (_disposed) return;
    final cleanup = _cleanup;
    if (cleanup != null) await cleanup;
    if (_state.value.isConnected || _state.value.isBusy) return;

    _statsTimer?.cancel();
    _statsTimer = null;
    _lastPlatformStats = null;
    _lastStatsAt = null;
    _textureId = null;
    final previousSession = _sessionId;
    _sessionId = null;
    if (previousSession != null) {
      await _closeNativeSession();
      await _deleteSession(previousSession);
    }
    if (_disposed) return;
    final generation = ++_generation;
    _state.value = _state.value.copyWith(
      phase: DesktopSessionPhase.connecting,
      clearError: true,
    );

    var started = false;
    try {
      final offerPayload = await _postJson('/v1/desktop/offer', const {});
      if (_disposed || generation != _generation) return;
      final sessionId = offerPayload['sessionId'];
      final offer = offerPayload['offer'];
      if (sessionId is! String || offer is! String) {
        throw const FormatException('desktop offer response is incomplete');
      }
      final rawWidth = offerPayload['width'];
      final rawHeight = offerPayload['height'];
      final videoWidth = rawWidth is int && rawWidth > 0 ? rawWidth : null;
      final videoHeight = rawHeight is int && rawHeight > 0 ? rawHeight : null;
      _sessionId = sessionId;

      final startedTexture = await _platform.start(
        engineHandle: engineHandle,
        offer: offer,
      );
      started = true;
      if (_disposed || generation != _generation) {
        await _closeNativeSession();
        return;
      }
      await _postJson('/v1/desktop/answer', {
        'sessionId': sessionId,
        'answer': startedTexture.answer,
      });
      if (_disposed || generation != _generation) {
        await _closeNativeSession();
        return;
      }
      _textureId = startedTexture.textureId;
      _state.value = _state.value.copyWith(
        phase: DesktopSessionPhase.connected,
        // Resolution is real (the endpoint reports its capture size). fps,
        // bitrate and latency are filled by the decoder meter; until then they
        // stay unknown instead of showing invented defaults.
        stats: DesktopSessionStats(width: videoWidth, height: videoHeight),
        clearError: true,
      );
      _startStatsPolling(generation);
      await _sendControlMode(_state.value.controlMode);
    } catch (error) {
      if (_disposed || generation != _generation) return;
      if (started) {
        await _closeNativeSession();
      }
      await _deleteSession(_sessionId);
      _sessionId = null;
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
    _statsTimer?.cancel();
    _statsTimer = null;
    _lastPlatformStats = null;
    _lastStatsAt = null;
    _textureId = null;
    final sessionId = _sessionId;
    _sessionId = null;
    if (!_disposed) {
      _state.value = _state.value.copyWith(
        phase: DesktopSessionPhase.closed,
        clearError: true,
      );
    }
    await _closeNativeSession();
    await _deleteSession(sessionId);
  }

  @override
  Future<void> dispose() async {
    if (_disposed) return;
    await disconnect();
    _disposed = true;
    final cleanup = _cleanup;
    if (cleanup != null) await cleanup;
    _metrics?.setEventHandler(null);
    _http.close();
    _state.dispose();
  }

  @override
  Future<void> sendInput(DesktopInputEvent event) async {
    if (!_state.value.canControl) return;
    final payload = Uint8List.fromList(utf8.encode(jsonEncode(event.toJson())));
    try {
      await _platform.sendInput(payload);
    } catch (error) {
      await _fail('The input channel stopped responding: ${_describe(error)}');
    }
  }

  @override
  Future<void> sendText(String text) async {
    if (!_state.value.canControl || text.isEmpty) return;
    await sendInput(DesktopTextEvent(text));
  }

  @override
  Future<void> setControlMode(DesktopControlMode mode) async {
    if (_disposed) return;
    _state.value = _state.value.copyWith(controlMode: mode);
    if (_state.value.isConnected) {
      await _sendControlMode(mode);
    }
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
    double? bitrate;
    if (previous != null && previousAt != null) {
      final seconds = now.difference(previousAt).inMicroseconds / 1000000;
      if (seconds > 0) {
        final frameDelta = sample.decodedFrames - previous.decodedFrames;
        final byteDelta = sample.receivedBytes - previous.receivedBytes;
        if (frameDelta >= 0) fps = (frameDelta / seconds).round();
        if (byteDelta >= 0) {
          bitrate = byteDelta * 8 / seconds / 1000000;
        }
      }
    }
    _lastPlatformStats = sample;
    _lastStatsAt = now;

    final current = _state.value.stats;
    _state.value = _state.value.copyWith(
      stats: DesktopSessionStats(
        fps: fps ?? current.fps,
        latencyMs: current.latencyMs,
        bitrateMbps: bitrate ?? current.bitrateMbps,
        width: sample.width ?? current.width,
        height: sample.height ?? current.height,
      ),
    );

    final age = sample.lastFrameAge;
    if (frameStallTimeout > Duration.zero &&
        age != null &&
        age > frameStallTimeout) {
      await _fail(
        'Desktop video stalled for ${age.inSeconds}s; the host may be gone.',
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
        ),
      );
      return;
    }
    unawaited(_fail(event.message ?? 'The host closed the desktop session.'));
  }

  Future<void> _fail(String message) {
    if (_disposed) return Future<void>.value();
    final pending = _cleanup;
    if (pending != null) return pending;
    final cleanup = _finishFailure(message);
    _cleanup = cleanup;
    return cleanup.whenComplete(() {
      if (identical(_cleanup, cleanup)) _cleanup = null;
    });
  }

  Future<void> _finishFailure(String message) async {
    // Invalidate an in-flight connect so a late answer cannot resurrect a
    // session that has already failed.
    _generation += 1;
    _statsTimer?.cancel();
    _statsTimer = null;
    _lastPlatformStats = null;
    _lastStatsAt = null;
    // Drop the texture before notifying listeners so the next frame can never
    // paint the last image of a dead session under a "connected" header.
    _textureId = null;
    final sessionId = _sessionId;
    _sessionId = null;
    if (!_disposed) {
      _state.value = _state.value.copyWith(
        phase: DesktopSessionPhase.failed,
        error: message,
      );
    }
    await _closeNativeSession();
    await _deleteSession(sessionId);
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
      await _platform.close();
    } catch (_) {
      // The native bridge may already have torn the session down after a peer
      // failure; closing is best-effort.
    }
  }

  Future<Map<String, Object?>> _postJson(
    String path,
    Map<String, Object?> body,
  ) async {
    final response = await _http
        .post(
          host.resolve(path),
          headers: {
            'Content-Type': 'application/json',
            if (token.isNotEmpty) 'Authorization': 'Bearer $token',
          },
          body: jsonEncode(body),
        )
        .timeout(requestTimeout);
    if (response.statusCode < 200 || response.statusCode >= 300) {
      throw StateError(
        'desktop signaling $path failed: ${response.statusCode} '
        '${response.body}',
      );
    }
    final decoded = jsonDecode(response.body);
    if (decoded is! Map) {
      throw const FormatException('desktop signaling response is not a map');
    }
    return decoded.cast<String, Object?>();
  }

  Future<void> _deleteSession(String? sessionId) async {
    if (sessionId == null) return;
    try {
      await _http
          .delete(
            host.resolve('/v1/desktop/session/$sessionId'),
            headers: {if (token.isNotEmpty) 'Authorization': 'Bearer $token'},
          )
          .timeout(requestTimeout);
    } catch (_) {
      // The host may already be gone; disconnect is best-effort.
    }
  }

  String _describe(Object error) {
    final text = error.toString();
    return text.startsWith('Exception: ')
        ? text.substring('Exception: '.length)
        : text;
  }
}
