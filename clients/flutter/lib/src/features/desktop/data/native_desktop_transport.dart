import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';

import '../domain/desktop_session.dart';
import '../domain/desktop_transport.dart';
import 'desktop_signaling.dart';
import 'desktop_texture_platform.dart';

/// Desktop transport with the Go/Pion client and a native video texture.
///
/// SDP/ICE, the input data channel and H.264 depacketization stay in the Go
/// engine; only decode and render happen in VideoToolbox/MediaCodec behind
/// [DesktopTexturePlatform]. Signaling is supplied by the caller: the
/// authenticated endpoint access session in production, or the explicit dev
/// HTTP harness for `ANYTTY_DESKTOP_HOST`.
final class NativeDesktopTransport implements DesktopTransport {
  NativeDesktopTransport({
    required this.engineHandle,
    required this.signaling,
    DesktopTexturePlatform? platform,
  }) : _platform =
           platform ?? createDesktopTexturePlatform(engineHandle: engineHandle);

  final int engineHandle;
  final DesktopSignaling signaling;
  final DesktopTexturePlatform _platform;

  final ValueNotifier<DesktopSessionState> _state = ValueNotifier(
    const DesktopSessionState(),
  );
  int? _textureId;
  DesktopSignalingOffer? _offer;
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

    DesktopSignalingOffer? offer;
    var started = false;
    try {
      offer = await signaling.open(
        viewOnly: _state.value.controlMode == DesktopControlMode.viewOnly,
      );
      _offer = offer;

      final startedTexture = await _platform.start(
        engineHandle: engineHandle,
        offer: offer.sdp,
        width: offer.width,
        height: offer.height,
      );
      started = true;
      await signaling.answer(offer, startedTexture.answer);
      if (_disposed) {
        await _platform.close();
        await signaling.close(offer);
        return;
      }
      _textureId = startedTexture.textureId;
      _state.value = _state.value.copyWith(
        phase: DesktopSessionPhase.connected,
        controlMode: offer.viewOnly
            ? DesktopControlMode.viewOnly
            : DesktopControlMode.control,
        stats: DesktopSessionStats(
          fps: 30,
          width: offer.width,
          height: offer.height,
        ),
        clearError: true,
      );
    } catch (error) {
      if (started) {
        await _platform.close();
      }
      if (offer != null) {
        await signaling.close(offer);
      }
      _offer = null;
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
    final offer = _offer;
    _offer = null;
    if (offer != null) {
      await signaling.close(offer);
    }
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
}
