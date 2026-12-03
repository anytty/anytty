import 'dart:async';

import 'package:flutter/foundation.dart';

import '../domain/desktop_session.dart';
import '../domain/desktop_transport.dart';

/// UI-facing session controller shared by the mobile screen and any future
/// desktop GUI. It adds no media policy of its own: input/control rules live in
/// the [DesktopTransport] implementation.
final class DesktopSessionController extends ChangeNotifier {
  DesktopSessionController(this.transport) {
    transport.state.addListener(_onTransportState);
  }

  final DesktopTransport transport;

  DesktopSessionState get state => transport.state.value;

  /// Audio controls when the transport has an audio sink (Android today).
  /// Null lets the screen hide audio UI instead of inventing a stream.
  DesktopAudioControls? get audio {
    final current = transport;
    if (current is DesktopAudioControls) {
      return current as DesktopAudioControls;
    }
    return null;
  }

  Future<void> connect() => transport.connect();

  Future<void> disconnect() => transport.disconnect();

  Future<void> sendInput(DesktopInputEvent event) => transport.sendInput(event);

  Future<void> sendText(String text) => transport.sendText(text);

  Future<void> setControlMode(DesktopControlMode mode) =>
      transport.setControlMode(mode);

  Future<void> toggleControlMode() => setControlMode(
    state.controlMode == DesktopControlMode.control
        ? DesktopControlMode.viewOnly
        : DesktopControlMode.control,
  );

  Future<void> setAudioMuted(bool muted) =>
      audio?.setAudioMuted(muted) ?? Future<void>.value();

  Future<void> setAudioVolume(double volume) =>
      audio?.setAudioVolume(volume) ?? Future<void>.value();

  void _onTransportState() => notifyListeners();

  @override
  void dispose() {
    transport.state.removeListener(_onTransportState);
    unawaited(transport.dispose());
    super.dispose();
  }
}
