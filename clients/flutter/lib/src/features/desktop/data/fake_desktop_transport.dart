import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';

import '../domain/desktop_session.dart';
import '../domain/desktop_transport.dart';
import '../presentation/fake_desktop_video.dart';

/// Local, transport-free desktop session used by the app preview and tests.
///
/// It deliberately exercises the same session/input/control-mode API as the
/// future WebRTC transport, so the screen and a future desktop GUI do not
/// depend on the media implementation.
final class FakeDesktopTransport implements DesktopTransport {
  FakeDesktopTransport({
    this.connectDelay = const Duration(milliseconds: 350),
    this.stats = const DesktopSessionStats(
      fps: 60,
      width: 1920,
      height: 1080,
    ),
  });

  final Duration connectDelay;
  final DesktopSessionStats stats;

  final ValueNotifier<DesktopSessionState> _state = ValueNotifier(
    const DesktopSessionState(),
  );
  final ValueNotifier<DesktopInputEvent?> _lastInput = ValueNotifier(null);
  Timer? _statsTimer;
  bool _disposed = false;
  int _statsTick = 0;

  @override
  ValueListenable<DesktopSessionState> get state => _state;

  /// Last input accepted by the fake host; used by the test pattern and tests.
  ValueListenable<DesktopInputEvent?> get lastInput => _lastInput;

  @override
  Widget buildVideo(BuildContext context) {
    return FakeDesktopVideo(state: _state, lastInput: _lastInput);
  }

  @override
  Future<void> connect() async {
    if (_disposed) return;
    _state.value = _state.value.copyWith(
      phase: DesktopSessionPhase.connecting,
      clearError: true,
    );
    await Future<void>.delayed(connectDelay);
    if (_disposed) return;
    _statsTimer?.cancel();
    _statsTick = 0;
    _statsTimer = Timer.periodic(const Duration(seconds: 1), (_) {
      if (_disposed) return;
      _statsTick += 1;
      final baseLatency = 14 + (_statsTick % 5);
      _state.value = _state.value.copyWith(
        phase: DesktopSessionPhase.connected,
        stats: _state.value.stats.copyWith(
          fps: stats.fps,
          latencyMs: baseLatency,
          bitrateMbps: 11.8 + (_statsTick % 4) * 0.4,
          width: stats.width,
          height: stats.height,
        ),
      );
    });
    _state.value = _state.value.copyWith(
      phase: DesktopSessionPhase.connected,
      stats: stats.copyWith(latencyMs: 16, bitrateMbps: 12.2),
      clearError: true,
    );
  }

  @override
  Future<void> disconnect() async {
    _statsTimer?.cancel();
    _statsTimer = null;
    if (_disposed) return;
    _state.value = _state.value.copyWith(phase: DesktopSessionPhase.closed);
  }

  @override
  Future<void> dispose() async {
    if (_disposed) return;
    _disposed = true;
    _statsTimer?.cancel();
    _statsTimer = null;
    _state.dispose();
    _lastInput.dispose();
  }

  @override
  Future<void> sendInput(DesktopInputEvent event) async {
    if (!_state.value.canControl) return;
    _lastInput.value = event;
  }

  @override
  Future<void> sendText(String text) async {
    if (!_state.value.canControl || text.isEmpty) return;
    _lastInput.value = DesktopTextEvent(text);
  }

  @override
  Future<void> setControlMode(DesktopControlMode mode) async {
    if (_disposed) return;
    _state.value = _state.value.copyWith(controlMode: mode);
  }
}
