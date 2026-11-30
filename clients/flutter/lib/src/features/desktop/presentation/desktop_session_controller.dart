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

  void _onTransportState() => notifyListeners();

  @override
  void dispose() {
    transport.state.removeListener(_onTransportState);
    unawaited(transport.dispose());
    super.dispose();
  }
}
