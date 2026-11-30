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
final class NativeDesktopTransport implements DesktopTransport {
  NativeDesktopTransport({
    required this.engineHandle,
    required this.host,
    this.token = '',
    DesktopTexturePlatform? platform,
    http.Client? httpClient,
    this.requestTimeout = const Duration(seconds: 20),
  }) : _platform =
           platform ?? createDesktopTexturePlatform(engineHandle: engineHandle),
       _http = httpClient ?? http.Client();

  final int engineHandle;
  final Uri host;
  final String token;
  final Duration requestTimeout;
  final DesktopTexturePlatform _platform;
  final http.Client _http;

  final ValueNotifier<DesktopSessionState> _state = ValueNotifier(
    const DesktopSessionState(),
  );
  int? _textureId;
  String? _sessionId;
  bool _disposed = false;

  @override
  ValueListenable<DesktopSessionState> get state => _state;

  @override
  Widget buildVideo(BuildContext context) {
    final textureId = _textureId;
    if (textureId == null) {
      return const ColoredBox(color: Color(0xFF000000));
    }
    return Texture(textureId: textureId);
  }

  @override
  Future<void> connect() async {
    if (_disposed) return;
    if (_state.value.isConnected || _state.value.isBusy) return;
    _state.value = _state.value.copyWith(
      phase: DesktopSessionPhase.connecting,
      clearError: true,
    );

    var started = false;
    try {
      final offerPayload = await _postJson('/v1/desktop/offer', const {});
      final sessionId = offerPayload['sessionId'];
      final offer = offerPayload['offer'];
      if (sessionId is! String || offer is! String) {
        throw const FormatException('desktop offer response is incomplete');
      }
      final rawWidth = offerPayload['width'];
      final rawHeight = offerPayload['height'];
      final videoWidth = rawWidth is int && rawWidth > 0 ? rawWidth : 1280;
      final videoHeight = rawHeight is int && rawHeight > 0 ? rawHeight : 720;
      _sessionId = sessionId;

      final startedTexture = await _platform.start(
        engineHandle: engineHandle,
        offer: offer,
        width: videoWidth,
        height: videoHeight,
      );
      started = true;
      await _postJson('/v1/desktop/answer', {
        'sessionId': sessionId,
        'answer': startedTexture.answer,
      });
      if (_disposed) {
        await _platform.close();
        return;
      }
      _textureId = startedTexture.textureId;
      _state.value = _state.value.copyWith(
        phase: DesktopSessionPhase.connected,
        stats: DesktopSessionStats(
          fps: 30,
          width: videoWidth,
          height: videoHeight,
        ),
        clearError: true,
      );
      await _sendControlMode(_state.value.controlMode);
    } catch (error) {
      if (started) {
        await _platform.close();
      }
      await _deleteSession();
      if (!_disposed) {
        _state.value = _state.value.copyWith(
          phase: DesktopSessionPhase.failed,
          error: error.toString(),
        );
      }
    }
  }

  @override
  Future<void> disconnect() async {
    await _platform.close();
    await _deleteSession();
    _textureId = null;
    if (!_disposed) {
      _state.value = _state.value.copyWith(
        phase: DesktopSessionPhase.closed,
        clearError: true,
      );
    }
  }

  @override
  Future<void> dispose() async {
    if (_disposed) return;
    await disconnect();
    _disposed = true;
    _http.close();
    _state.dispose();
  }

  @override
  Future<void> sendInput(DesktopInputEvent event) async {
    if (!_state.value.canControl) return;
    final payload = Uint8List.fromList(utf8.encode(jsonEncode(event.toJson())));
    await _platform.sendInput(payload);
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
      // The data channel may not be open yet; the host defaults to control.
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

  Future<void> _deleteSession() async {
    final sessionId = _sessionId;
    _sessionId = null;
    if (sessionId == null) return;
    try {
      await _http
          .delete(
            host.resolve('/v1/desktop/session/$sessionId'),
            headers: {
              if (token.isNotEmpty) 'Authorization': 'Bearer $token',
            },
          )
          .timeout(requestTimeout);
    } catch (_) {
      // The host may already be gone; disconnect is best-effort.
    }
  }
}
